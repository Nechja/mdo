package git

import (
	"context"
	"time"

	"mdoffice/internal/core/gitstate"
	"mdoffice/internal/plugin"
)

var versionKeywords = []string{"compare", "changes", "what changed", "diff", "versions", "history", "track changes", "restore", "older", "backup"}

func (p *Plugin) registerVersions() {
	p.h.AddCommand(plugin.Command{
		ID: "compare.previous", Title: "Compare with Previous Version…", Category: "Edit",
		Keywords: versionKeywords, Enabled: p.hasNoteOpen, Run: p.comparePrevious,
	})
}

func (p *Plugin) hasNoteOpen() bool {
	d := p.h.ActiveDocument()
	return d != nil && !d.Untitled() && p.h.VirtualKey(d) == ""
}

func (p *Plugin) comparePrevious() {
	d := p.h.ActiveDocument()
	if !p.hasNoteOpen() {
		p.h.Toast(plugin.ToastInfo, "Open a saved note to see its earlier versions.")
		return
	}
	ds, ok := p.docState(d)
	if !ok {
		p.offerSetUp(d.Name() + " has no earlier versions yet: MDO keeps them with Vault Backup, which saves a version of your notes as you work.")
		return
	}
	repo, rel := ds.repo.repo, ds.rel
	plugin.Async(p.h, func() ([]gitstate.Commit, error) {
		ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
		defer cancel()
		return repo.Log(ctx, rel, historyLimit)
	}, func(commits []gitstate.Commit, err error) {
		if err != nil || len(commits) == 0 {
			if !p.backingUp() {
				p.offerSetUp(d.Name() + " has not been backed up yet, so there are no earlier versions.")
				return
			}
			p.h.Toast(plugin.ToastInfo, d.Name()+" has not been backed up yet, so there are no earlier versions. Run Git: Commit Vault Now to keep a version.")
			return
		}
		now := p.now()
		items := make([]plugin.PickItem, len(commits))
		for i, c := range commits {
			when := gitstate.VersionTime(now, c.When)
			note := gitstate.VersionNote(c.Subject)
			items[i] = plugin.PickItem{Label: when, Detail: note, Hint: gitstate.Ago(now, c.When), FilterText: when + " " + c.Subject, Data: c}
		}
		p.h.Pick(plugin.PickOptions{
			Title: "Compare " + d.Name() + " with", Placeholder: "Pick an earlier version · newest first",
			Items: items, EmptyText: "No earlier versions",
			OnAccept: func(item plugin.PickItem) {
				p.compareWithVersion(d, repo, rel, item.Data.(gitstate.Commit), item.Label)
			},
		})
	})
}

func (p *Plugin) compareWithVersion(d plugin.Document, repo gitstate.Repo, rel string, c gitstate.Commit, when string) {
	done := p.h.Busy("Loading the version from " + when + "…")
	plugin.Async(p.h, func() ([]byte, error) {
		ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
		defer cancel()
		return repo.Show(ctx, c.Hash, rel)
	}, func(data []byte, err error) {
		done()
		if err != nil {
			p.h.Toast(plugin.ToastError, "Could not load the version from "+when+": "+lastLine(gitstate.Output(err)))
			return
		}
		p.h.OpenCompare(plugin.CompareRequest{Title: d.Name(), BeforeLabel: when, AfterLabel: "Now", Before: string(data), Doc: d, Restore: true})
	})
}
