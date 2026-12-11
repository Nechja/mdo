package code

import (
	cc "mdoffice/internal/core/code"
	"mdoffice/internal/plugin"
)

const quickOpenPreview = 40

func (p *Plugin) registerQuickOpen() {
	p.h.AddCommand(plugin.Command{
		ID: "code.quick-open", Title: "Go to File in Project…", Category: "Go", Keys: []string{"ctrl+p"},
		Scope: plugin.ScopeEditor, Enabled: p.codeActive, Run: p.quickOpen,
	})
}

const previewBytes = 16 << 10

func (p *Plugin) headOf(file string) []string {
	for _, d := range p.h.Documents() {
		if d.Path() == file {
			lines := d.Buffer().Lines()
			return lines[:min(len(lines), quickOpenPreview)]
		}
	}
	data, err := p.h.FS().ReadFile(file)
	if err != nil {
		return []string{plugin.ErrorReason(err)}
	}
	if cc.LooksBinary(data) {
		return []string{"(binary file)"}
	}
	lines := cc.SplitLines(string(data[:min(len(data), previewBytes)]))
	return lines[:min(len(lines), quickOpenPreview)]
}

func (p *Plugin) quickOpen() {
	icons := p.h.Icons()
	recent := map[string]bool{}
	var items []plugin.PickItem
	add := func(file, section string, boost int) {
		items = append(items, plugin.PickItem{
			Label: p.rel(file), Section: section, Icon: icons.ForFile(file), HasIcon: true, Data: file, Boost: boost,
		})
	}
	for _, d := range p.h.Documents() {
		if d.Path() != "" && !recent[d.Path()] {
			recent[d.Path()] = true
			add(d.Path(), "Open", 2)
		}
	}
	picker := p.h.Pick(plugin.PickOptions{
		Title: "Quick Open", Placeholder: "Search files by name (.gitignore respected)", Items: items,
		EmptyText: "No matching files",
		Preview: func(item plugin.PickItem) []string {
			return p.headOf(item.Data.(string))
		},
		OnAccept: func(item plugin.PickItem) {
			file := item.Data.(string)
			if _, err := p.h.OpenDocument(file); err != nil {
				p.h.SetStatusMessage("Cannot open " + p.rel(file) + ": " + plugin.ErrorReason(err))
			}
		},
	})
	if picker == nil {
		return
	}
	picker.SetBusy(true)
	p.index.with(func(files []string) {
		all := append([]plugin.PickItem{}, items...)
		for _, f := range files {
			if !recent[f] {
				all = append(all, plugin.PickItem{Label: p.rel(f), Section: "Files", Icon: icons.ForFile(f), HasIcon: true, Data: f})
			}
		}
		picker.SetItems(all)
		picker.SetBusy(false)
	})
}
