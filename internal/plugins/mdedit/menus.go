package mdedit

import (
	"mdoffice/internal/plugin"
)

func commandItems(ids ...string) []plugin.MenuItem {
	out := make([]plugin.MenuItem, len(ids))
	for i, id := range ids {
		out[i] = plugin.CommandItem(id)
	}
	return out
}

var (
	inlineItems  = []string{"mdedit.bold", "mdedit.italic", "mdedit.strikethrough", "mdedit.code", "mdedit.highlight", "mdedit.link", "mdedit.wikilink"}
	headingItems = []string{"mdedit.heading-1", "mdedit.heading-2", "mdedit.heading-3", "mdedit.heading-4", "mdedit.heading-5", "mdedit.heading-6", "mdedit.paragraph"}
	blockItems   = []string{"mdedit.bullet-list", "mdedit.numbered-list", "mdedit.task-list", "mdedit.toggle-task", "mdedit.blockquote", "mdedit.code-block"}
)

func headingMenu() plugin.MenuItem {
	items := commandItems("mdedit.heading-increase", "mdedit.heading-decrease")
	items = append(items, plugin.Separator())
	return plugin.Submenu("Heading", append(items, commandItems(headingItems...)...)...)
}

func tableMenu() plugin.MenuItem {
	items := commandItems("mdedit.table-format")
	items = append(items, plugin.Separator())
	items = append(items, commandItems("mdedit.table-row-above", "mdedit.table-row-below", "mdedit.table-delete-row", "mdedit.table-move-row-up", "mdedit.table-move-row-down")...)
	items = append(items, plugin.Separator())
	items = append(items, commandItems("mdedit.table-column-left", "mdedit.table-column-right", "mdedit.table-delete-column", "mdedit.table-move-column-left", "mdedit.table-move-column-right")...)
	items = append(items, plugin.Separator())
	items = append(items, commandItems("mdedit.table-align-left", "mdedit.table-align-center", "mdedit.table-align-right")...)
	items = append(items, plugin.Separator())
	items = append(items, commandItems("mdedit.table-sort-ascending", "mdedit.table-sort-descending")...)
	return plugin.Submenu("Table", items...)
}

func (p *Plugin) registerMenus() {
	h := p.h
	h.AddMenuItems(plugin.MenuFormat, 10, commandItems(inlineItems...)...)
	h.AddMenuItems(plugin.MenuFormat, 20, headingMenu())
	h.AddMenuItems(plugin.MenuFormat, 20, commandItems(blockItems...)...)
	h.AddMenuItems(plugin.MenuFormat, 30, tableMenu())
	h.AddMenuItems(plugin.MenuFormat, 40, plugin.CommandItem("mdedit.toggle-auto-pair"))

	h.AddMenuItems(plugin.MenuInsert, 20,
		plugin.MenuItem{Command: "mdedit.insert-link", Title: "Link…"},
		plugin.MenuItem{Command: "mdedit.insert-image", Title: "Image Link…"},
		plugin.MenuItem{Command: "mdedit.insert-table", Title: "Table…"},
		plugin.MenuItem{Command: "mdedit.insert-callout", Title: "Callout…"},
		plugin.MenuItem{Command: "mdedit.insert-footnote", Title: "Footnote"},
		plugin.MenuItem{Command: insertCitationCommand, Title: "Citation…"},
		plugin.MenuItem{Command: "mdedit.insert-equation", Title: "Equation"},
	)
	h.AddMenuItems(plugin.MenuInsert, 30,
		plugin.MenuItem{Command: "mdedit.insert-toc", Title: "Table of Contents"},
		plugin.MenuItem{Command: "mdedit.update-toc", Title: "Update Table of Contents"},
		plugin.MenuItem{Command: "mdedit.insert-front-matter", Title: "Front Matter"},
	)

	h.AddContextMenu(plugin.ContextEditor, p.contextMenu)
}

func (p *Plugin) contextMenu(ctx plugin.ContextInfo) []plugin.MenuItem {
	if ctx.Doc == nil {
		return nil
	}
	format := commandItems(inlineItems...)
	format = append(format, plugin.Separator(), headingMenu())
	format = append(format, commandItems(blockItems...)...)
	out := []plugin.MenuItem{plugin.Submenu("Format", format...)}
	if inTable(ctx.Doc) {
		out = append(out, tableMenu())
	}
	return out
}
