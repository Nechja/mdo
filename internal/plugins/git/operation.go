package git

import (
	"context"
	"strings"

	"mdoffice/internal/core/gitstate"
	"mdoffice/internal/plugin"
	"mdoffice/internal/ui/draw"
)

var operationKinds = []gitstate.OpKind{gitstate.OpMerge, gitstate.OpRebase, gitstate.OpCherryPick, gitstate.OpRevert}

func commandNoun(kind gitstate.OpKind) string {
	if kind == gitstate.OpCherryPick {
		return "Cherry-Pick"
	}
	return gitstate.Operation{Kind: kind}.Title()
}

func operationIDs(kind gitstate.OpKind) (cont, skip, abort string) {
	switch kind {
	case gitstate.OpMerge:
		return "git.commit-merge", "", "git.abort-merge"
	case gitstate.OpRebase:
		return "git.rebase-continue", "git.rebase-skip", "git.rebase-abort"
	}
	noun := strings.ToLower(commandNoun(kind))
	return "git." + noun + "-continue", "git." + noun + "-skip", "git." + noun + "-abort"
}

func (p *Plugin) registerOperations() {
	for _, kind := range operationKinds {
		active := func() bool { r := p.current(); return r != nil && r.operation.Kind == kind }
		visible := func() bool { return active() && p.gitTools() }
		noun := commandNoun(kind)
		keywords := []string{strings.ToLower(noun), "conflict", "in progress", "resolve"}
		cont, skip, abort := operationIDs(kind)
		title := "Continue " + noun
		if kind == gitstate.OpMerge {
			title = "Commit Merge"
		}
		p.h.AddCommand(plugin.Command{ID: cont, Title: title, Category: category, Keywords: append(keywords, "continue", "finish"), Enabled: active, Run: p.continueOperation})
		items := []plugin.MenuItem{{Command: cont, Visible: visible}}
		if skip != "" {
			p.h.AddCommand(plugin.Command{ID: skip, Title: "Skip This Commit in " + noun, Category: category, Keywords: append(keywords, "skip"), Enabled: active, Run: p.skipOperation})
			items = append(items, plugin.MenuItem{Command: skip, Visible: visible})
		}
		p.h.AddCommand(plugin.Command{ID: abort, Title: "Abort " + noun, Category: category, Keywords: append(keywords, "abort", "cancel", "undo"), Enabled: active, Run: p.abortOperation})
		items = append(items, plugin.MenuItem{Command: abort, Visible: visible}, plugin.MenuItem{Command: "git.conflict-resolve", Visible: visible})
		p.h.AddMenuItems(menuGit, 15, items...)
	}
}

func (r *repoState) inMerge() bool { return r.operation.Kind == gitstate.OpMerge }

func (p *Plugin) branchName(r *repoState) string {
	if r.status.Branch.Detached {
		return ""
	}
	return r.status.Branch.Name()
}

func (p *Plugin) progress(r *repoState) string {
	return r.operation.Progress(p.branchName(r))
}

func (k *panel) drawOperation(c draw.Canvas, y, w int, r *repoState) int {
	if r == nil || !r.operation.Active() {
		return 0
	}
	links := []panelLink{{"Continue", k.p.continueOperation}}
	if r.inMerge() {
		links[0].label = finishLabel
	}
	if r.operation.CanSkip() {
		links = append(links, panelLink{"Skip", k.p.skipOperation})
	}
	links = append(links, panelLink{abortLabel, k.p.abortOperation})
	return drawOperationRow(c, y, w, r.operation.Title()+" in progress", links)
}

func (p *Plugin) activeOperation() (*repoState, bool) {
	r := p.current()
	if r == nil || r.repo == nil || !r.operation.Active() {
		p.h.SetStatusMessage("No merge, rebase, cherry-pick or revert is in progress")
		return nil, false
	}
	return r, true
}

func (p *Plugin) continueOperation() {
	r, ok := p.activeOperation()
	if !ok {
		return
	}
	if r.inMerge() {
		p.finishMerge()
		return
	}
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
		p.h.Toast(plugin.ToastWarn, "Resolve "+plural(left, "conflicted file")+" first, then continue the "+r.operation.Noun()+".")
		return
	}
	p.operationStep(r, gitstate.RebaseContinue, "Continuing "+r.operation.Noun()+"…", clean...)
}

func (p *Plugin) skipOperation() {
	r, ok := p.activeOperation()
	if !ok || !r.operation.CanSkip() {
		return
	}
	p.h.Confirm(plugin.ConfirmOptions{
		Title:   "Skip Commit",
		Message: "Leave out the commit the " + r.operation.Noun() + " stopped at? Its changes are dropped.",
		Buttons: []plugin.Button{{Label: "Skip Commit", Danger: true}, {Label: "Cancel", Default: true}},
		OnChoice: func(i int) {
			if i == 0 {
				p.operationStep(r, gitstate.RebaseSkip, "Skipping commit…")
			}
		},
	})
}

func (p *Plugin) abortOperation() {
	r, ok := p.activeOperation()
	if !ok {
		return
	}
	noun := r.operation.Noun()
	message := "Stop the " + noun + " and put every file back the way it was before it started?"
	if r.operation.Kind == gitstate.OpRebase {
		message = "Stop the rebase and put the branch back the way it was before it started?"
	}
	p.h.Confirm(plugin.ConfirmOptions{
		Title:   "Abort " + commandNoun(r.operation.Kind),
		Message: message,
		Buttons: []plugin.Button{{Label: "Abort " + commandNoun(r.operation.Kind), Danger: true}, {Label: "Cancel", Default: true}},
		OnChoice: func(i int) {
			if i == 0 {
				p.operationStep(r, gitstate.RebaseAbort, "Aborting "+noun+"…")
			}
		},
	})
}

func (p *Plugin) operationStep(r *repoState, step gitstate.RebaseStep, label string, resolved ...string) {
	repo, before := r.repo, r.operation
	r.run(label, localTimeout, func(ctx context.Context) error {
		if len(resolved) > 0 {
			if err := repo.Stage(ctx, resolved...); err != nil {
				return err
			}
		}
		return repo.Sequence(ctx, before.Kind, step)
	}, func(err error) {
		p.reloadAll(r)
		after := repo.Operation(contextBackground())
		r.operation = after
		if before.Active() && !after.Active() && r.held != nil {
			p.later(func() { p.reapplyHeld(r) })
		}
		switch {
		case step == gitstate.RebaseAbort && err == nil:
			p.panel.message.Clear()
			p.h.SetStatusMessage(before.Title() + " aborted")
		case err == nil && after.Active():
			p.h.SetStatusMessage(after.Progress(p.branchName(r)) + ": stopped again at the next commit")
		case err == nil:
			p.panel.message.Clear()
			p.h.SetStatusMessage(before.Finished())
		case after.Active():
			p.h.Toast(plugin.ToastWarn, after.Progress(p.branchName(r))+" stopped at conflicts. Resolve them, then Continue, Skip or Abort.")
		default:
			p.fail(r, before.Noun(), err)
		}
	})
}
