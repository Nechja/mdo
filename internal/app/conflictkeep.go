package app

import (
	"fmt"
	"io/fs"
	"path"
	"strings"

	"mdoffice/internal/core/gitstate"
	"mdoffice/internal/core/history"
	"mdoffice/internal/core/ignore"
)

const (
	mineMarker   = "yours (MDO)"
	theirsMarker = "theirs (on disk)"
)

func (w *Workspace) KeepMineInsideConflict(d *Document) (int, error) {
	return w.keepMineInsideConflict(d, w.yoursOnTop(d.path))
}

func (w *Workspace) yoursOnTop(p string) bool {
	top := ignore.RepoTop(path.Dir(p), w.fs.ReadFile, w.ceilings)
	gitDir := path.Join(top, ".git")
	if data, err := w.fs.ReadFile(gitDir); err == nil {
		if linked, ok := strings.CutPrefix(strings.TrimSpace(string(data)), "gitdir:"); ok {
			gitDir = strings.TrimSpace(linked)
			if !path.IsAbs(gitDir) {
				gitDir = path.Join(top, gitDir)
			}
		}
	}
	op := gitstate.ParseOperation(func(name string) (string, bool) {
		data, err := w.fs.ReadFile(path.Join(gitDir, name))
		return string(data), err == nil
	})
	yours, _ := op.Sides()
	return yours == gitstate.AcceptCurrent
}

func (w *Workspace) keepMineInsideConflict(d *Document, mineOnTop bool) (int, error) {
	if !w.owns(d) {
		return 0, ErrForeignDoc
	}
	if target, moved := d.Retargeted(); moved {
		return 0, &fs.PathError{Op: "merge", Path: d.path, Err: fmt.Errorf("%w: the name now points to %s", ErrRetargeted, target)}
	}
	data, info, enc, err := w.readText(d.path)
	if err != nil {
		return 0, err
	}
	mine := gitstate.SplitText(d.buf.Bytes())
	lines, blocks := conflictWithDisk(mine.Lines, gitstate.SplitText(data).Lines, mineOnTop)
	w.KeepVersion(d.path, d.diskBytes(), history.BeforeMerge)
	w.KeepVersion(d.path, data, history.Theirs)
	if text := joinLines(lines, mine.FinalNewline); text != d.buf.Text() {
		if err := d.replaceAll(text); err != nil {
			return 0, err
		}
	}
	d.base = data
	d.outside = data
	d.encoding = enc
	d.disk = snapshotOf(data, info)
	d.externallyChanged = false
	d.savedEditsAtRisk = false
	d.putBackByGit = false
	d.autosaveHeld = false
	d.heldForConflicts = false
	w.indexNote(d.path, data, info)
	return blocks, nil
}

func (w *Workspace) DiskHasConflictMarkers(d *Document) bool {
	if !w.owns(d) || d.path == "" {
		return false
	}
	data, _, err := w.readDocumentFile(d.path)
	return err == nil && len(gitstate.FindConflicts(gitstate.SplitText(data).Lines)) > 0
}

type keptRange struct{ ds, de, first, last int }

func conflictWithDisk(mine, disk []string, mineOnTop bool) ([]string, int) {
	hunks := gitstate.DiffLines(mine, disk)
	marked := gitstate.FindConflicts(disk)
	var ranges []keptRange
	for i := 0; i < len(hunks); i++ {
		r := keptRange{ds: hunks[i].NewStart, de: hunks[i].NewStart + hunks[i].NewCount, first: i, last: i}
		r, i = expandConflictRange(r, i, hunks, marked)
		ranges = append(ranges, r)
	}
	var out []string
	pos := 0
	for _, r := range ranges {
		first, last := hunks[r.first], hunks[r.last]
		ms := r.ds + first.OldStart - first.NewStart
		me := r.de + last.OldStart + last.OldCount - last.NewStart - last.NewCount
		ours, theirs := mine[ms:me], withoutMarkers(disk[r.ds:r.de], !mineOnTop)
		top, bottom, topLabel, bottomLabel := ours, theirs, mineMarker, theirsMarker
		if !mineOnTop {
			top, bottom, topLabel, bottomLabel = theirs, ours, theirsMarker, mineMarker
		}
		out = append(out, disk[pos:r.ds]...)
		out = append(out, "<<<<<<< "+topLabel)
		out = append(out, top...)
		out = append(out, "=======")
		out = append(out, bottom...)
		out = append(out, ">>>>>>> "+bottomLabel)
		pos = r.de
	}
	return append(out, disk[pos:]...), len(ranges)
}

func expandConflictRange(r keptRange, i int, hunks []gitstate.Hunk, marked []gitstate.Conflict) (keptRange, int) {
	for {
		grown := false
		for _, c := range marked {
			if overlaps(r, c) && (c.Start < r.ds || c.End+1 > r.de) {
				r.ds, r.de = min(r.ds, c.Start), max(r.de, c.End+1)
				grown = true
			}
		}
		for i+1 < len(hunks) && hunks[i+1].NewStart < r.de {
			i++
			r.last = i
			r.de = max(r.de, hunks[i].NewStart+hunks[i].NewCount)
			grown = true
		}
		if !grown {
			return r, i
		}
	}
}

func overlaps(r keptRange, c gitstate.Conflict) bool {
	if r.ds == r.de {
		return c.Start < r.ds && r.ds <= c.End
	}
	return r.ds <= c.End && r.de > c.Start
}

func withoutMarkers(lines []string, keepCurrent bool) []string {
	var out []string
	pos := 0
	for _, c := range gitstate.FindConflicts(lines) {
		out = append(out, lines[pos:c.Start]...)
		if keepCurrent {
			out = append(out, c.CurrentLines(lines)...)
		} else {
			out = append(out, c.IncomingLines(lines)...)
		}
		pos = c.End + 1
	}
	return append(out, lines[pos:]...)
}
