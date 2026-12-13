package core

import (
	"time"

	"mdoffice/internal/core/buffer"
	"mdoffice/internal/core/settings"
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
	h.AddMenuItems(plugin.MenuFile, 20, items("file.save", "file.save-as", "file.save-all", "file.duplicate", "file.rename", "file.move", "file.reload")...)
	h.AddMenuItems(plugin.MenuFile, 25, items("file.save-as-template")...)
	h.AddMenuItems(plugin.MenuFile, 90, items("file.close", "file.reopen-closed-tab", "file.quit")...)

	h.AddMenuItems(plugin.MenuEdit, 10, items("editor.undo", "editor.redo")...)
	h.AddMenuItems(plugin.MenuEdit, 20, items("editor.cut", "editor.copy", "editor.paste")...)
	h.AddMenuItems(plugin.MenuEdit, 25, plugin.CommandItem("editor.select-all"), plugin.Submenu("Select",
		plugin.CommandItem("editor.select-line"), plugin.CommandItem("editor.select-word"),
		plugin.Separator(),
		plugin.CommandItem("editor.select-word-left"), plugin.CommandItem("editor.select-word-right"),
		plugin.CommandItem("editor.select-line-start"), plugin.CommandItem("editor.select-line-end"),
		plugin.Separator(),
		plugin.CommandItem("editor.select-doc-start"), plugin.CommandItem("editor.select-doc-end"),
	))
	h.AddMenuItems(plugin.MenuEdit, 30, items("editor.duplicate-line", "editor.move-line-up", "editor.move-line-down", "editor.delete-line")...)
	h.AddMenuItems(plugin.MenuEdit, 40, items("editor.indent", "editor.outdent")...)
	h.AddMenuItems(plugin.MenuEdit, 80, plugin.CommandItem("edit.indentation"), plugin.MenuItem{Command: "edit.toggle-line-ending", Visible: p.lineEndingsShown})

	h.AddMenuItems(plugin.MenuView, 10, items("view.command-palette")...)
	h.AddMenuItems(plugin.MenuView, 20, items("view.toggle-sidebar", "view.zen")...)
	h.AddMenuItems(plugin.MenuView, 30, plugin.DynamicSubmenu("Open As", p.viewsMenu),
		plugin.MenuItem{Command: openAsCodeCommand, Visible: func() bool { return p.h.CommandEnabled(openAsCodeCommand) }},
		plugin.MenuItem{Command: openAsDocumentCommand, Visible: func() bool { return p.h.CommandEnabled(openAsDocumentCommand) }})
	h.AddMenuItems(plugin.MenuView, 40, items("view.toggle-wrap", "view.toggle-line-numbers", "view.toggle-whitespace", "view.toggle-current-line", "view.toggle-stats")...)
	h.AddMenuItems(plugin.MenuView, 45, plugin.Submenu("Folding", items("editor.fold", "editor.unfold", "editor.fold-all", "editor.unfold-all")...))

	h.AddMenuItems(plugin.MenuInsert, 10,
		plugin.MenuItem{Command: "edit.insert-date", Title: "Date"},
		plugin.MenuItem{Command: "edit.insert-rule", Title: "Horizontal Rule"},
		plugin.MenuItem{Command: "edit.insert-code-block", Title: "Code Block…"},
	)

	h.AddMenuItems(plugin.MenuGo, 10, items("go.line", "editor.cursor-doc-start", "editor.cursor-doc-end")...)
	h.AddMenuItems(plugin.MenuGo, 20, items("go.next-tab", "go.previous-tab", "view.focus-sidebar", "view.focus-editor")...)

	h.AddMenuItems(plugin.MenuPreferences, 15, items("tools.open-settings", "help.keyboard-shortcuts")...)
	h.AddMenuItems(plugin.MenuPreferences, 20,
		plugin.DynamicSubmenu("Theme", p.themeMenu),
		plugin.DynamicSubmenu("Density", p.densityMenu),
		plugin.DynamicSubmenu("Icons", p.iconsMenu),
		plugin.DynamicSubmenu("Keymap", p.keymapMenu),
		plugin.CommandItem("view.toggle-reduced-motion"),
	)

	h.AddMenuItems(plugin.MenuHelp, 10, items("help.welcome", toursCommand)...)
	h.AddMenuItems(plugin.MenuHelp, 90, items("help.about")...)

	h.AddContextMenu(plugin.ContextEditor, func(plugin.ContextInfo) []plugin.MenuItem {
		return append(items("editor.cut", "editor.copy", "editor.paste"), plugin.Separator(), plugin.CommandItem("editor.select-all"), plugin.CommandItem("view.command-palette"))
	})
	h.AddContextMenu(plugin.ContextTab, p.tabContextMenu)
}

func (p *Plugin) themeMenu() []plugin.MenuItem {
	out := items("view.theme-picker", "view.next-theme", "view.previous-theme")
	if extra := plugin.AppearanceItems(p.h); len(extra) > 0 {
		out = append(out, plugin.Separator())
		out = append(out, extra...)
	}
	return out
}

func (p *Plugin) iconsMenu() []plugin.MenuItem {
	current := p.h.Icons().Kind()
	choices := []struct {
		label string
		kind  string
	}{
		{"Unicode", settings.IconsUnicode},
		{"Nerd Font", settings.IconsNerd},
		{"ASCII", settings.IconsASCII},
	}
	out := make([]plugin.MenuItem, 0, len(choices))
	for _, ch := range choices {
		k := ch.kind
		out = append(out, plugin.MenuItem{
			Title:   ch.label,
			Radio:   true,
			Checked: func() bool { return current == k },
			Run:     func() { p.setIcons(k) },
		})
	}
	return out
}

func (p *Plugin) densityMenu() []plugin.MenuItem {
	current := settings.NormalizeDensity(p.h.Settings().UI.Density)
	out := make([]plugin.MenuItem, 0, len(settings.Densities))
	for _, mode := range settings.Densities {
		m := mode
		out = append(out, plugin.MenuItem{
			Title:   settings.DensityLabel(m),
			Radio:   true,
			Checked: func() bool { return current == m },
			Run:     func() { p.setDensity(m) },
		})
	}
	return out
}

func (p *Plugin) keymapMenu() []plugin.MenuItem {
	current := settings.NormalizeKeymap(p.h.Settings().Keymap)
	out := make([]plugin.MenuItem, 0, len(settings.Keymaps))
	for _, name := range settings.Keymaps {
		n := name
		out = append(out, plugin.MenuItem{
			Title:   settings.KeymapLabel(n),
			Radio:   true,
			Checked: func() bool { return current == n },
			Run:     func() { p.setKeymap(n) },
		})
	}
	out = append(out, plugin.Separator(), plugin.MenuItem{Command: "view.keymap", Title: "Inspect Presets…"})
	return out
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
			Run: func() {
				if spec.OpenCommand != "" {
					p.h.RunCommand(spec.OpenCommand)
					return
				}
				p.fail(spec.Name, p.h.OpenView(d, spec.ID, d.Buffer().Cursor().Line))
			},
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
