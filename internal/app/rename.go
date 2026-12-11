package app

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"slices"
	"strings"
	"unicode/utf8"

	"mdoffice/internal/core/buffer"
	"mdoffice/internal/core/mdlink"
	"mdoffice/internal/core/vault"
	"mdoffice/internal/ports"
)

type RenameResult struct {
	UpdatedFiles []string
	UpdatedLinks int
}

type noteMove struct{ from, to string }

type lineChange struct {
	line, links   int
	before, after string
}

func (w *Workspace) Rename(oldPath, newPath string) (RenameResult, error) {
	return w.rename(oldPath, newPath, true)
}

func (w *Workspace) rename(oldPath, newPath string, updateLinks bool) (RenameResult, error) {
	oldPath, newPath = w.absolute(oldPath), w.absolute(newPath)
	if oldPath == newPath {
		return RenameResult{}, nil
	}
	if !w.WaitAutosaves() {
		return RenameResult{}, ErrStillWriting
	}
	info, err := w.fs.Stat(oldPath)
	if err != nil {
		return RenameResult{}, err
	}
	if oldPath == w.root || isBelow(newPath, oldPath) {
		return RenameResult{}, fmt.Errorf("rename %s: cannot move a folder into itself", oldPath)
	}
	if w.occupied(oldPath, newPath) {
		return RenameResult{}, &fs.PathError{Op: "rename", Path: newPath, Err: ErrExists}
	}
	if err := w.fs.MkdirAll(path.Dir(newPath)); err != nil {
		return RenameResult{}, err
	}
	moves := w.noteMoves(oldPath, newPath, info.IsDir())
	if err := ports.RenameNoReplace(w.fs, oldPath, newPath); err != nil {
		if errors.Is(err, fs.ErrExist) {
			return RenameResult{}, &fs.PathError{Op: "rename", Path: newPath, Err: ErrExists}
		}
		return RenameResult{}, err
	}
	w.listings.moved(oldPath, newPath)
	for _, m := range moves {
		w.moveHistory(m.from, m.to)
	}
	plan := w.reindexMoves(moves)
	w.moveRememberedFolders(oldPath, newPath)
	w.rebindDocuments(oldPath, newPath)
	if !updateLinks {
		for _, file := range plan.files() {
			w.indexFromDisk(file)
		}
		return RenameResult{}, nil
	}
	return w.rewriteLinks(plan)
}

func (w *Workspace) occupied(oldPath, newPath string) bool {
	if d := w.Find(newPath); d != nil {
		return true
	}
	target, err := w.fs.Stat(newPath)
	if err != nil {
		return false
	}
	source, err := w.fs.Stat(oldPath)
	sameFileUnderAnotherCase := err == nil && strings.EqualFold(oldPath, newPath) && os.SameFile(source, target)
	return !sameFileUnderAnotherCase
}

func (w *Workspace) noteMoves(oldPath, newPath string, dir bool) []noteMove {
	if !dir {
		return []noteMove{{oldPath, newPath}}
	}
	var moves []noteMove
	for _, from := range notesBelow(w.vault, oldPath) {
		moves = append(moves, noteMove{from, newPath + from[len(oldPath):]})
	}
	return moves
}

type rewritePlan struct {
	originals map[string]string
}

func (p *rewritePlan) record(file, original string) {
	if _, tracked := p.originals[file]; !tracked {
		p.originals[file] = original
	}
}

func (p *rewritePlan) move(from, to string) {
	if original, tracked := p.originals[from]; tracked {
		delete(p.originals, from)
		p.originals[to] = original
	}
}

func (p *rewritePlan) forget(file string) {
	delete(p.originals, file)
}

func (p *rewritePlan) files() []string {
	out := make([]string, 0, len(p.originals))
	for file := range p.originals {
		out = append(out, file)
	}
	slices.Sort(out)
	return out
}

func (p *rewritePlan) changes(file, rewritten string) []lineChange {
	original := p.originals[file]
	changes := changedLines(original, rewritten)
	retargeted := retargetedLinksPerLine(original, rewritten)
	for i := range changes {
		changes[i].links = max(retargeted[changes[i].line], 1)
	}
	return changes
}

func retargetedLinksPerLine(before, after string) map[int]int {
	old, updated := mdlink.Parse(before).Links, mdlink.Parse(after).Links
	if len(old) != len(updated) {
		return nil
	}
	perLine := map[int]int{}
	for i := range old {
		if old[i].Target != updated[i].Target {
			perLine[old[i].Line]++
		}
	}
	return perLine
}

func (w *Workspace) reindexMoves(moves []noteMove) *rewritePlan {
	plan := &rewritePlan{originals: map[string]string{}}
	for _, m := range moves {
		_, indexed := w.vault.Note(m.from)
		switch {
		case indexed && w.indexable(m.to):
			w.reindexLinksFor(m, plan)
			w.vault.Rename(m.from, m.to)
			plan.move(m.from, m.to)
		case indexed:
			w.vault.Remove(m.from)
			plan.forget(m.from)
		case w.indexable(m.to):
			w.indexFromDisk(m.to)
		}
	}
	return plan
}

func (w *Workspace) reindexLinksFor(m noteMove, plan *rewritePlan) {
	for _, fe := range w.vault.RenameNote(m.from, m.to) {
		text, ok := w.vault.Text(fe.Path)
		if !ok {
			continue
		}
		plan.record(fe.Path, text)
		w.vault.Update(fe.Path, vault.ApplyEdits(text, fe.Edits))
	}
}

func (w *Workspace) indexFromDisk(p string) {
	data, err := decodingFS{w.fs}.ReadFile(p)
	if err != nil {
		w.vault.Remove(p)
		return
	}
	info, _ := w.fs.Stat(p)
	w.indexNote(p, data, info)
}

func (w *Workspace) moveRememberedFolders(oldPath, newPath string) {
	for folder := range w.folders {
		if isAtOrBelow(folder, oldPath) {
			delete(w.folders, folder)
			w.folders[newPath+folder[len(oldPath):]] = struct{}{}
		}
	}
}

func (w *Workspace) rebindDocuments(oldPath, newPath string) {
	for _, d := range slices.Clone(w.docs) {
		if d.Untitled() || !isAtOrBelow(d.path, oldPath) {
			continue
		}
		d.path = newPath + d.path[len(oldPath):]
		w.pinTarget(d)
		if stale := d.recoveryFile; stale != "" {
			if file, ok := w.writeRecoveryFor(d); ok && file != stale {
				w.discardRecoveryFile(stale)
			}
		}
		d.detectLanguage()
		w.emitDoc(DocRenamed, d)
	}
}

type LinksNotUpdatedError struct {
	Files []string
	Err   error
}

func (e *LinksNotUpdatedError) Error() string {
	cause := e.Err
	var pathErr *fs.PathError
	if errors.As(cause, &pathErr) {
		cause = pathErr.Err
	}
	return "renamed, but links in " + strings.Join(e.Files, ", ") + " were not updated: " + cause.Error()
}

func (e *LinksNotUpdatedError) Unwrap() error { return e.Err }

func (w *Workspace) rewriteLinks(plan *rewritePlan) (RenameResult, error) {
	var result RenameResult
	var failed *LinksNotUpdatedError
	for _, file := range plan.files() {
		rewritten, _ := w.vault.Text(file)
		changes := plan.changes(file, rewritten)
		if len(changes) == 0 {
			continue
		}
		links, err := w.rewriteLinksIn(file, changes)
		if err != nil {
			if failed == nil {
				failed = &LinksNotUpdatedError{Err: err}
			}
			failed.Files = append(failed.Files, w.Rel(file))
		}
		if links > 0 {
			result.UpdatedFiles = append(result.UpdatedFiles, file)
			result.UpdatedLinks += links
		}
	}
	if failed != nil {
		return result, failed
	}
	return result, nil
}

func (w *Workspace) rewriteLinksIn(p string, changes []lineChange) (links int, err error) {
	if d := w.Find(p); d != nil {
		return w.rewriteLinksInDocument(d, changes)
	}
	return w.rewriteLinksOnDisk(p, changes)
}

func (w *Workspace) rewriteLinksInDocument(d *Document, changes []lineChange) (int, error) {
	edits, links := bufferEdits(d.buf, changes)
	if len(edits) == 0 {
		return 0, nil
	}
	saveAfterwards := !d.Modified() && w.diskUnchangedSinceSnapshot(d)
	if err := d.Apply(edits); err != nil {
		return 0, err
	}
	if !saveAfterwards {
		return links, nil
	}
	return links, w.Save(d)
}

func (w *Workspace) diskUnchangedSinceSnapshot(d *Document) bool {
	info, err := w.fs.Stat(d.path)
	return err == nil && d.disk.sameStat(info)
}

func (w *Workspace) rewriteLinksOnDisk(p string, changes []lineChange) (int, error) {
	applied := 0
	rewrite := func(old []byte) []byte {
		rewritten, n := rewriteLines(string(old), changes)
		applied = n
		return []byte(rewritten)
	}
	err := w.RewriteNote(p, rewrite)
	for attempt := 1; attempt < rewriteAttempts && errors.Is(err, ErrChangedOnDisk); attempt++ {
		err = w.RewriteNote(p, rewrite)
	}
	if err != nil {
		applied = 0
	}
	if applied == 0 {
		w.indexFromDisk(p)
	}
	return applied, err
}

const rewriteAttempts = 8

func changedLines(before, after string) []lineChange {
	old, updated := strings.Split(before, "\n"), strings.Split(after, "\n")
	var changes []lineChange
	for i := 0; i < min(len(old), len(updated)); i++ {
		b, a := strings.TrimSuffix(old[i], "\r"), strings.TrimSuffix(updated[i], "\r")
		if a != b {
			changes = append(changes, lineChange{line: i, before: b, after: a})
		}
	}
	return changes
}

func locateLine(count int, lineAt func(int) string, want int, text string, taken map[int]bool) int {
	matches := func(i int) bool {
		return i >= 0 && i < count && !taken[i] && lineAt(i) == text
	}
	if matches(want) {
		return want
	}
	for delta := 1; want-delta >= 0 || want+delta < count; delta++ {
		if matches(want - delta) {
			return want - delta
		}
		if matches(want + delta) {
			return want + delta
		}
	}
	return -1
}

func bufferEdits(b *buffer.Buffer, changes []lineChange) (edits []buffer.Edit, links int) {
	taken := map[int]bool{}
	for _, c := range changes {
		line := locateLine(b.LineCount(), b.Line, c.line, c.before, taken)
		if line < 0 {
			continue
		}
		taken[line] = true
		start, end, text := changedSpan(c.before, c.after)
		edits = append(edits, buffer.Edit{
			Range: buffer.Range{Start: buffer.Pos{Line: line, Col: start}, End: buffer.Pos{Line: line, Col: end}},
			Text:  text,
		})
		links += c.links
	}
	return edits, links
}

func changedSpan(before, after string) (start, end int, replacement string) {
	limit := min(len(before), len(after))
	for start < limit && before[start] == after[start] {
		start++
	}
	for start > 0 && start < len(before) && !utf8.RuneStart(before[start]) {
		start--
	}
	for start > 0 && start < len(after) && !utf8.RuneStart(after[start]) {
		start--
	}
	suffix := 0
	for suffix < limit-start && before[len(before)-1-suffix] == after[len(after)-1-suffix] {
		suffix++
	}
	for suffix > 0 && !utf8.RuneStart(before[len(before)-suffix]) {
		suffix--
	}
	return start, len(before) - suffix, after[start : len(after)-suffix]
}

func rewriteLines(content string, changes []lineChange) (string, int) {
	lines := strings.Split(content, "\n")
	bare := func(i int) string { return strings.TrimSuffix(lines[i], "\r") }
	taken := map[int]bool{}
	applied := 0
	for _, c := range changes {
		line := locateLine(len(lines), bare, c.line, c.before, taken)
		if line < 0 {
			continue
		}
		taken[line] = true
		lines[line] = c.after + lines[line][len(bare(line)):]
		applied += c.links
	}
	return strings.Join(lines, "\n"), applied
}
