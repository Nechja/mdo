package git

import (
	"context"
	"path"
	"strconv"
	"strings"
	"time"

	"mdoffice/internal/core/buffer"
	"mdoffice/internal/core/gitstate"
	"mdoffice/internal/core/settings"
	"mdoffice/internal/plugin"
)

const (
	localTimeout  = time.Minute
	remoteTimeout = 10 * time.Minute
)

func (p *Plugin) activeEntry() (*repoState, *docState, bool) {
	r, ok := p.requireWorkTree()
	if !ok {
		return nil, nil, false
	}
	ds, ok := p.docState(p.h.ActiveDocument())
	if !ok || ds.repo != r {
		p.h.Toast(plugin.ToastInfo, "Open a file from this repository first.")
		return nil, nil, false
	}
	return r, ds, true
}

func (p *Plugin) saveFirst(d plugin.Document) bool {
	if d == nil || !d.Modified() {
		return true
	}
	if err := p.h.SaveDocument(d); err != nil {
		p.h.Toast(plugin.ToastError, "Could not save "+d.Name()+": "+plugin.ErrorReason(err))
		return false
	}
	return true
}

func (p *Plugin) stageActive() {
	r, ds, ok := p.activeEntry()
	if ok && p.saveFirst(ds.doc) {
		p.stagePaths(r, ds.rel)
	}
}

func (p *Plugin) unstageActive() {
	if r, ds, ok := p.activeEntry(); ok {
		p.unstagePaths(r, ds.rel)
	}
}

func (p *Plugin) discardActive() {
	if r, ds, ok := p.activeEntry(); ok {
		entry, _ := r.status.Lookup(ds.rel)
		if entry.Path == "" {
			p.h.Toast(plugin.ToastInfo, ds.doc.Name()+" has no changes to discard.")
			return
		}
		p.discardEntries(r, []gitstate.Entry{entry})
	}
}

func (p *Plugin) stagePaths(r *repoState, paths ...string) {
	repo := r.repo
	r.run("Staging…", localTimeout, func(ctx context.Context) error { return repo.Stage(ctx, paths...) }, func(err error) { p.fail(r, "add", err) })
}

func (p *Plugin) unstagePaths(r *repoState, paths ...string) {
	repo := r.repo
	r.run("Unstaging…", localTimeout, func(ctx context.Context) error { return repo.Unstage(ctx, paths...) }, func(err error) { p.fail(r, "reset", err) })
}

func (p *Plugin) stageAll() {
	r, ok := p.requireWorkTree()
	if !ok {
		return
	}
	repo := r.repo
	r.run("Staging…", localTimeout, func(ctx context.Context) error { return repo.StageAll(ctx) }, func(err error) { p.fail(r, "add", err) })
}

func (p *Plugin) unstageAll() {
	r, ok := p.requireWorkTree()
	if !ok {
		return
	}
	var paths []string
	for _, e := range r.status.Staged() {
		paths = append(paths, e.Path)
		if e.Orig != "" {
			paths = append(paths, e.Orig)
		}
	}
	if len(paths) == 0 {
		p.h.Toast(plugin.ToastInfo, "Nothing is staged.")
		return
	}
	p.unstagePaths(r, paths...)
}

func (p *Plugin) discardAll() {
	r, ok := p.requireWorkTree()
	if !ok {
		return
	}
	var entries []gitstate.Entry
	for _, e := range r.status.Entries {
		if e.Unstaged() || e.Untracked() {
			entries = append(entries, e)
		}
	}
	if len(entries) == 0 {
		p.h.Toast(plugin.ToastInfo, "There are no unstaged changes to discard.")
		return
	}
	p.discardEntries(r, entries)
}

func (p *Plugin) discardEntries(r *repoState, entries []gitstate.Entry) {
	var tracked, untracked, nested []string
	for _, e := range entries {
		switch {
		case e.Untracked() && strings.HasSuffix(e.Path, "/"):
			nested = append(nested, e.Path)
		case e.Untracked():
			untracked = append(untracked, e.Path)
		case e.Unstaged():
			tracked = append(tracked, e.Path)
		}
	}
	if len(tracked)+len(untracked) == 0 {
		if len(nested) > 0 {
			p.h.Toast(plugin.ToastInfo, nested[0]+" is a separate git repository, so it is never deleted from here.")
			return
		}
		p.h.Toast(plugin.ToastInfo, "Only staged changes here: unstage them first to discard.")
		return
	}
	title, message := "Discard Changes", ""
	switch {
	case len(tracked)+len(untracked) == 1 && len(untracked) == 1:
		message = "Delete the untracked file " + untracked[0] + "? This cannot be undone."
	case len(tracked)+len(untracked) == 1:
		message = "Discard your changes to " + tracked[0] + "? This cannot be undone."
	default:
		message = "Discard changes in " + plural(len(tracked)+len(untracked), "file") + "? Untracked files deleted. No undo."
	}
	repo := r.repo
	p.h.Confirm(plugin.ConfirmOptions{
		Title: title, Message: message,
		Buttons: []plugin.Button{{Label: "Discard", Danger: true}, {Label: "Cancel", Default: true}},
		OnChoice: func(i int) {
			if i != 0 {
				return
			}
			r.run("Discarding…", localTimeout, func(ctx context.Context) error {
				return repo.Discard(ctx, tracked, untracked)
			}, func(err error) {
				p.fail(r, "checkout", err)
				if err == nil {
					p.reloadDocs(r, append(tracked, untracked...))
				}
			})
		},
	})
}

func (p *Plugin) reloadDocs(r *repoState, paths []string) {
	want := map[string]bool{}
	for _, path := range paths {
		want[path] = true
	}
	for _, ds := range p.docs {
		if ds.repo == r && want[ds.rel] && !ds.doc.Modified() {
			if err := p.h.ReloadDocument(ds.doc); err != nil {
				p.h.Logf("git: reload %s: %v", ds.rel, err)
			}
		}
	}
}

func plural(n int, unit string) string {
	if n == 1 {
		return "1 " + unit
	}
	return itoa(n) + " " + unit + "s"
}

func (p *Plugin) commitCommand(amend bool) {
	r, ok := p.requireWorkTree()
	if !ok {
		return
	}
	msg := strings.TrimSpace(p.panel.message.Value())
	if msg != "" && p.panel.messageShown() {
		p.commit(r, msg, amend)
		return
	}
	p.saveRepoDocs(r)
	repo := r.repo
	plugin.Async(p.h, func() (gitstate.Status, error) {
		return repo.Status(context.Background())
	}, func(st gitstate.Status, err error) {
		if err != nil {
			st = r.status
		}
		p.commitWith(r, st, msg, amend)
	})
}

func (p *Plugin) commitWith(r *repoState, st gitstate.Status, msg string, amend bool) {
	if len(st.Conflicts()) > 0 {
		p.h.Toast(plugin.ToastWarn, gitstate.Friendly(gitstate.FailUnmerged, "commit"))
		return
	}
	ask := func(title, initial string, run func(string)) {
		p.h.Prompt(plugin.PromptOptions{Title: title, Label: "Message", Initial: initial, Placeholder: "Summary of the change", Validate: needMessage, OnAccept: run})
	}
	commitStaged := func(v string) { p.runCommit(r, gitstate.CommitOptions{Message: v, Amend: amend}) }
	staged := entryPaths(st.Staged(), false)
	paths, held := commitAllPaths(st.Entries)
	switch {
	case amend:
		if msg == "" {
			msg = r.repo.LastMessage(context.Background())
		}
		ask("Amend Last Commit", msg, commitStaged)
	case r.inMerge():
		p.finishMerge()
	case len(staged) > 0:
		ask("Commit "+listPaths(staged), msg, commitStaged)
	case len(paths) == 0:
		p.h.Toast(plugin.ToastInfo, "Nothing to commit: the working tree is clean.")
	case p.textOption(optionCommitAll, commitAllAsk) == commitAllNever:
		p.h.Toast(plugin.ToastInfo, "Nothing is staged. Stage the changes you want to commit first.")
	case p.textOption(optionCommitAll, commitAllAsk) == commitAllAlways:
		ask("Commit All: "+listPaths(paths), msg, func(v string) { p.commitEverything(r, v, paths, held) })
	default:
		p.h.Confirm(plugin.ConfirmOptions{
			Title: "Nothing Staged", Message: "There are no staged changes. Commit " + listPaths(paths) + "?" + heldNote(held),
			Buttons: []plugin.Button{{Label: "Commit All…", Default: true}, {Label: "Cancel"}},
			OnChoice: func(i int) {
				if i == 0 {
					ask("Commit All: "+listPaths(paths), msg, func(v string) { p.commitEverything(r, v, paths, held) })
				}
			},
		})
	}
}

func (p *Plugin) commit(r *repoState, message string, amend bool) {
	if strings.TrimSpace(message) == "" {
		p.h.Toast(plugin.ToastWarn, "Type a commit message first.")
		p.panel.focusMessage()
		return
	}
	if len(r.status.Conflicts()) > 0 {
		p.h.Toast(plugin.ToastWarn, gitstate.Friendly(gitstate.FailUnmerged, "commit"))
		return
	}
	p.saveRepoDocs(r)
	if len(r.status.Staged()) > 0 || amend || r.inMerge() {
		p.runCommit(r, gitstate.CommitOptions{Message: message, Amend: amend})
		return
	}
	paths, held := commitAllPaths(r.status.Entries)
	if len(paths) == 0 {
		p.h.Toast(plugin.ToastInfo, "Nothing to commit: the working tree is clean.")
		return
	}
	p.commitUnstaged(r, message, paths, held)
}

func (p *Plugin) commitUnstaged(r *repoState, message string, paths, held []string) {
	switch p.textOption(optionCommitAll, commitAllAsk) {
	case commitAllAlways:
		p.commitEverything(r, message, paths, held)
	case commitAllNever:
		p.h.Toast(plugin.ToastInfo, "Nothing is staged. Stage the changes you want to commit first.")
	default:
		p.h.Confirm(plugin.ConfirmOptions{
			Title: "Nothing Staged", Message: "There are no staged changes. Commit " + listPaths(paths) + "?" + heldNote(held),
			Buttons: []plugin.Button{{Label: "Commit All", Default: true}, {Label: "Cancel"}},
			OnChoice: func(i int) {
				if i == 0 {
					p.commitEverything(r, message, paths, held)
				}
			},
		})
	}
}

func commitAllPaths(entries []gitstate.Entry) (paths, held []string) {
	for _, e := range entries {
		if !e.Unstaged() && !e.Untracked() || strings.HasSuffix(e.Path, "/") {
			continue
		}
		if path.Base(e.Path) == settings.FolderFile {
			held = append(held, e.Path)
			continue
		}
		paths = append(paths, e.Path)
		if e.Orig != "" {
			paths = append(paths, e.Orig)
		}
	}
	if len(paths) == 0 {
		return held, nil
	}
	return paths, held
}

func listPaths(paths []string) string {
	const shown = 8
	if len(paths) == 1 {
		return paths[0]
	}
	list := paths
	if len(list) > shown {
		list = list[:shown]
	}
	text := plural(len(paths), "file") + ": " + strings.Join(list, ", ")
	if len(paths) > shown {
		text += " and " + itoa(len(paths)-shown) + " more"
	}
	return text
}

func heldNote(held []string) string {
	if len(held) == 0 {
		return ""
	}
	return " " + strings.Join(held, ", ") + " (folder settings) is left out: stage it to commit it on its own."
}

func (p *Plugin) commitEverything(r *repoState, message string, paths, held []string) {
	repo := r.repo
	r.run("Committing…", localTimeout, func(ctx context.Context) error {
		if err := stageLiteral(ctx, repo, paths); err != nil {
			return err
		}
		_, err := repo.Commit(ctx, gitstate.CommitOptions{Message: message})
		return err
	}, func(err error) {
		p.committed(r, err)
		if err == nil && len(held) > 0 {
			p.h.SetStatusMessage(strings.Join(held, ", ") + " is not committed: stage it to commit it on its own")
		}
	})
}

func (p *Plugin) runCommit(r *repoState, o gitstate.CommitOptions) {
	repo := r.repo
	r.run("Committing…", localTimeout, func(ctx context.Context) error {
		_, err := repo.Commit(ctx, o)
		return err
	}, func(err error) { p.committed(r, err) })
}

func (p *Plugin) committed(r *repoState, err error) {
	if err != nil {
		r.output = gitstate.Output(err)
		p.panel.showOutput(r.output)
		p.fail(r, "commit", err)
		return
	}
	r.output = ""
	p.dismissFailures(r)
	p.panel.committed()
	p.h.Toast(plugin.ToastSuccess, "Committed.")
}

func (p *Plugin) saveRepoDocs(r *repoState) {
	for _, ds := range p.docs {
		if ds.repo == r && ds.doc.Modified() {
			p.saveFirst(ds.doc)
		}
	}
}

func hunkAtLine(hunks []gitstate.Hunk, line int) (gitstate.Hunk, bool) {
	i, ok := gitstate.HunkAt(hunks, line)
	if !ok {
		return gitstate.Hunk{}, false
	}
	return hunks[i], true
}

func (p *Plugin) activeHunks() (*docState, []gitstate.Hunk, bool) {
	d := p.h.ActiveDocument()
	ds, ok := p.docState(d)
	if !ok {
		if _, has := p.requireWorkTree(); has {
			p.h.Toast(plugin.ToastInfo, "This file is not in a git repository.")
		}
		return nil, nil, false
	}
	if !ds.tracked {
		p.h.SetStatusMessage("This file is not tracked by git yet")
		return nil, nil, false
	}
	return ds, p.freshHunks(ds), true
}

func (p *Plugin) jumpChange(forward bool) {
	ds, hunks, ok := p.activeHunks()
	if !ok {
		return
	}
	if len(hunks) == 0 {
		p.h.SetStatusMessage("No changes in this file")
		return
	}
	i, _ := gitstate.NextHunk(hunks, ds.doc.Buffer().Cursor().Line, forward)
	line := min(hunks[i].NewStart, ds.doc.Buffer().LineCount()-1)
	p.h.RevealPosition(ds.doc, buffer.Pos{Line: line})
	p.h.SetStatusMessage("Change " + itoa(i+1) + " of " + itoa(len(hunks)))
}

func (p *Plugin) peekChange() {
	if ds, _, ok := p.activeHunks(); ok {
		p.peekAt(ds.doc, ds.doc.Buffer().Cursor().Line)
	}
}

func (p *Plugin) revertChangeAtCursor() {
	if ds, _, ok := p.activeHunks(); ok {
		p.revertAt(ds.doc, ds.doc.Buffer().Cursor().Line)
	}
}

func (p *Plugin) stageChangeAtCursor() {
	if ds, _, ok := p.activeHunks(); ok {
		p.stageAt(ds.doc, ds.doc.Buffer().Cursor().Line)
	}
}

func (p *Plugin) hunkFor(d plugin.Document, line int) (*docState, gitstate.Hunk, bool) {
	ds, ok := p.docState(d)
	if !ok || !ds.tracked {
		return nil, gitstate.Hunk{}, false
	}
	h, ok := hunkAtLine(p.freshHunks(ds), line)
	if !ok {
		p.h.SetStatusMessage("No change on this line")
	}
	return ds, h, ok
}

func (p *Plugin) revertAt(d plugin.Document, line int) {
	ds, h, ok := p.hunkFor(d, line)
	if !ok {
		return
	}
	if err := d.Apply([]buffer.Edit{revertEdit(d.Buffer(), ds.base, h)}); err != nil {
		p.h.Toast(plugin.ToastError, "Could not revert the change: "+plugin.ErrorReason(err))
		return
	}
	p.freshHunks(ds)
	p.h.SetStatusMessage("Reverted the change (undo with ctrl+z)")
}

func revertEdit(b *buffer.Buffer, base gitstate.Text, h gitstate.Hunk) buffer.Edit {
	original, _ := plainLines(gitstate.OriginalLines(comparable(base.Lines, base.FinalNewline), h))
	lines := contentLines(b)
	if h.NewStart+h.NewCount < len(lines) {
		text := ""
		if len(original) > 0 {
			text = strings.Join(original, "\n") + "\n"
		}
		return buffer.Edit{Range: buffer.Range{Start: buffer.Pos{Line: h.NewStart}, End: buffer.Pos{Line: h.NewStart + h.NewCount}}, Text: text}
	}
	final := ""
	if base.FinalNewline {
		final = "\n"
	}
	if h.NewStart == 0 {
		return buffer.Edit{Range: buffer.Range{End: b.End()}, Text: strings.Join(original, "\n") + final}
	}
	prev := h.NewStart - 1
	text := final
	if len(original) > 0 {
		text = "\n" + strings.Join(original, "\n") + final
	}
	return buffer.Edit{Range: buffer.Range{Start: buffer.Pos{Line: prev, Col: len(b.Line(prev))}, End: b.End()}, Text: text}
}

func stagedContent(base gitstate.Text, cur []string, h gitstate.Hunk) []byte {
	lines, final := plainLines(gitstate.StageHunk(comparable(base.Lines, base.FinalNewline), cur, h))
	staged := gitstate.Text{Lines: lines, CRLF: base.CRLF, FinalNewline: final}
	if base.CRs != nil {
		added := make([]bool, len(cur))
		for i := range added {
			added[i] = base.CRLF
		}
		staged.CRs = gitstate.StageHunk(base.CRs, added, h)
	}
	return staged.Bytes()
}

const errAlreadyStaged = sentinel("already staged")

func (p *Plugin) stageAt(d plugin.Document, line int) {
	ds, _, ok := p.hunkFor(d, line)
	if !ok {
		return
	}
	cur := contentLines(d.Buffer())
	repo, rel, r := ds.repo.repo, ds.rel, ds.repo
	var staged []byte
	r.run("Staging change…", localTimeout, func(ctx context.Context) error {
		data, err := repo.Show(ctx, "", rel)
		if err != nil {
			return err
		}
		base := gitstate.SplitText(data)
		h, ok := hunkAtLine(gitstate.DiffLines(comparable(base.Lines, base.FinalNewline), cur), line)
		if !ok {
			return errAlreadyStaged
		}
		staged = stagedContent(base, cur, h)
		return repo.WriteIndex(ctx, rel, staged)
	}, func(err error) {
		switch {
		case err == errAlreadyStaged:
			p.h.SetStatusMessage("This change is already staged")
		case err != nil:
			p.fail(r, "update-index", err)
		default:
			r.stamp = ""
			p.setBase(ds, staged)
			p.h.SetStatusMessage("Staged the change")
		}
	})
}

func conflictAt(ds *docState, line int) (gitstate.Conflict, bool) {
	return gitstate.ConflictAt(ds.conflicts, line)
}

func (p *Plugin) resolveAtCursor() {
	if d := p.h.ActiveDocument(); d != nil {
		p.resolvePicker(d, p.conflictLineFrom(d))
	}
}

func (p *Plugin) accept(d plugin.Document, line, choice int) {
	ds, ok := p.docState(d)
	if !ok {
		return
	}
	p.scanConflicts(ds)
	c, ok := conflictAt(ds, line)
	if !ok {
		p.h.SetStatusMessage("No merge conflict at the cursor")
		return
	}
	lines := d.Buffer().Lines()
	keep := c.Resolve(lines, gitstate.Resolution(choice))
	if err := replaceResolving(d, c.Start, c.End, keep); err != nil {
		p.h.Toast(plugin.ToastError, "Could not resolve: "+plugin.ErrorReason(err))
		return
	}
	ds.conflictV = 0
	p.scanConflicts(ds)
	p.h.RevealPosition(d, buffer.Pos{Line: min(c.Start, d.Buffer().LineCount()-1)})
	if len(ds.conflicts) == 0 {
		p.h.SetStatusMessage("All conflicts in " + d.Name() + " are resolved · save to mark it resolved")
	}
}

func (p *Plugin) markResolved() {
	r, ds, ok := p.activeEntry()
	if !ok {
		return
	}
	entry, _ := r.status.Lookup(ds.rel)
	if !entry.Conflict() {
		p.h.Toast(plugin.ToastInfo, ds.doc.Name()+" has no merge conflict.")
		return
	}
	p.scanConflicts(ds)
	if len(gitstate.FindConflicts(ds.doc.Buffer().Lines())) > 0 {
		p.h.Toast(plugin.ToastWarn, ds.doc.Name()+" still has conflict markers. Resolve them first.")
		return
	}
	if !p.saveFirst(ds.doc) {
		return
	}
	p.stageResolved(r, ds.rel)
	p.h.SetStatusMessage("Marked " + ds.doc.Name() + " as resolved")
}

func itoa(n int) string { return strconv.Itoa(n) }
