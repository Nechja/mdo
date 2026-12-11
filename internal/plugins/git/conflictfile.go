package git

import (
	"context"
	"errors"

	"mdoffice/internal/core/buffer"
	"mdoffice/internal/core/gitstate"
	"mdoffice/internal/core/history"
	"mdoffice/internal/plugin"
)

func (p *Plugin) activeConflicted() bool {
	ds, ok := p.docState(p.h.ActiveDocument())
	if !ok {
		return false
	}
	p.scanConflicts(ds)
	return len(ds.conflicts) > 0
}

func (p *Plugin) activeUnmerged() bool {
	ds, ok := p.docState(p.h.ActiveDocument())
	return ok && ds.conflicted()
}

func (p *Plugin) registerConflictFile() {
	for _, c := range []struct {
		id, title string
		side      conflictSide
		keywords  []string
	}{
		{"git.conflict-file-yours", "Keep Yours for Whole File", sideYours, []string{"ours", "mine", "whole file", "all conflicts", "lockfile"}},
		{"git.conflict-file-theirs", "Use Theirs for Whole File", sideTheirs, []string{"theirs", "whole file", "all conflicts", "lockfile"}},
	} {
		side := c.side
		p.h.AddCommand(plugin.Command{ID: c.id, Title: c.title, Category: category, Keywords: append(c.keywords, "conflict", "resolve"), Scope: plugin.ScopeEditor, Enabled: p.activeConflicted, Run: func() {
			if d := p.h.ActiveDocument(); d != nil {
				p.acceptFile(d, side)
			}
		}})
	}
}

func (p *Plugin) acceptFile(d plugin.Document, s conflictSide) {
	ds, ok := p.docState(d)
	if !ok {
		return
	}
	p.scanConflicts(ds)
	if len(ds.conflicts) == 0 {
		p.h.SetStatusMessage("No merge conflict in " + d.Name())
		return
	}
	lines := d.Buffer().Lines()
	keep := gitstate.ResolveAll(lines, ds.conflicts, p.resolution(ds.repo, s))
	n := len(ds.conflicts)
	if err := replaceResolving(d, 0, len(lines)-1, keep); err != nil {
		p.h.Toast(plugin.ToastError, "Could not resolve: "+plugin.ErrorReason(err))
		return
	}
	ds.conflictV = 0
	p.scanConflicts(ds)
	p.h.RevealPosition(d, buffer.Pos{})
	p.h.SetStatusMessage("Resolved " + plural(n, "conflict") + " in " + d.Name() + " · save to mark it resolved" + lockfileAdvice(ds.rel))
}

var errReadOnlyFile = errors.New("it is open read-only here")

func replaceResolving(d plugin.Document, start, end int, lines []string) error {
	b := d.Buffer()
	if !b.ReadOnly() {
		return d.ReplaceLines(start, end, lines)
	}
	if !viewedLockfile(d) {
		return errReadOnlyFile
	}
	b.SetReadOnly(false)
	defer b.SetReadOnly(true)
	return d.ReplaceLines(start, end, lines)
}

func viewedLockfile(d plugin.Document) bool {
	if v, ok := d.(interface{ Virtual() string }); !ok || v.Virtual() != "" {
		return false
	}
	if bin, ok := d.(interface{ LooksBinary() bool }); !ok || bin.LooksBinary() {
		return false
	}
	_, lock := gitstate.LockfileTool(d.Path())
	return lock
}

func lockfileAdvice(rel string) string {
	if tool, ok := gitstate.LockfileTool(rel); ok {
		return " · then run " + tool + " to regenerate it"
	}
	return ""
}

func (p *Plugin) acceptFileAt(r *repoState, rel string, s conflictSide) {
	if ds := p.docByRel(r, rel); ds != nil {
		p.acceptFile(ds.doc, s)
		p.saveFirst(ds.doc)
		return
	}
	choice := p.resolution(r, s)
	w := p.worktree(r.repo, history.BeforeMerge)
	var n int
	r.run("Resolving "+rel+"…", localTimeout, func(ctx context.Context) error {
		data, err := w.fs.ReadFile(w.repo.Abs(rel))
		if err != nil {
			return err
		}
		text := gitstate.SplitText(data)
		conflicts := gitstate.FindConflicts(text.Lines)
		if n = len(conflicts); n == 0 || text.Binary {
			return nil
		}
		text.Lines, text.CRs = gitstate.ResolveAll(text.Lines, conflicts, choice), nil
		return w.replace(ctx, rel, data, text.Bytes())
	}, func(err error) {
		switch {
		case err != nil:
			p.fail(r, "resolve", err)
		case n == 0:
			p.h.Toast(plugin.ToastInfo, rel+" has no conflict markers to choose from.")
		default:
			p.h.SetStatusMessage("Resolved " + plural(n, "conflict") + " in " + rel + lockfileAdvice(rel))
			p.later(func() { p.stageResolved(r, rel) })
		}
	})
}
