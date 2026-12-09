package core

import (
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
	plugin.EarlierVersion
	local  bool
	text   string
	loaded bool
}

func (p *Plugin) registerVersions() {
	p.h.AddCommand(plugin.Command{
		ID: comparePrevious, Title: "Compare with Previous Version…", Category: "Edit",
		Keywords: versionKeywords, Enabled: p.hasSavedDocument, Run: p.comparePrevious,
	})
}

func (p *Plugin) comparePrevious() {
	d := p.h.ActiveDocument()
	if !p.hasSavedDocument() {
		p.h.Toast(plugin.ToastInfo, "Open a saved note to see its earlier versions.")
		return
	}
	now := time.Now()
	path := d.Path()
	var versions []*version
	for _, v := range p.h.LocalVersions(path) {
		v := v
		versions = append(versions, &version{local: true, EarlierVersion: plugin.EarlierVersion{
			At: v.At, When: gitstate.VersionTime(now, v.At), Label: history.Label(now, v),
			Load: func() ([]byte, error) { return p.h.ReadLocalVersion(path, v) },
		}})
	}
	p.gatherVersions(d, plugin.VersionSources(p.h), versions)
}

func (p *Plugin) gatherVersions(d plugin.Document, sources []plugin.VersionSource, versions []*version) {
	if len(sources) == 0 {
		p.pickVersion(d, versions)
		return
	}
	source, rest := sources[0], sources[1:]
	if source.Versions == nil {
		p.gatherVersions(d, rest, versions)
		return
	}
	source.Versions(d, func(more []plugin.EarlierVersion) {
		for _, v := range more {
			versions = append(versions, &version{EarlierVersion: v})
		}
		p.gatherVersions(d, rest, versions)
	})
}

func (p *Plugin) versionOffers() []plugin.VersionOffer {
	var offers []plugin.VersionOffer
	for _, source := range plugin.VersionSources(p.h) {
		if source.Offer == nil {
			continue
		}
		if offer, ok := source.Offer(); ok {
			offers = append(offers, offer)
		}
	}
	return offers
}

func (p *Plugin) pickVersion(d plugin.Document, versions []*version) {
	if len(versions) == 0 {
		p.explainNoVersions(d)
		return
	}
	slices.SortStableFunc(versions, func(a, b *version) int { return b.At.Compare(a.At) })
	now := time.Now()
	items := func(query string) []plugin.PickItem {
		query = strings.ToLower(strings.TrimSpace(query))
		var out []plugin.PickItem
		for _, v := range versions {
			if query != "" && !strings.Contains(strings.ToLower(v.Label), query) && !strings.Contains(strings.ToLower(v.text), query) {
				continue
			}
			out = append(out, plugin.PickItem{Label: v.Label, Section: history.Day(now, v.At), Hint: gitstate.Ago(now, v.At), Data: v})
		}
		return out
	}
	var actions []plugin.PickAction
	for _, offer := range p.versionOffers() {
		actions = append(actions, offer.Action)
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
			return versionLines(v.text)
		},
		OnAccept: func(item plugin.PickItem) { p.compareWithVersion(d, item.Data.(*version)) },
	})
	picker.SetBusy(true)
	plugin.Async(p.h, func() ([]string, error) {
		texts := make([]string, len(versions))
		for i, v := range versions {
			if i >= versionTextLimit && !v.local {
				continue
			}
			data, _ := v.Load()
			texts[i] = string(data)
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

func versionLines(text string) []string {
	lines := strings.Split(text, "\n")
	return lines[:min(len(lines), 40)]
}

func (p *Plugin) explainNoVersions(d plugin.Document) {
	text := d.Name() + " has no earlier versions yet: MDO keeps one each time the note is saved."
	for _, offer := range p.versionOffers() {
		p.h.ToastWithAction(plugin.ToastInfo, text+" "+offer.Toast, plugin.ToastAction{Label: offer.Label, Run: offer.Action.Run})
		return
	}
	p.h.Toast(plugin.ToastInfo, text)
}

func (p *Plugin) compareWithVersion(d plugin.Document, v *version) {
	if v.loaded && v.text != "" {
		p.openVersion(d, v, v.text)
		return
	}
	done := p.h.Busy("Loading the version from " + v.When + "…")
	plugin.Async(p.h, v.Load, func(data []byte, err error) {
		done()
		if err != nil {
			p.h.Toast(plugin.ToastError, "Could not load the version from "+v.When+": "+plugin.ErrorReason(err))
			return
		}
		p.openVersion(d, v, string(data))
	})
}

func (p *Plugin) openVersion(d plugin.Document, v *version, before string) {
	p.h.OpenCompare(plugin.CompareRequest{Title: d.Name(), BeforeLabel: v.When, AfterLabel: "Now", Before: before, Doc: d, Restore: true, UseLabel: "use this"})
}
