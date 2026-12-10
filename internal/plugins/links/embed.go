package links

import (
	"slices"
	"strings"

	"mdoffice/internal/core/buffer"
	"mdoffice/internal/core/vault"
	"mdoffice/internal/plugin"
)

const embedCommand = ID + ".embed"

func (p *Plugin) registerEmbed() {
	p.h.AddCommand(plugin.Command{
		ID: embedCommand, Title: "Embed…", Category: "Insert", Scope: plugin.ScopeEditor,
		Keywords: []string{"embed", "transclude", "include note", "include section", "embed note", "embed section", "embed table"},
		Enabled: func() bool {
			d := p.h.ActiveDocument()
			return d != nil && d.Markdown().IsMarkdown() && p.h.Vault() != nil
		},
		Run: p.pickEmbed,
	})
	p.h.AddMenuItems(plugin.MenuInsert, 25, plugin.CommandItem(embedCommand))
}

func (p *Plugin) pickEmbed() {
	d := p.h.ActiveDocument()
	v := p.h.Vault()
	if d == nil || v == nil {
		return
	}
	notes := v.Notes()
	slices.SortStableFunc(notes, func(a, b vault.NoteInfo) int { return b.ModTime.Compare(a.ModTime) })
	var items []plugin.PickItem
	for _, n := range notes {
		if n.Path == d.Path() {
			continue
		}
		items = append(items, plugin.PickItem{Label: p.relNoExt(n.Path), Hint: n.Title, Data: n.Path})
	}
	p.h.Pick(plugin.PickOptions{
		Title: "Embed", Placeholder: "Pick a note to embed", Items: items, EmptyText: "No other notes",
		OnAccept: func(item plugin.PickItem) { p.pickEmbedSection(d, item.Data.(string)) },
	})
}

func (p *Plugin) pickEmbedSection(d plugin.Document, note string) {
	name := p.linkTextFor(note)
	headings := p.h.Vault().Headings(note)
	if len(headings) == 0 {
		p.insertEmbed(d, name)
		return
	}
	items := []plugin.PickItem{{Label: "Whole note", Hint: name, Data: ""}}
	for _, h := range headings {
		items = append(items, plugin.PickItem{Label: strings.Repeat("  ", max(0, h.Level-1)) + h.Text, FilterText: h.Text, Hint: strings.Repeat("#", h.Level), Data: h.Text})
	}
	p.h.Pick(plugin.PickOptions{
		Title: "Embed " + name, Placeholder: "The whole note or one section", Items: items,
		OnAccept: func(item plugin.PickItem) {
			target := name
			if heading := item.Data.(string); heading != "" {
				target += "#" + heading
			}
			p.insertEmbed(d, target)
		},
	})
}

func (p *Plugin) insertEmbed(d plugin.Document, target string) {
	b := d.Buffer()
	cur := b.Cursor()
	line := b.Line(cur.Line)
	embed := "![[" + target + "]]"
	edit := buffer.Edit{Range: buffer.Range{Start: buffer.Pos{Line: cur.Line}, End: buffer.Pos{Line: cur.Line, Col: len(line)}}, Text: embed}
	at := buffer.Pos{Line: cur.Line, Col: len(embed)}
	if strings.TrimSpace(line) != "" {
		edit = buffer.Edit{Range: buffer.Range{Start: buffer.Pos{Line: cur.Line, Col: len(line)}, End: buffer.Pos{Line: cur.Line, Col: len(line)}}, Text: "\n" + embed}
		at = buffer.Pos{Line: cur.Line + 1, Col: len(embed)}
	}
	if err := d.Apply([]buffer.Edit{edit}); err != nil {
		p.h.Toast(plugin.ToastError, "Embed: "+err.Error())
		return
	}
	b.SetSelection(buffer.Selection{Anchor: at, Head: at})
}
