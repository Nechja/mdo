package git

import (
	"context"
	"time"

	"mdoffice/internal/core/gitstate"
	"mdoffice/internal/plugin"
)

func (p *Plugin) loadRefs(r *repoState, then func([]gitstate.Ref)) {
	repo := r.repo
	plugin.Async(p.h, func() ([]gitstate.Ref, error) {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		return repo.Refs(ctx)
	}, func(refs []gitstate.Ref, err error) {
		if err != nil {
			p.fail(r, "branch", err)
			return
		}
		then(refs)
	})
}

func (p *Plugin) refItems(refs []gitstate.Ref, includeRemote bool) []plugin.PickItem {
	local := map[string]bool{}
	for _, ref := range refs {
		if !ref.Remote {
			local[ref.Name] = true
		}
	}
	var items []plugin.PickItem
	for _, ref := range refs {
		if ref.Remote && (!includeRemote || local[remoteBranch(ref.Name)]) {
			continue
		}
		section, detail := "Branches", ref.Subject
		if ref.Remote {
			section = "Remote branches"
		}
		hint := gitstate.Ago(p.now(), ref.When)
		if ref.Track != "" {
			hint = ref.Track + " " + hint
		}
		items = append(items, plugin.PickItem{Label: ref.Name, Detail: detail, Hint: hint, Section: section, Current: ref.Current, Data: ref})
	}
	return items
}

func remoteBranch(name string) string {
	for i := 0; i < len(name); i++ {
		if name[i] == '/' {
			return name[i+1:]
		}
	}
	return name
}

func (p *Plugin) branchPicker() {
	r, ok := p.requireWorkTree()
	if !ok {
		return
	}
	p.loadRefs(r, func(refs []gitstate.Ref) {
		p.h.Pick(plugin.PickOptions{
			Title: "Switch Branch", Placeholder: "Type a branch name", Items: p.refItems(refs, true),
			EmptyText: "No branch matches",
			Actions: []plugin.PickAction{
				{Label: "Create new branch…", Detail: "from " + r.status.Branch.Name(), Run: p.createBranch},
			},
			OnAccept: func(item plugin.PickItem) {
				ref := item.Data.(gitstate.Ref)
				if ref.Current {
					return
				}
				p.switchTo(r, ref)
			},
		})
	})
}

func (p *Plugin) switchTo(r *repoState, ref gitstate.Ref) {
	p.saveRepoDocs(r)
	repo := r.repo
	r.run("Switching to "+ref.Name+"…", localTimeout, func(ctx context.Context) error { return repo.Switch(ctx, ref) }, func(err error) {
		if err != nil {
			p.fail(r, "switch", err)
			return
		}
		r.compare = nil
		p.reloadAll(r)
		p.h.Toast(plugin.ToastSuccess, "Switched to "+ref.Name+".")
	})
}

func (p *Plugin) reloadAll(r *repoState) {
	for _, ds := range p.docs {
		if ds.repo == r && !ds.doc.Modified() {
			_ = p.h.ReloadDocument(ds.doc)
		}
	}
}

func (p *Plugin) createBranch() {
	r, ok := p.requireWorkTree()
	if !ok {
		return
	}
	repo := r.repo
	p.h.Prompt(plugin.PromptOptions{
		Title: "Create Branch", Label: "Name", Placeholder: "feature/my-change",
		Validate: gitstate.ValidBranchName,
		OnAccept: func(name string) {
			r.run("Creating "+name+"…", localTimeout, func(ctx context.Context) error { return repo.CreateBranch(ctx, name) }, func(err error) {
				if err != nil {
					p.fail(r, "switch", err)
					return
				}
				p.h.Toast(plugin.ToastSuccess, "Created and switched to "+name+".")
			})
		},
	})
}

func (p *Plugin) deleteBranchPicker() {
	r, ok := p.requireWorkTree()
	if !ok {
		return
	}
	p.loadRefs(r, func(refs []gitstate.Ref) {
		var items []plugin.PickItem
		for _, it := range p.refItems(refs, false) {
			if !it.Current {
				items = append(items, it)
			}
		}
		p.h.Pick(plugin.PickOptions{
			Title: "Delete Branch", Placeholder: "Choose a branch to delete", Items: items,
			EmptyText: "No other local branches",
			OnAccept:  func(item plugin.PickItem) { p.confirmDelete(r, item.Data.(gitstate.Ref).Name) },
		})
	})
}

func (p *Plugin) confirmDelete(r *repoState, name string) {
	repo := r.repo
	p.h.Confirm(plugin.ConfirmOptions{
		Title: "Delete Branch", Message: "Delete the branch " + name + "?",
		Buttons: []plugin.Button{{Label: "Delete", Danger: true}, {Label: "Cancel", Default: true}},
		OnChoice: func(i int) {
			if i != 0 {
				return
			}
			r.run("Deleting "+name+"…", localTimeout, func(ctx context.Context) error { return repo.DeleteBranch(ctx, name, false) }, func(err error) {
				if gitstate.KindOf(err) == gitstate.FailNotFullyMerged {
					p.confirmDeleteUnmerged(r, name)
					return
				}
				if err != nil {
					p.fail(r, "branch", err)
					return
				}
				p.h.Toast(plugin.ToastSuccess, "Deleted "+name+".")
			})
		},
	})
}

func (p *Plugin) confirmDeleteUnmerged(r *repoState, name string) {
	repo := r.repo
	p.h.Confirm(plugin.ConfirmOptions{
		Title: "Branch Not Merged", Message: name + " has commits that are not merged anywhere else. Delete it anyway and lose them?",
		Buttons: []plugin.Button{{Label: "Delete Anyway", Danger: true}, {Label: "Keep", Default: true}},
		OnChoice: func(i int) {
			if i != 0 {
				return
			}
			r.run("Deleting "+name+"…", localTimeout, func(ctx context.Context) error { return repo.DeleteBranch(ctx, name, true) }, func(err error) {
				p.fail(r, "branch", err)
				if err == nil {
					p.h.Toast(plugin.ToastSuccess, "Deleted "+name+".")
				}
			})
		},
	})
}

func (p *Plugin) fileHistory() {
	if d := p.h.ActiveDocument(); d != nil {
		if rt, isRev := p.revTabs[d.ID()]; isRev {
			p.history(rt.tab.req.repo, rt.tab.req.newPath)
			return
		}
	}
	r, ds, ok := p.activeEntry()
	if !ok {
		return
	}
	p.history(r, ds.rel)
}

func (p *Plugin) repoHistory() {
	if r, ok := p.requireWorkTree(); ok {
		p.history(r, "")
	}
}

const historyLimit = 500

func (p *Plugin) history(r *repoState, rel string) {
	repo := r.repo
	plugin.Async(p.h, func() ([]gitstate.Commit, error) {
		ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
		defer cancel()
		return repo.Log(ctx, rel, historyLimit)
	}, func(commits []gitstate.Commit, err error) {
		if err != nil {
			if !r.status.Branch.Initial {
				p.fail(r, "log", err)
				return
			}
		}
		title := "History"
		if rel != "" {
			title = "History of " + rel
		}
		items := make([]plugin.PickItem, len(commits))
		for i, c := range commits {
			items[i] = plugin.PickItem{Label: c.Subject, Detail: c.Short + " · " + c.Author, Hint: gitstate.Ago(p.now(), c.When), FilterText: c.Subject + " " + c.Author + " " + c.Short, Data: c}
		}
		placeholder := "Filter · Enter changes · Alt+P patch · Alt+C copies the hash"
		if rel != "" {
			placeholder = "Filter commits · Alt+C copies the hash"
		}
		p.h.Pick(plugin.PickOptions{
			Title: title, Placeholder: placeholder, Items: items, Actions: p.historyLinks(rel),
			EmptyText: "No commits yet",
			Keys: []plugin.PickKey{
				{Key: "alt+c", Run: func(item plugin.PickItem) { p.copyHash(item.Data.(gitstate.Commit)) }},
				{Key: "alt+p", Run: func(item plugin.PickItem) { p.openCommit(r, item.Data.(gitstate.Commit)) }},
			},
			OnAccept: func(item plugin.PickItem) {
				c := item.Data.(gitstate.Commit)
				if rel == "" {
					p.openCommitChanges(r, c)
					return
				}
				p.commitActions(r, c, rel)
			},
		})
	})
}

func (p *Plugin) copyHash(c gitstate.Commit) {
	p.h.CopyText(c.Hash)
	p.h.Toast(plugin.ToastInfo, "Copied "+c.Short+" to the clipboard.")
}

func (p *Plugin) openCommit(r *repoState, c gitstate.Commit) { p.openCommitAt(r, c, "") }

func (p *Plugin) openCommitAt(r *repoState, c gitstate.Commit, rel string) {
	repo := r.repo
	done := p.h.Busy("Loading commit…")
	plugin.Async(p.h, func() ([]byte, error) {
		ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
		defer cancel()
		return repo.ShowCommit(ctx, c.Hash)
	}, func(data []byte, err error) {
		done()
		if err != nil {
			p.fail(r, "show", err)
			return
		}
		d := p.h.OpenVirtualDocument(plugin.VirtualDocument{
			Key: commitKind + repo.Root() + "\x00" + c.Hash, Name: c.Short + " " + c.Subject,
			Content: string(data), LanguageHint: c.Short + ".diff",
		})
		if d != nil && rel != "" {
			p.revealPatchFile(d, rel)
		}
	})
}

func (p *Plugin) commitActions(r *repoState, c gitstate.Commit, rel string) {
	p.h.Pick(plugin.PickOptions{
		Title: c.Short + " " + c.Subject, Placeholder: "What do you want to see?",
		Items: []plugin.PickItem{
			{Label: "Open File at This Revision", Detail: "read-only", Data: 0},
			{Label: "Show Changes in This Commit", Data: 1},
			{Label: "Copy Commit Hash", Data: 2},
		},
		OnAccept: func(item plugin.PickItem) {
			switch item.Data.(int) {
			case 0:
				p.openRevision(r, c.Hash, rel, c.Short)
			case 1:
				p.openCommitDiff(r, c, rel)
			case 2:
				p.copyHash(c)
			}
		},
	})
}
