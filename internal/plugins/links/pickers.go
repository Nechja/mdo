package links

import (
	"strings"

	"mdoffice/internal/core/buffer"
	"mdoffice/internal/core/vault"
	"mdoffice/internal/icons"
	"mdoffice/internal/plugin"
)

const pickerPreviewLines = 40

func (p *Plugin) registerPickers() {
	p.command("orphans", "Show Orphans", p.showOrphans, "alt+shift+o")
	p.command("unresolved", "Show Unresolved Links", p.showUnresolved, "alt+shift+u")
}

type pickTarget struct {
	path string
	pos  buffer.Pos
}

func (p *Plugin) previewTarget(item plugin.PickItem) []string {
	target, ok := item.Data.(pickTarget)
	if !ok {
		return nil
	}
	text, _ := p.h.Vault().Text(target.path)
	lines := strings.Split(text, "\n")
	first := max(0, min(target.pos.Line-3, len(lines)-1))
	return lines[first:min(len(lines), first+pickerPreviewLines)]
}

func (p *Plugin) openTarget(item plugin.PickItem) {
	target, ok := item.Data.(pickTarget)
	if !ok {
		return
	}
	if _, err := p.navigate(target.path, target.pos); err != nil {
		p.h.Toast(plugin.ToastError, "Could not open "+p.h.RelPath(target.path)+": "+plugin.ErrorReason(err))
	}
}

func (p *Plugin) showOrphans() {
	v := p.h.Vault()
	plugin.Async(p.h, func() ([]vault.NoteInfo, error) { return v.Orphans(), nil }, func(notes []vault.NoteInfo, _ error) {
		var items []plugin.PickItem
		for _, note := range notes {
			item := plugin.PickItem{
				Label: note.Title, Detail: p.relNoExt(note.Path), Icon: icons.Markdown, HasIcon: true,
				FilterText: note.Title + " " + p.relNoExt(note.Path), Data: pickTarget{path: note.Path},
			}
			if item.Detail == item.Label {
				item.Detail = ""
			}
			items = append(items, item)
		}
		p.h.Pick(plugin.PickOptions{
			Title: "Orphans — notes nothing links to", Placeholder: "Filter orphan notes",
			Items: items, EmptyText: "Every note is linked from somewhere",
			Preview: p.previewTarget, OnAccept: p.openTarget,
		})
	})
}

func referenceItem(p *Plugin, missing vault.Unresolved, ref vault.Backlink) plugin.PickItem {
	return plugin.PickItem{
		Label: strings.TrimSpace(ref.Context), Hint: ref.SourceTitle + ":" + itoa(ref.Line+1),
		Section: "“" + missing.Target + "” · " + plural(len(missing.Refs), "reference"),
		Icon:    icons.Link, HasIcon: true,
		FilterText: missing.Target + " " + ref.SourceTitle + " " + ref.Context,
		Data:       pickTarget{path: ref.Source, pos: buffer.Pos{Line: ref.Line, Col: ref.Start}},
	}
}

func (p *Plugin) showUnresolved() {
	v := p.h.Vault()
	plugin.Async(p.h, func() ([]vault.Unresolved, error) { return v.UnresolvedLinks(), nil }, func(all []vault.Unresolved, _ error) {
		var items []plugin.PickItem
		for _, missing := range all {
			for _, ref := range missing.Refs {
				items = append(items, referenceItem(p, missing, ref))
			}
		}
		p.h.Pick(plugin.PickOptions{
			Title: "Unresolved links", Placeholder: "Filter by missing note or source",
			Items: items, EmptyText: "No unresolved links",
			Preview: p.previewTarget, OnAccept: p.openTarget,
		})
	})
}
