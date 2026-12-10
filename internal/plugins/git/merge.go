package git

import (
	"context"
	"os"
	"path/filepath"
	"strings"

	"mdoffice/internal/core/gitstate"
	"mdoffice/internal/core/theme"
	"mdoffice/internal/plugin"
	"mdoffice/internal/ui/draw"
)

const (
	mergeTitle    = "Merge in progress"
	finishLabel   = "Commit to finish"
	abortLabel    = "Abort"
	allResolved   = "All conflicts resolved · Commit to finish the merge"
	mergePanelRow = 2
)

func (p *Plugin) registerMerge() {
	merging := func() bool { r := p.current(); return r != nil && r.merging }
	keywords := []string{"merge", "conflict"}
	p.h.AddCommand(plugin.Command{ID: "git.commit-merge", Title: "Commit Merge", Category: category, Keywords: keywords, Enabled: merging, Run: p.finishMerge})
	p.h.AddCommand(plugin.Command{ID: "git.abort-merge", Title: "Abort Merge", Category: category, Keywords: keywords, Enabled: merging, Run: p.abortMerge})
	visible := func() bool { return merging() && p.gitTools() }
	p.h.AddMenuItems(menuGit, 15, plugin.MenuItem{Command: "git.commit-merge", Visible: visible}, plugin.MenuItem{Command: "git.abort-merge", Visible: visible}, plugin.MenuItem{Command: "git.conflict-resolve", Visible: visible})
	p.h.AddCommand(plugin.Command{ID: "git.merge-branch", Title: "Merge Branch Into Current…", Category: category, Keywords: []string{"merge", "branch", "combine", "bring in", "integrate"}, Enabled: p.gitTools, Run: p.mergeBranchPicker})
	p.h.AddMenuItems(menuGit, 40, plugin.MenuItem{Command: "git.merge-branch", Visible: p.gitTools})
}

func (p *Plugin) mergeBranchPicker() {
	r, ok := p.requireWorkTree()
	if !ok {
		return
	}
	switch {
	case r.merging || r.repo.OperationInProgress():
		p.h.Toast(plugin.ToastInfo, "Finish or abort the merge in progress first.")
		return
	case r.status.Branch.Detached:
		p.h.Toast(plugin.ToastInfo, "Switch to a branch first: there is no current branch to merge into.")
		return
	}
	into := r.status.Branch.Name()
	p.loadRefs(r, func(refs []gitstate.Ref) {
		var others []gitstate.Ref
		for _, ref := range refs {
			if !ref.Current {
				others = append(others, ref)
			}
		}
		p.h.Pick(plugin.PickOptions{
			Title: "Merge Into " + into, Placeholder: "Type the branch to merge in", Items: p.refItems(others, true),
			EmptyText: "No other branch to merge",
			OnAccept:  func(item plugin.PickItem) { p.confirmMergeBranch(r, into, item.Data.(gitstate.Ref)) },
		})
	})
}

func (p *Plugin) confirmMergeBranch(r *repoState, into string, ref gitstate.Ref) {
	p.h.Confirm(plugin.ConfirmOptions{
		Title:   "Merge Branch",
		Message: "Merge " + ref.Name + " into " + into + "? Its commits are added to " + into + ". If both changed the same lines, the merge stops so you can resolve the conflicts.",
		Buttons: []plugin.Button{{Label: "Merge", Default: true}, {Label: "Cancel"}},
		OnChoice: func(i int) {
			if i == 0 {
				p.mergeBranch(r, into, ref)
			}
		},
	})
}

func (p *Plugin) mergeBranch(r *repoState, into string, ref gitstate.Ref) {
	p.saveRepoDocs(r)
	repo := r.repo
	var out string
	r.run("Merging "+ref.Name+"…", localTimeout, func(ctx context.Context) error {
		var err error
		out, err = repo.Merge(ctx, ref)
		return err
	}, func(err error) {
		p.reloadAll(r)
		switch {
		case err == nil && strings.Contains(out, "Already up to date"):
			p.h.Toast(plugin.ToastInfo, into+" already has everything from "+ref.Name+".")
		case err == nil:
			p.h.Toast(plugin.ToastSuccess, "Merged "+ref.Name+" into "+into+".")
		case repo.MergeInProgress():
			p.h.Toast(plugin.ToastWarn, "The merge stopped at conflicts. Resolve them, then use Commit Merge, or Abort Merge to undo it.")
		default:
			p.fail(r, "merge", err)
		}
	})
}

func (p *Plugin) conflictLineFrom(d plugin.Document) int {
	line := d.Buffer().Cursor().Line
	ds, ok := p.docState(d)
	if !ok {
		return line
	}
	p.scanConflicts(ds)
	for _, c := range ds.conflicts {
		if c.End >= line {
			return max(c.Start, line)
		}
	}
	return line
}

func (p *Plugin) mergeState(r *repoState, merging bool) {
	started := merging && !r.merging
	r.merging = merging
	if started {
		p.prefillMergeMessage(r)
	}
	if r.announceResolved && len(r.status.Conflicts()) == 0 {
		r.announceResolved = false
		finish := r.finishResolved
		r.finishResolved = false
		switch {
		case merging && finish:
			p.later(p.finishMerge)
		case merging:
			p.h.ToastWithAction(plugin.ToastSuccess, allResolved, plugin.ToastAction{Label: finishLabel, Run: p.finishMerge})
		}
	}
}

func mergeMessage(r *repoState) string {
	data, err := os.ReadFile(filepath.Join(r.repo.GitDir(), "MERGE_MSG"))
	if err != nil {
		return ""
	}
	var keep []string
	for _, line := range strings.Split(string(data), "\n") {
		if !strings.HasPrefix(line, "#") {
			keep = append(keep, strings.TrimRight(line, "\r"))
		}
	}
	return firstLine(strings.TrimSpace(strings.Join(keep, "\n")))
}

func (p *Plugin) prefillMergeMessage(r *repoState) {
	if strings.TrimSpace(p.panel.message.Value()) == "" {
		p.panel.message.SetValue(mergeMessage(r))
		p.panel.message.SetCursor(0)
	}
}

func (p *Plugin) finishMerge() {
	r := p.current()
	if r == nil || !r.merging {
		return
	}
	if len(r.status.Conflicts()) > 0 {
		p.offerResolved(r)
		return
	}
	p.prefillMergeMessage(r)
	p.panel.commit()
}

func (p *Plugin) offerResolved(r *repoState) {
	p.saveRepoDocs(r)
	var clean []string
	left := 0
	for _, e := range r.status.Conflicts() {
		if p.hasMarkers(r, e.Path) {
			left++
		} else {
			clean = append(clean, e.Path)
		}
	}
	if left > 0 {
		p.h.Toast(plugin.ToastWarn, "Resolve "+plural(left, "conflicted file")+" first, then commit to finish the merge.")
		return
	}
	n := plural(len(clean), "file")
	p.h.Confirm(plugin.ConfirmOptions{
		Title:   "Commit Merge",
		Message: "Mark " + n + " resolved and commit? No conflict markers are left in " + strings.Join(clean, ", ") + ".",
		Buttons: []plugin.Button{{Label: "Mark Resolved and Commit", Default: true}, {Label: "Cancel"}},
		OnChoice: func(i int) {
			if i == 0 {
				r.finishResolved = true
				p.stageResolved(r, clean...)
			}
		},
	})
}

func (p *Plugin) hasMarkers(r *repoState, rel string) bool {
	for _, ds := range p.docs {
		if ds.repo == r && ds.rel == rel {
			return len(gitstate.FindConflicts(snapshot(ds.doc.Buffer()))) > 0
		}
	}
	data, err := os.ReadFile(filepath.Join(r.repo.Root(), filepath.FromSlash(rel)))
	if err != nil {
		return true
	}
	return len(gitstate.FindConflicts(strings.Split(string(data), "\n"))) > 0
}

func (p *Plugin) noteUnmarked(r *repoState) {
	r.unmarked = nil
	for _, e := range r.status.Conflicts() {
		if !p.hasMarkers(r, e.Path) {
			if r.unmarked == nil {
				r.unmarked = map[string]bool{}
			}
			r.unmarked[e.Path] = true
		}
	}
}

func conflictsLeft(r *repoState) int {
	return len(r.status.Conflicts()) - len(r.unmarked)
}

func (p *Plugin) resolveOnSave(ds *docState) {
	r := ds.repo
	if r == nil || r.repo == nil || ds.rel == "" || !r.merging && !r.rebasing || r.busy() {
		return
	}
	if e, ok := r.status.Lookup(ds.rel); !ok || !e.Conflict() || !ds.hadMarkers {
		return
	}
	if len(gitstate.FindConflicts(snapshot(ds.doc.Buffer()))) > 0 {
		return
	}
	p.stageResolved(r, ds.rel)
	p.h.SetStatusMessage("Marked " + ds.doc.Name() + " as resolved")
}

func (p *Plugin) abortMerge() {
	r := p.current()
	if r == nil || !r.merging {
		return
	}
	p.h.Confirm(plugin.ConfirmOptions{
		Title:   "Abort Merge",
		Message: "Stop the merge and put every file back the way it was before it started?",
		Buttons: []plugin.Button{{Label: "Abort Merge", Default: true}, {Label: "Cancel"}},
		OnChoice: func(i int) {
			if i != 0 {
				return
			}
			repo := r.repo
			r.run("Aborting merge…", localTimeout, func(ctx context.Context) error { return repo.AbortMerge(ctx) }, func(err error) {
				if err != nil {
					p.fail(r, "merge", err)
					return
				}
				p.reloadAll(r)
				p.panel.message.Clear()
				p.h.SetStatusMessage("Merge aborted")
			})
		},
	})
}

func (p *Plugin) stageResolved(r *repoState, paths ...string) {
	left := 0
	for _, e := range r.status.Conflicts() {
		if !containsPath(paths, e.Path) {
			left++
		}
	}
	repo := r.repo
	r.run("Staging…", localTimeout, func(ctx context.Context) error { return repo.Stage(ctx, paths...) }, func(err error) {
		if err != nil {
			p.fail(r, "add", err)
			return
		}
		r.announceResolved = left == 0
	})
}

func containsPath(paths []string, path string) bool {
	for _, p := range paths {
		if p == path {
			return true
		}
	}
	return false
}

type panelLink struct {
	label string
	run   func()
}

func (k *panel) drawMerge(c draw.Canvas, y, w int, r *repoState) int {
	if r == nil || !r.merging {
		return 0
	}
	return drawOperation(c, y, w, mergeTitle, []panelLink{{finishLabel, k.p.finishMerge}, {abortLabel, k.p.abortMerge}})
}

func drawOperation(c draw.Canvas, y, w int, title string, links []panelLink) int {
	c.TextTruncated(1, y, w-2, title, c.StyleOn(theme.DiagWarning, theme.Sidebar).With(draw.Bold))
	link := c.StyleOn(theme.MDLinkText, theme.Sidebar)
	x := 1
	for i, a := range links {
		if i > 0 {
			x += c.Text(x, y+1, " · ", c.StyleOn(theme.TextMuted, theme.Sidebar))
		}
		width := c.TextMax(x, y+1, max(0, w-1-x), a.label, link)
		run := a.run
		c.OnMouse(draw.Rect{X: x, Y: y + 1, W: width, H: 1}, func(e draw.MouseEvent) {
			if e.Action == draw.MousePress && e.Button == draw.ButtonLeft {
				run()
			}
		})
		x += width
	}
	return mergePanelRow
}
