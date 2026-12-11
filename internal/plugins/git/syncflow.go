package git

import (
	"context"
	"os"
	"strings"
	"time"

	"mdoffice/internal/core/buffer"
	"mdoffice/internal/core/gitstate"
	"mdoffice/internal/plugin"
)

const retryDelay = 200 * time.Millisecond

func (p *Plugin) offerReplace(r *repoState, u gitstate.Upstream) {
	branch := u.Branch()
	message := "You rebased " + branch + " after pushing it. The " + plural(u.Behind, "commit") + " on " + u.Name + " " + isAre(u.Behind) + " the same changes as yours before the rebase. Replace the Server Copy puts your rebased " + branch + " there instead, and stops if someone pushed something new meanwhile. Merging would bring the old copies back next to the new ones."
	p.h.Confirm(plugin.ConfirmOptions{
		Title:   "Replace the Server Copy",
		Message: message,
		Buttons: []plugin.Button{{Label: "Replace the Server Copy", Default: true}, {Label: "Merge Anyway", Danger: true}, {Label: "Cancel"}},
		OnChoice: func(i int) {
			switch i {
			case 0:
				p.replaceUpstream(r, u)
			case 1:
				p.mergeUpstream(r, u, true)
			}
		},
	})
}

func (p *Plugin) replaceUpstream(r *repoState, u gitstate.Upstream) {
	repo := r.repo
	r.run("Replacing "+u.Name+"…", remoteTimeout, func(ctx context.Context) error { return repo.ReplaceUpstream(ctx, u) }, func(err error) {
		switch {
		case gitstate.KindOf(err) == gitstate.FailRejected || err != nil && strings.Contains(gitstate.Output(err), "stale info"):
			p.h.ToastWithAction(plugin.ToastWarn, "Nothing replaced: someone pushed to "+u.Name+" meanwhile. Sync again to see their changes.", plugin.ToastAction{Label: "Sync", Run: p.sync})
		case err != nil:
			p.fail(r, "push", err)
		default:
			p.dismissFailures(r)
			p.h.Toast(plugin.ToastSuccess, "Replaced the server copy of "+u.Branch()+" with your rebased commits.")
		}
	})
}

func firstMarker(data []byte) int {
	for i, line := range strings.Split(string(data), "\n") {
		if strings.HasPrefix(line, "<<<<<<<") {
			return i
		}
	}
	return 0
}

func (p *Plugin) openFirstConflict(r *repoState, rel string) {
	r.jumpTo = rel
	r.stamp = ""
	r.load()
}

func (p *Plugin) jumpToConflict(r *repoState) {
	rel := r.jumpTo
	if rel == "" {
		return
	}
	r.jumpTo = ""
	if e, ok := r.status.Lookup(rel); !ok || !e.Conflict() {
		return
	}
	abs := r.repo.Abs(rel)
	data, err := os.ReadFile(abs)
	if err != nil || gitstate.IsBinary(data) {
		return
	}
	if _, err := p.h.OpenDocumentAt(abs, buffer.Pos{Line: firstMarker(data)}); err != nil {
		p.h.Logf("git: open %s: %v", rel, err)
		return
	}
	p.h.FocusEditor()
}

func (p *Plugin) reapplyHeld(r *repoState) {
	plan := r.held
	if plan == nil {
		return
	}
	if r.busy() {
		p.h.After(retryDelay, func() { p.reapplyHeld(r) })
		return
	}
	r.held = nil
	push := r.heldPush
	repo := r.repo
	var res applied
	var committed bool
	r.run("Bringing back your edits…", localTimeout, func(ctx context.Context) error {
		u, err := repo.Upstream(ctx)
		committed = err == nil && u.Head != plan.upstream.Head
		res, err = applyDirty(ctx, repo, *plan, theirsMarker(*plan))
		return err
	}, func(err error) {
		p.reloadAll(r)
		switch {
		case err != nil:
			p.fail(r, "restore", err)
		case len(res.conflict) > 0:
			p.h.Toast(plugin.ToastWarn, "Your set-aside edits and the merge overlap in "+strings.Join(res.conflict, ", ")+": choose at the markers.")
			p.openFirstConflict(r, res.conflict[0])
		case len(plan.touched()) > 0:
			p.h.SetStatusMessage("Your set-aside edits are back")
		}
		if committed && push {
			p.later(func() { p.pushRepo(r, false) })
		}
	})
}

func (p *Plugin) keepExportsOut(r *repoState) {
	if r.exportsKept || r.repo == nil || r.repo.Bare() || r != p.vault {
		return
	}
	dir := p.h.Settings().Notes.ExportsDir()
	if scope := p.vaultScope(r); scope != "" {
		dir = scope + "/" + dir
	}
	prefix := strings.Trim(dir, "/") + "/"
	found := false
	for _, e := range r.status.Untracked() {
		found = found || strings.HasPrefix(e.Path, prefix)
	}
	if !found {
		return
	}
	r.exportsKept = true
	repo := r.repo
	plugin.Async(p.h, func() (struct{}, error) {
		return struct{}{}, repo.ExcludeLocally(context.Background(), "/"+prefix)
	}, func(_ struct{}, err error) {
		if err != nil {
			p.h.Logf("git: exclude %s: %v", prefix, err)
			return
		}
		r.stamp = ""
		r.scheduleRefresh()
		p.h.SetStatusMessage("Exports stay out of git: " + prefix + " is listed in this copy's .git/info/exclude")
	})
}
