package git

import (
	"context"

	"mdoffice/internal/core/gitstate"
	"mdoffice/internal/plugin"
	"mdoffice/internal/ui/draw"
)

const rebaseTitle = "Rebase in progress"

func (p *Plugin) registerRebase() {
	rebasing := func() bool { r := p.current(); return r != nil && r.rebasing }
	keywords := []string{"rebase", "conflict"}
	p.h.AddCommand(plugin.Command{ID: "git.rebase-continue", Title: "Continue Rebase", Category: category, Keywords: keywords, Enabled: rebasing, Run: p.continueRebase})
	p.h.AddCommand(plugin.Command{ID: "git.rebase-skip", Title: "Skip This Commit in Rebase", Category: category, Keywords: keywords, Enabled: rebasing, Run: p.skipRebase})
	p.h.AddCommand(plugin.Command{ID: "git.rebase-abort", Title: "Abort Rebase", Category: category, Keywords: keywords, Enabled: rebasing, Run: p.abortRebase})
	visible := func() bool { return rebasing() && p.gitTools() }
	p.h.AddMenuItems(menuGit, 16, plugin.MenuItem{Command: "git.rebase-continue", Visible: visible}, plugin.MenuItem{Command: "git.rebase-skip", Visible: visible}, plugin.MenuItem{Command: "git.rebase-abort", Visible: visible})
}

func (k *panel) drawRebase(c draw.Canvas, y, w int, r *repoState) int {
	if r == nil || !r.rebasing {
		return 0
	}
	return drawOperation(c, y, w, rebaseTitle, []panelLink{{"Continue", k.p.continueRebase}, {"Skip", k.p.skipRebase}, {abortLabel, k.p.abortRebase}})
}

func (p *Plugin) continueRebase() {
	r := p.current()
	if r == nil || !r.rebasing {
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
		p.h.Toast(plugin.ToastWarn, "Resolve "+plural(left, "conflicted file")+" first, then continue the rebase.")
		return
	}
	p.rebaseStep(r, gitstate.RebaseContinue, "Continuing rebase…", "Rebase continued", clean...)
}

func (p *Plugin) skipRebase() {
	r := p.current()
	if r == nil || !r.rebasing {
		return
	}
	p.h.Confirm(plugin.ConfirmOptions{
		Title:   "Skip Commit",
		Message: "Leave out the commit the rebase stopped at? Its changes are dropped from the rebased branch.",
		Buttons: []plugin.Button{{Label: "Skip Commit", Danger: true}, {Label: "Cancel", Default: true}},
		OnChoice: func(i int) {
			if i == 0 {
				p.rebaseStep(r, gitstate.RebaseSkip, "Skipping commit…", "Skipped the commit")
			}
		},
	})
}

func (p *Plugin) abortRebase() {
	r := p.current()
	if r == nil || !r.rebasing {
		return
	}
	p.h.Confirm(plugin.ConfirmOptions{
		Title:   "Abort Rebase",
		Message: "Stop the rebase and put the branch back the way it was before it started?",
		Buttons: []plugin.Button{{Label: "Abort Rebase", Default: true}, {Label: "Cancel"}},
		OnChoice: func(i int) {
			if i == 0 {
				p.rebaseStep(r, gitstate.RebaseAbort, "Aborting rebase…", "Rebase aborted")
			}
		},
	})
}

func (p *Plugin) rebaseStep(r *repoState, step gitstate.RebaseStep, label, done string, resolved ...string) {
	repo := r.repo
	r.run(label, localTimeout, func(ctx context.Context) error {
		if len(resolved) > 0 {
			if err := repo.Stage(ctx, resolved...); err != nil {
				return err
			}
		}
		return repo.Rebase(ctx, step)
	}, func(err error) {
		p.reloadAll(r)
		switch {
		case err == nil && repo.RebaseInProgress():
			p.h.SetStatusMessage(done + "; it stopped again at the next commit")
		case err == nil:
			p.h.SetStatusMessage(done)
		case repo.RebaseInProgress():
			p.h.Toast(plugin.ToastWarn, "The rebase stopped at conflicts. Resolve them, then Continue, Skip or Abort.")
		default:
			p.fail(r, "rebase", err)
		}
	})
}
