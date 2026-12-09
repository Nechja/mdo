package git

import (
	"context"
	"slices"
	"strings"
	"time"

	"mdoffice/internal/core/gitstate"
	"mdoffice/internal/core/history"
	"mdoffice/internal/plugin"
)

var versionKeywords = []string{"compare", "changes", "what changed", "diff", "versions", "history", "track changes", "restore", "older", "backup"}

const versionTextLimit = 120

type version struct {
	at     time.Time
	when   string
	label  string
	local  *history.Version
	commit *gitstate.Commit
	text   string
	loaded bool
}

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
	now := p.now()
	var versions []*version
	for _, v := range p.h.LocalVersions(d.Path()) {
		v := v
		versions = append(versions, &version{at: v.At, when: gitstate.VersionTime(now, v.At), label: history.Label(now, v), local: &v})
	}
	ds, ok := p.docState(d)
	if !ok {
		p.pickVersion(d, versions, nil, "")
		return
	}
	repo, rel := ds.repo.repo, ds.rel
	plugin.Async(p.h, func() ([]gitstate.Commit, error) {
		ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
		defer cancel()
		return repo.Log(ctx, rel, historyLimit)
	}, func(commits []gitstate.Commit, err error) {
		if err == nil {
			for _, c := range commits {
				c := c
				note := gitstate.VersionNote(c.Subject)
				if note != c.Subject {
					note = strings.ToLower(note)
				}
				when := gitstate.VersionTime(now, c.When)
				versions = append(versions, &version{at: c.When, when: when, label: when + " · " + note, commit: &c})
			}
		}
		p.pickVersion(d, versions, repo, rel)
	})
}

func (p *Plugin) pickVersion(d plugin.Document, versions []*version, repo gitstate.Repo, rel string) {
	if len(versions) == 0 {
		p.explainNoVersions(d)
		return
	}
	slices.SortStableFunc(versions, func(a, b *version) int { return b.at.Compare(a.at) })
	now := p.now()
	items := func(query string) []plugin.PickItem {
		query = strings.ToLower(strings.TrimSpace(query))
		var out []plugin.PickItem
		for _, v := range versions {
			if query != "" && !strings.Contains(strings.ToLower(v.label), query) && !strings.Contains(strings.ToLower(v.text), query) {
				continue
			}
			out = append(out, plugin.PickItem{Label: v.label, Section: history.Day(now, v.at), Hint: gitstate.Ago(now, v.at), Data: v})
		}
		return out
	}
	var actions []plugin.PickAction
	if p.canSetUpBackup() {
		actions = append(actions, plugin.PickAction{Label: "Also keep copies off this computer", Detail: "Set Up Vault Backup…", Run: p.setUpBackup})
	}
	picker := p.h.Pick(plugin.PickOptions{
		Title: "Compare " + d.Name() + " with", Placeholder: "Pick an earlier version, or type words it contained",
		Items: items(""), Unfiltered: true, Actions: actions, EmptyText: "No version contains that",
		OnQuery: func(query string, picker plugin.Picker) { picker.SetItems(items(query)) },
		Preview: func(item plugin.PickItem) []string {
			v := item.Data.(*version)
			if !v.loaded {
				return []string{"Loading…"}
			}
			return previewLines(v.text)
		},
		OnAccept: func(item plugin.PickItem) {
			p.compareWithEarlier(d, repo, rel, item.Data.(*version))
		},
	})
	picker.SetBusy(true)
	path := d.Path()
	h := p.h
	plugin.Async(p.h, func() ([]string, error) {
		texts := make([]string, len(versions))
		for i, v := range versions {
			if i >= versionTextLimit && v.commit != nil {
				continue
			}
			texts[i] = loadVersion(h, path, repo, rel, v)
		}
		return texts, nil
	}, func(texts []string, _ error) {
		for i, v := range versions {
			v.text, v.loaded = texts[i], true
		}
		picker.SetItems(items(picker.Query()))
		picker.SetBusy(false)
	})
}

func loadVersion(h plugin.Host, path string, repo gitstate.Repo, rel string, v *version) string {
	if v.local != nil {
		data, _ := h.ReadLocalVersion(path, *v.local)
		return string(data)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	data, _ := repo.Show(ctx, v.commit.Hash, rel)
	return string(data)
}

func previewLines(text string) []string {
	lines := strings.Split(text, "\n")
	return lines[:min(len(lines), 40)]
}

func (p *Plugin) explainNoVersions(d plugin.Document) {
	text := d.Name() + " has no earlier versions yet: MDO keeps one each time the note is saved."
	if p.canSetUpBackup() {
		p.offerSetUp(text + " To also keep copies off this computer, set up Vault Backup.")
		return
	}
	p.h.Toast(plugin.ToastInfo, text)
}

func (p *Plugin) compareWithEarlier(d plugin.Document, repo gitstate.Repo, rel string, v *version) {
	if v.commit != nil {
		p.compareWithVersion(d, repo, rel, *v.commit, v.when)
		return
	}
	data, err := p.h.ReadLocalVersion(d.Path(), *v.local)
	if err != nil {
		p.h.Toast(plugin.ToastError, "Could not load the version from "+v.label+": "+plugin.ErrorReason(err))
		return
	}
	p.h.OpenCompare(plugin.CompareRequest{Title: d.Name(), BeforeLabel: v.when, AfterLabel: "Now", Before: string(data), Doc: d, Restore: true, UseLabel: "use this"})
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
		p.h.OpenCompare(plugin.CompareRequest{Title: d.Name(), BeforeLabel: when, AfterLabel: "Now", Before: string(data), Doc: d, Restore: true, UseLabel: "use this"})
	})
}
