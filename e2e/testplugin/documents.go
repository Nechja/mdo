package testplugin

import (
	"path"
	"strings"

	"mdoffice/internal/core/buffer"
	"mdoffice/internal/core/vault"
	"mdoffice/internal/plugin"
)

type backlink = vault.Backlink

func (p *Plugin) registerDocumentServices() {
	p.command("open-roadmap", "Open Roadmap.md", func() {
		_, err := p.h.OpenDocument("Roadmap.md")
		p.report("Open", err)
	})
	p.command("open-missing", "Open a Missing File", func() {
		_, err := p.h.OpenDocument("missing/nowhere.md")
		p.report("Open", err)
	})
	p.command("open-long-at-200", "Open Long.md at Line 200", func() {
		_, err := p.h.OpenDocumentAt("Long.md", buffer.Pos{Line: 199, Col: 2})
		p.report("Open", err)
	})
	p.command("new-document", "New Document With Content", func() {
		p.h.NewDocument("# Scratch\n\nMade by the test plugin.\n")
	})
	p.command("activate-first", "Activate the First Document", func() {
		if docs := p.h.Documents(); len(docs) > 0 {
			p.h.ActivateDocument(docs[0])
		}
	})
	p.documentCommand("save-active", "Save Through the Host", func(d plugin.Document) {
		p.report("Save", p.h.SaveDocument(d))
	})
	p.documentCommand("save-copy", "Save a Copy as Copy.md", func(d plugin.Document) {
		p.report("Save", p.h.SaveDocumentAs(d, "Copy.md"))
	})
	p.documentCommand("close-active", "Close Through the Host", p.h.CloseDocument)
	p.documentCommand("reload-active", "Reload From Disk", func(d plugin.Document) {
		p.report("Reload", p.h.ReloadDocument(d))
	})
	p.documentCommand("rename-active", "Rename to Renamed.md", func(d plugin.Document) {
		updated, err := p.h.RenamePath(d.Path(), path.Join(path.Dir(d.Path()), "Renamed.md"))
		p.report("Rename", err)
		p.events.add("rename updated %d links", updated)
	})
	p.documentCommand("reveal-line-3", "Reveal Line 3", func(d plugin.Document) {
		p.h.RevealPosition(d, buffer.Pos{Line: 2, Col: 1})
	})
	p.documentCommand("reveal-first-misspelling", "Select the First Misspelling", p.selectFirstMisspelling)
	p.documentCommand("replace-first-line", "Replace the First Line", func(d plugin.Document) {
		p.report("Replace", d.ReplaceLines(0, 0, []string{"# Replaced by the test plugin", ""}))
	})
	p.documentCommand("backlinks", "Backlinks of This Note", p.pickBacklink)
	p.documentCommand("editor-action", "Duplicate the Line Through EditorAction", func(plugin.Document) {
		p.events.add("editor action ran=%v unknown=%v", p.h.EditorAction("duplicate-line"), p.h.EditorAction("no-such-action"))
	})
	p.command("workbench-state", "Log the Workbench State", func() {
		w, h := p.h.ScreenSize()
		p.events.add("tabs=%d active=%d screen=%dx%d zen=%v", p.h.TabCount(), p.h.ActiveTab(), w, h, p.h.ZenMode())
	})
}

func (p *Plugin) selectFirstMisspelling(d plugin.Document) {
	for line := 0; line < d.Buffer().LineCount(); line++ {
		if found := misspellingsOn(d, line); len(found) > 0 {
			p.h.RevealRange(d, found[0].textRange())
			return
		}
	}
	p.h.Toast(plugin.ToastInfo, "No misspellings")
}

func (p *Plugin) pickBacklink(d plugin.Document) {
	var items []plugin.PickItem
	for _, link := range p.h.Vault().Backlinks(d.Path()) {
		items = append(items, plugin.PickItem{
			Label: p.h.RelPath(link.Source), Detail: strings.TrimSpace(link.Context), Data: link,
		})
	}
	p.h.Pick(plugin.PickOptions{
		Title: "Backlinks of " + d.Name(), Items: items, EmptyText: "Nothing links here",
		OnAccept: p.openBacklink,
	})
}

func (p *Plugin) openBacklink(item plugin.PickItem) {
	link := item.Data.(backlink)
	_, err := p.h.OpenDocumentAt(link.Source, buffer.Pos{Line: link.Line, Col: link.Start})
	p.report("Open", err)
}
