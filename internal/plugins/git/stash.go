package git

import (
	"context"
	"strings"

	"mdoffice/internal/core/gitstate"
	"mdoffice/internal/plugin"
)

func (p *Plugin) stashChanges() {
	r, ok := p.requireWorkTree()
	if !ok {
		return
	}
	switch {
	case r.operation.Active():
		p.h.Toast(plugin.ToastWarn, "Finish the "+r.operation.Noun()+" first: Continue or Abort it, then stash.")
		return
	case len(r.status.Conflicts()) > 0:
		p.h.Toast(plugin.ToastWarn, "Resolve the conflicts first, then stash.")
		return
	case r.status.Dirty() == 0:
		p.h.Toast(plugin.ToastInfo, "Nothing to stash: no changed files.")
		return
	}
	p.h.Prompt(plugin.PromptOptions{
		Title: "Stash Changes", Label: "Note", Placeholder: "what you were doing (optional)",
		OnAccept: func(note string) { p.stash(r, strings.TrimSpace(note)) },
	})
}

func (p *Plugin) stash(r *repoState, note string) {
	p.saveRepoDocs(r)
	repo := r.repo
	n := r.status.Dirty()
	r.run("Stashing…", localTimeout, func(ctx context.Context) error { return repo.Stash(ctx, note) }, func(err error) {
		if err != nil {
			p.fail(r, "stash", err)
			return
		}
		p.reloadAll(r)
		text := "Stashed " + plural(n, "changed file")
		if note != "" {
			text += " as “" + note + "”"
		}
		p.h.Toast(plugin.ToastSuccess, text+". Apply Stash brings them back.")
	})
}

func (p *Plugin) applyStash() {
	r, ok := p.requireWorkTree()
	if !ok {
		return
	}
	if r.operation.Active() {
		p.h.Toast(plugin.ToastWarn, "Finish the "+r.operation.Noun()+" first: Continue or Abort it, then apply the stash.")
		return
	}
	repo := r.repo
	plugin.Async(p.h, func() ([]gitstate.Stash, error) {
		return repo.Stashes(context.Background())
	}, func(stashes []gitstate.Stash, err error) {
		if err != nil {
			p.fail(r, "stash", err)
			return
		}
		if len(stashes) == 0 {
			p.h.Toast(plugin.ToastInfo, "No stashed changes. Stash Changes… puts your edits aside.")
			return
		}
		items := make([]plugin.PickItem, len(stashes))
		for i, s := range stashes {
			items[i] = plugin.PickItem{Label: s.Title(), Detail: s.Ref, Hint: gitstate.Ago(p.now(), s.At), Data: s}
		}
		p.h.Pick(plugin.PickOptions{
			Title: "Apply Stash", Placeholder: "Choose the stashed changes to bring back", Items: items,
			OnAccept: func(item plugin.PickItem) { p.popStash(r, item.Data.(gitstate.Stash)) },
		})
	})
}

func (p *Plugin) popStash(r *repoState, s gitstate.Stash) {
	p.saveRepoDocs(r)
	repo := r.repo
	var stopped []string
	r.run("Applying stash…", localTimeout, func(ctx context.Context) error {
		err := repo.ApplyStash(ctx, s.Ref)
		if err != nil {
			stopped = unmergedPaths(ctx, repo)
		}
		return err
	}, func(err error) {
		p.reloadAll(r)
		switch {
		case err == nil:
			p.h.Toast(plugin.ToastSuccess, "Applied “"+s.Title()+"”: your stashed changes are back.")
		case len(stopped) > 0:
			p.h.Toast(plugin.ToastWarn, "The stash and your files overlap in "+strings.Join(stopped, ", ")+": choose at the markers. The stash stays in the list until you drop it.")
			p.openFirstConflict(r, stopped[0])
		case gitstate.KindOf(err) == gitstate.FailOverwrite || strings.Contains(gitstate.Output(err), "would be overwritten") || strings.Contains(gitstate.Output(err), "already exists"):
			p.h.Toast(plugin.ToastWarn, "Not applied: you changed files the stash changes too. Stash those edits first, then apply this one.")
		default:
			p.fail(r, "stash", err)
		}
	})
}
