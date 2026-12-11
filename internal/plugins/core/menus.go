package core

import (
	"time"

	"mdoffice/internal/core/buffer"
	"mdoffice/internal/plugin"
)

func items(ids ...string) []plugin.MenuItem {
	out := make([]plugin.MenuItem, len(ids))
	for i, id := range ids {
		out[i] = plugin.CommandItem(id)
	}
	return out
}

func (p *Plugin) registerMenus() {
	h := p.h
	h.AddMenuItems(plugin.MenuFile, 10, append([]plugin.MenuItem{plugin.Submenu("New", p.newMenu()...)}, items("file.open", openFolderCommand, "file.quick-open")...)...)
	h.AddMenuItems(plugin.MenuFile, 10, plugin.DynamicSubmenu("Open Recent", p.recentMenu))
	h.AddMenuItems(plugin.MenuFile, 12, items("file.save-as-template")...)
	h.AddMenuItems(plugin.MenuFile, 20, items("file.save", "file.save-as", "file.save-all", "file.duplicate", "file.rename", "file.move", "file.reload")...)
	h.AddMenuItems(plugin.MenuFile, 90, items("file.close", "file.reopen-closed-tab", "file.quit")...)

	h.AddMenuItems(plugin.MenuEdit, 10, items("editor.undo", "editor.redo")...)
	h.AddMenuItems(plugin.MenuEdit, 20, items("editor.cut", "editor.copy", "editor.paste")...)
	h.AddMenuItems(plugin.MenuEdit, 30, items("editor.duplicate-line", "editor.move-line-up", "editor.move-line-down", "editor.delete-line")...)
	h.AddMenuItems(plugin.MenuEdit, 40, items("editor.indent", "editor.outdent")...)
	h.AddMenuItems(plugin.MenuEdit, 80, plugin.CommandItem("edit.indentation"), plugin.MenuItem{Command: "edit.toggle-line-ending", Visible: p.lineEndingsShown})

	h.AddMenuItems(plugin.MenuSelection, 10, items("editor.select-all", "editor.select-line", "editor.select-word")...)
	h.AddMenuItems(plugin.MenuSelection, 20, items("editor.select-word-left", "editor.select-word-right", "editor.select-line-start", "editor.select-line-end")...)
	h.AddMenuItems(plugin.MenuSelection, 30, items("editor.select-doc-start", "editor.select-doc-end")...)

	h.AddMenuItems(plugin.MenuView, 10, items("view.command-palette", "file.quick-open")...)
	h.AddMenuItems(plugin.MenuView, 20, items("view.toggle-sidebar", "view.zen")...)
	h.AddMenuItems(plugin.MenuView, 30, plugin.DynamicSubmenu("Open As", p.viewsMenu),
		plugin.MenuItem{Command: openAsCodeCommand, Visible: func() bool { return p.h.CommandEnabled(openAsCodeCommand) }},
		plugin.MenuItem{Command: openAsDocumentCommand, Visible: func() bool { return p.h.CommandEnabled(openAsDocumentCommand) }})
	h.AddMenuItems(plugin.MenuView, 40, items("view.toggle-wrap", "view.toggle-line-numbers", "view.toggle-whitespace", "view.toggle-current-line")...)
	h.AddMenuItems(plugin.MenuView, 45, plugin.Submenu("Folding", items("editor.fold", "editor.unfold", "editor.fold-all", "editor.unfold-all")...))
	h.AddMenuItems(plugin.MenuView, 50, plugin.Submenu("Appearance", items("view.theme-picker", "view.next-theme", "view.previous-theme", "view.icons", "view.toggle-reduced-motion")...))

	h.AddMenuItems(plugin.MenuInsert, 10, items("edit.insert-date", "edit.insert-rule", "edit.insert-code-block")...)

	h.AddMenuItems(plugin.MenuTools, 90, items("tools.open-settings")...)

	h.AddMenuItems(plugin.MenuGo, 10, items("go.line", "editor.cursor-doc-start", "editor.cursor-doc-end")...)
	h.AddMenuItems(plugin.MenuGo, 20, items("go.next-tab", "go.previous-tab", "view.focus-sidebar", "view.focus-editor")...)

	h.AddMenuItems(plugin.MenuHelp, 10, items("help.welcome", toursCommand, "help.keyboard-shortcuts", "view.command-palette")...)
	h.AddMenuItems(plugin.MenuHelp, 90, items("help.about")...)

	h.AddContextMenu(plugin.ContextEditor, func(plugin.ContextInfo) []plugin.MenuItem {
		return append(items("editor.cut", "editor.copy", "editor.paste"), plugin.Separator(), plugin.CommandItem("editor.select-all"), plugin.CommandItem("view.command-palette"))
	})
	h.AddContextMenu(plugin.ContextTab, p.tabContextMenu)
}

func (p *Plugin) viewsMenu() []plugin.MenuItem {
	d := p.h.ActiveDocument()
	out := []plugin.MenuItem{{
		Title: "Write", Radio: true,
		Checked: func() bool { return d != nil && p.h.ActiveViewID(d) == "" },
		Enabled: func() bool { return d != nil },
		Run: func() {
			if d != nil {
				p.h.CloseView(d)
			}
		},
	}}
	for _, spec := range p.h.Views() {
		if spec.Hidden {
			continue
		}
		out = append(out, plugin.MenuItem{
			Title: spec.Name, Radio: true,
			Checked: func() bool { return d != nil && p.h.ActiveViewID(d) == spec.ID },
			Enabled: func() bool {
				return d != nil && (spec.Available == nil || spec.Available(d, d.Buffer().Cursor().Line))
			},
			Run: func() { p.fail(spec.Name, p.h.OpenView(d, spec.ID, d.Buffer().Cursor().Line)) },
		})
	}
	return out
}

func (p *Plugin) tabContextMenu(ctx plugin.ContextInfo) []plugin.MenuItem {
	out := items("file.close", "file.close-others", "file.close-right", "file.close-all")
	out = append(out, plugin.Separator(), plugin.CommandItem("file.reopen-closed-tab"))
	if ctx.Doc != nil {
		out = append(out, plugin.Separator(), plugin.CommandItem("file.save"), plugin.CommandItem("file.save-as"))
		if ctx.Path != "" {
			path := ctx.Path
			out = append(out, plugin.ActionItem("Copy Path", func() { p.h.CopyText(path) }))
		}
		if views := p.codeViewItems(ctx.Doc); len(views) > 0 {
			out = append(append(out, plugin.Separator()), views...)
		}
	}
	return out
}

func (p *Plugin) closeTabs(doomed func(index, active int) bool) {
	active := p.h.ActiveTab()
	var indices []int
	for i := range p.h.TabCount() {
		if doomed(i, active) {
			indices = append(indices, i)
		}
	}
	p.h.CloseTabs(indices)
}

func (p *Plugin) lineEndingsShown() bool {
	if d := p.h.ActiveDocument(); d != nil && (d.Buffer().LineEnding() == buffer.CRLF || d.Buffer().MixedLineEndings()) {
		return true
	}
	return plugin.DeveloperItems(p.h)
}

const plainFolderRecheck = 5 * time.Second

type plainFolder struct {
	root  string
	at    time.Time
	plain bool
}

func (p *Plugin) plainNotesFolder() bool {
	root, now := p.h.VaultRoot(), time.Now()
	if p.plain.root != root || now.Sub(p.plain.at) > plainFolderRecheck {
		p.plain = plainFolder{root: root, at: now, plain: plugin.PlainNotesFolder(p.h)}
	}
	return p.plain.plain
}
