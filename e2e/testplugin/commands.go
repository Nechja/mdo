package testplugin

import (
	"fmt"
	"strings"

	"mdoffice/internal/plugin"
)

const MenuTest = "Test"

func (p *Plugin) registerCommandRunner() {
	p.command("run", "Run Command by ID…", p.promptCommandID, "f9")
}

func (p *Plugin) promptCommandID() {
	p.h.Prompt(plugin.PromptOptions{
		Title:       "Run Command",
		Label:       "Command id",
		Placeholder: "testplugin.toasts",
		Validate:    p.validateCommandID,
		Complete:    p.completeCommandID,
		OnAccept: func(id string) {
			if !p.h.RunCommand(strings.TrimSpace(id)) {
				p.h.Toast(plugin.ToastWarn, "Command "+id+" did not run")
			}
		},
		OnCancel: func() { p.events.add("prompt cancelled") },
	})
}

func (p *Plugin) validateCommandID(value string) string {
	id := strings.TrimSpace(value)
	if id == "" {
		return "Enter a command id"
	}
	for _, c := range p.h.Commands() {
		if c.ID == id {
			return ""
		}
	}
	return "Unknown command " + id
}

func (p *Plugin) completeCommandID(value string) []string {
	var ids []string
	for _, c := range p.h.Commands() {
		if strings.HasPrefix(c.ID, value) {
			ids = append(ids, c.ID)
		}
	}
	return ids
}

func (p *Plugin) registerCommands() {
	p.command("global-count", "Count Globally", func() { p.counters.globalRuns++ }, "f5")
	p.h.AddCommand(plugin.Command{
		ID: ID + ".editor-count", Title: "Count in the Write Editor Only", Category: "Test",
		Keys: []string{"f6"}, Scope: plugin.ScopeEditor,
		Run: func() { p.counters.editorRuns++ },
	})
	p.h.AddCommand(plugin.Command{
		ID: ID + ".needs-selection", Title: "Upper-case Selection", Category: "Test", Keys: []string{"f3"},
		Enabled: p.hasSelection,
		Run:     p.upperCaseSelection,
	})
	p.h.AddCommand(plugin.Command{
		ID: ID + ".toggle-flag", Title: "Flag", Category: "Test",
		Checked: func() bool { return p.counters.checkedToggle },
		Run:     func() { p.counters.checkedToggle = !p.counters.checkedToggle },
	})
	p.h.AddCommand(plugin.Command{
		ID: ID + ".hidden", Title: "Hidden From the Palette", Category: "Test", Hidden: true,
		Run: func() { p.events.add("hidden command ran") },
	})
	p.command("chord", "Run by Chord", func() { p.events.add("chord command ran") }, "ctrl+t ctrl+g")
	p.command("describe-commands", "Describe Commands", p.describeCommands)
}

func (p *Plugin) hasSelection() bool {
	d := p.h.ActiveDocument()
	return d != nil && d.Buffer().HasSelection()
}

func (p *Plugin) upperCaseSelection() {
	b := p.h.ActiveDocument().Buffer()
	b.InsertText(strings.ToUpper(b.SelectedText()))
}

func (p *Plugin) describeCommands() {
	all := p.h.Commands()
	undo := "missing"
	for _, c := range all {
		if c.ID == "editor.undo" {
			undo = c.Title
		}
	}
	p.events.add("commands>100=%v undo=%q save=%s upper-enabled=%v",
		len(all) > 100, undo, p.h.CommandKeys("file.save"), p.h.CommandEnabled(ID+".needs-selection"))
}

func (p *Plugin) registerMenus() {
	h := p.h
	h.AddMenuItems(plugin.MenuTools, 60, plugin.CommandItem(ID+".global-count"), plugin.CommandItem(ID+".needs-selection"))
	h.AddMenuItems(plugin.MenuEdit, 25, plugin.CommandItem(ID+".needs-selection"))
	h.AddMenuItems(MenuTest, 10,
		plugin.CommandItem(ID+".toggle-flag"),
		plugin.MenuItem{Title: "Loud", Checked: func() bool { return p.counters.loud }, Run: func() { p.counters.loud = !p.counters.loud }},
	)
	h.AddMenuItems(MenuTest, 20, p.sizeItem("small"), p.sizeItem("medium"), p.sizeItem("large"))
	h.AddMenuItems(MenuTest, 30,
		plugin.Submenu("Dialogs",
			plugin.CommandItem(ID+".confirm"),
			plugin.Separator(),
			plugin.CommandItem(ID+".toasts"),
		),
		plugin.DynamicSubmenu("Open Documents", p.openDocumentItems),
	)
	h.AddMenuItems(MenuTest, 40,
		plugin.MenuItem{Title: "Never Enabled", Enabled: func() bool { return false }, Run: func() { p.events.add("disabled item ran") }},
		plugin.MenuItem{Title: "Custom Shortcut Label", Shortcut: "Shift+Click", Run: func() { p.events.add("custom shortcut item ran") }},
		plugin.ActionItem("Log Menu Action", func() { p.events.add("menu action ran") }),
	)
}

func (p *Plugin) sizeItem(size string) plugin.MenuItem {
	return plugin.MenuItem{
		Title: "Size: " + size, Radio: true,
		Checked: func() bool { return p.counters.radioChoice == size },
		Run:     func() { p.counters.radioChoice = size },
	}
}

func (p *Plugin) openDocumentItems() []plugin.MenuItem {
	var items []plugin.MenuItem
	for _, d := range p.h.Documents() {
		d := d
		items = append(items, plugin.MenuItem{
			Title: d.Name(), Radio: true,
			Checked: func() bool { a := p.h.ActiveDocument(); return a != nil && a.ID() == d.ID() },
			Run:     func() { p.h.ActivateDocument(d) },
		})
	}
	if len(items) == 0 {
		items = append(items, plugin.MenuItem{Title: "No documents", Enabled: func() bool { return false }})
	}
	return items
}

func (p *Plugin) registerContextMenus() {
	p.h.AddContextMenu(plugin.ContextEditor, p.editorContextItems)
	p.h.AddContextMenu(plugin.ContextTab, func(ctx plugin.ContextInfo) []plugin.MenuItem {
		if ctx.Doc == nil {
			return nil
		}
		return []plugin.MenuItem{plugin.ActionItem("Log Tab "+ctx.Doc.Name(), func() {
			p.events.add("tab menu %s", p.h.RelPath(ctx.Path))
		})}
	})
	p.h.AddContextMenu(plugin.ContextSidebar, func(ctx plugin.ContextInfo) []plugin.MenuItem {
		kind := "file"
		if ctx.IsDir {
			kind = "folder"
		}
		return []plugin.MenuItem{plugin.ActionItem("Log Sidebar Entry", func() {
			p.events.add("sidebar menu %s %s", kind, p.h.RelPath(ctx.Path))
		})}
	})
}

func (p *Plugin) editorContextItems(ctx plugin.ContextInfo) []plugin.MenuItem {
	position := fmt.Sprintf("Log Position %d:%d", ctx.Pos.Line+1, ctx.Pos.Col+1)
	items := []plugin.MenuItem{plugin.ActionItem(position, func() { p.events.add("context at %d:%d", ctx.Pos.Line+1, ctx.Pos.Col+1) })}
	for _, tag := range ctx.Tags {
		if m, ok := tag.(misspelling); ok {
			items = append(items, plugin.ActionItem("Replace with “"+m.suggestion+"”", func() { p.fixMisspelling(ctx.Doc, m) }))
		}
	}
	return items
}
