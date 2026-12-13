package mathlines

import (
	"mdoffice/internal/core/sheet"
	"mdoffice/internal/plugin"
)

const (
	category           = "Mathlines"
	commandOpen        = ID + ".open"
	commandNewSheet    = ID + ".new-sheet"
	commandNewDocument = ID + ".new-document"
	commandNewBlank    = ID + ".new-blank"
	commandImportHere  = ID + ".import-table"
	commandImportNew   = ID + ".import-document"
	commandExportValue = ID + ".export-values"
	commandExportRaw   = ID + ".export-formulas"
)

type gridCommand struct {
	id           string
	title        string
	keys         []string
	keywords     []string
	run          func(g *gridView)
	enabled      func(g *gridView) bool
	checked      func(g *gridView) bool
	whileEditing bool
	refusal      string
}

func gridID(name string) string { return ID + "." + name }

func hasDataRow(g *gridView) bool { return g.cur.Row >= 1 }

func (p *Plugin) gridCommands() []gridCommand {
	align := func(a sheet.Alignment) func(g *gridView) { return func(g *gridView) { g.setAlignment(a) } }
	aligned := func(a sheet.Alignment) func(g *gridView) bool {
		return func(g *gridView) bool { return g.sh.Alignment(g.cur.Col) == a }
	}
	return []gridCommand{
		{id: gridID("edit"), title: "Edit Cell", keys: []string{"f2"}, run: (*gridView).editCurrent},
		{id: gridID("go-to-cell"), title: "Go to Cell…", keys: []string{"ctrl+g"}, run: (*gridView).focusNameBox},
		{id: gridID("find"), title: "Find in Sheet…", keys: []string{"ctrl+f"}, run: (*gridView).openFind},
		{id: gridID("undo"), title: "Undo", keys: []string{"ctrl+z"}, run: (*gridView).undo},
		{id: gridID("redo"), title: "Redo", keys: []string{"ctrl+y", "ctrl+shift+z"}, run: (*gridView).redo},
		{id: gridID("cut"), title: "Cut Cells", keys: []string{"ctrl+x"}, run: func(g *gridView) { g.copySelection(true) }},
		{id: gridID("copy"), title: "Copy Cells", keys: []string{"ctrl+c"}, run: func(g *gridView) { g.copySelection(false) }},
		{id: gridID("copy-values"), title: "Copy Values Only", run: (*gridView).copyValues},
		{id: gridID("paste"), title: "Paste Cells", keys: []string{"ctrl+v"}, run: (*gridView).paste},
		{id: gridID("clear"), title: "Clear Cells", keys: []string{"delete"}, run: (*gridView).clearSelection},
		{id: gridID("select-all"), title: "Select All Cells", keys: []string{"ctrl+a"}, run: (*gridView).selectAll},
		{id: gridID("select-row"), title: "Select Row", keys: []string{"shift+space", "alt+space"}, run: func(g *gridView) {
			g.selectRows(g.anchor.Row, g.cur.Row)
			if key := g.p.h.CommandKeys(gridID("select-column")); key != "" {
				g.p.h.SetStatusMessage("Row selected. " + key + " selects a column")
				return
			}
			g.p.h.SetStatusMessage("Row selected")
		}},
		{id: gridID("select-column"), title: "Select Column", keys: []string{"ctrl+space"}, run: func(g *gridView) {
			g.selectColumns(g.anchor.Col, g.cur.Col)
			if key := g.p.h.CommandKeys(gridID("select-row")); key != "" {
				g.p.h.SetStatusMessage("Column selected. " + key + " selects a row")
				return
			}
			g.p.h.SetStatusMessage("Column selected")
		}},
		{id: gridID("insert-date"), title: "Insert Today's Date", keys: []string{"ctrl+;", "alt+;"}, run: (*gridView).insertToday, whileEditing: true},
		{id: gridID("fill-down"), title: "Fill Down", keys: []string{"ctrl+d"}, run: (*gridView).fillDown},
		{id: gridID("fill-right"), title: "Fill Right", keys: []string{"ctrl+r"}, run: (*gridView).fillRight},
		{id: gridID("insert-row-above"), title: "Insert Row Above", keys: []string{"insert"}, keywords: []string{"add row", "new row"}, run: func(g *gridView) { g.insertRow(false) }},
		{id: gridID("insert-row-below"), title: "Insert Row Below", keys: []string{"alt+r"}, keywords: []string{"add row", "new row", "append row"}, run: func(g *gridView) { g.insertRow(true) }},
		{id: gridID("insert-total-row"), title: "Insert Total Row", keywords: []string{"sum", "total", "autosum", "add up", "subtotal", "sum column", "column total"}, run: (*gridView).insertTotalRow},
		{id: gridID("extend-total"), title: "Extend Total to Include Missing Rows", keywords: []string{"sum", "total", "range", "missing row"}, run: (*gridView).extendTotal,
			enabled: func(g *gridView) bool { _, ok := g.shortTotalHere(); return ok }, refusal: "This cell's total already covers the rows above"},
		{id: gridID("insert-column-left"), title: "Insert Column Left", keys: []string{"alt+insert"}, keywords: []string{"add column"}, run: func(g *gridView) { g.insertColumn(false) }},
		{id: gridID("insert-column-right"), title: "Insert Column Right", keys: []string{"alt+c"}, keywords: []string{"add column", "new column"}, run: func(g *gridView) { g.insertColumn(true) }},
		{id: gridID("delete-row"), title: "Delete Row", keys: []string{"alt+delete"}, run: (*gridView).deleteRows},
		{id: gridID("delete-column"), title: "Delete Column", keys: []string{"alt+backspace"}, run: (*gridView).deleteColumns},
		{id: gridID("move-row-up"), title: "Move Row Up", keys: []string{"alt+up"}, run: func(g *gridView) { g.moveRow(-1) },
			enabled: func(g *gridView) bool { return g.cur.Row >= 2 }, refusal: "The header row stays on top"},
		{id: gridID("move-row-down"), title: "Move Row Down", keys: []string{"alt+down"}, run: func(g *gridView) { g.moveRow(1) },
			enabled: func(g *gridView) bool { return hasDataRow(g) && g.cur.Row < g.sh.Rows()-1 }, refusal: "This row cannot move further down"},
		{id: gridID("move-column-left"), title: "Move Column Left", keys: []string{"alt+left"}, run: func(g *gridView) { g.moveColumn(-1) },
			enabled: func(g *gridView) bool { return g.cur.Col > 0 }, refusal: "This is already the first column"},
		{id: gridID("move-column-right"), title: "Move Column Right", keys: []string{"alt+right"}, run: func(g *gridView) { g.moveColumn(1) },
			enabled: func(g *gridView) bool { return g.cur.Col < g.sh.Columns()-1 }, refusal: "This is already the last column"},
		{id: gridID("sort-ascending"), title: "Sort Rows by Column, Ascending", keys: []string{"alt+shift+up"}, keywords: []string{"prioritise", "prioritize", "rank", "order"}, run: func(g *gridView) { g.sortBy(false) }},
		{id: gridID("sort-descending"), title: "Sort Rows by Column, Descending", keys: []string{"alt+shift+down"}, keywords: []string{"prioritise", "prioritize", "rank", "order"}, run: func(g *gridView) { g.sortBy(true) }},
		{id: gridID("align-cycle"), title: "Cycle Column Alignment", keys: []string{"alt+l"}, run: (*gridView).cycleAlignment},
		{id: gridID("align-default"), title: "Align Column: Automatic", run: align(sheet.AlignNone), checked: aligned(sheet.AlignNone)},
		{id: gridID("align-left"), title: "Align Column: Left", run: align(sheet.AlignLeft), checked: aligned(sheet.AlignLeft)},
		{id: gridID("align-center"), title: "Align Column: Center", run: align(sheet.AlignCenter), checked: aligned(sheet.AlignCenter)},
		{id: gridID("align-right"), title: "Align Column: Right", run: align(sheet.AlignRight), checked: aligned(sheet.AlignRight)},
		{id: gridID("widen-column"), title: "Widen Column", keys: []string{"alt+."}, run: func(g *gridView) { g.resizeColumns(2) }},
		{id: gridID("narrow-column"), title: "Narrow Column", keys: []string{"alt+,"}, run: func(g *gridView) { g.resizeColumns(-2) }},
		{id: gridID("auto-fit-column"), title: "Auto-fit Column Width", keys: []string{"alt+w"}, run: (*gridView).autoFitColumns},
		{id: gridID("trace"), title: "Trace Formula References", keys: []string{"alt+p"}, keywords: []string{"precedents", "dependents", "highlight", "formula"}, run: (*gridView).toggleTrace,
			checked: func(g *gridView) bool { return g.trace }},
		{id: gridID("functions"), title: "Function Reference…", keys: []string{"f3"}, run: (*gridView).pickFunction, whileEditing: true},
		{id: gridID("duplicate-sheet"), title: "Duplicate Sheet", run: (*gridView).duplicateSheet},
		{id: gridID("name-sheet"), title: "Name This Sheet…", keys: []string{"alt+n"}, run: (*gridView).promptName},
		{id: gridID("next-sheet"), title: "Next Sheet", keys: []string{"alt+pgdown"}, run: func(g *gridView) { g.stepSheet(1) },
			enabled: func(g *gridView) bool { return g.set.count() > 1 }, whileEditing: true},
		{id: gridID("previous-sheet"), title: "Previous Sheet", keys: []string{"alt+pgup"}, run: func(g *gridView) { g.stepSheet(-1) },
			enabled: func(g *gridView) bool { return g.set.count() > 1 }, whileEditing: true},
	}
}

func (g *gridView) toggleTrace() {
	g.trace = !g.trace
	g.p.traceByDefault = g.trace
	g.p.fail("Save option", g.p.h.SetOption(optionTrace, g.trace))
}

func (p *Plugin) registerGridCommand(command gridCommand) {
	active := func() (*gridView, bool) {
		g := p.activeGrid()
		if g == nil || g.edit != nil && !command.whileEditing {
			return nil, false
		}
		return g, command.enabled == nil || command.enabled(g)
	}
	registered := plugin.Command{
		ID: command.id, Title: command.title, Category: category, Keys: command.keys, Keywords: command.keywords,
		Scope: plugin.ScopeView, View: viewID,
		Enabled: func() bool { _, ok := active(); return ok },
		Run: func() {
			if g, ok := active(); ok {
				g.nameBox, g.finder = nil, nil
				command.run(g)
			}
		},
	}
	if command.checked != nil {
		registered.Checked = func() bool {
			g := p.activeGrid()
			return g != nil && command.checked(g)
		}
	}
	p.h.AddCommand(registered)
}

func (p *Plugin) registerCommands() {
	h := p.h
	withDocument := func() bool { return h.ActiveDocument() != nil }
	h.AddCommand(plugin.Command{ID: commandOpen, Title: "Open Sheet", Category: category, Keys: []string{"alt+a"}, Run: p.openSheet})
	h.AddCommand(plugin.Command{ID: commandNewSheet, Title: "Insert Sheet…", Category: category, Run: p.newSheet})
	h.AddCommand(plugin.Command{ID: commandNewDocument, Title: "New Spreadsheet…", Category: category, Keywords: []string{"spreadsheet", "sheet", "budget", "table", "timesheet", "log hours", "hours", "expenses"}, Run: p.pickNewDocument})
	h.AddCommand(plugin.Command{ID: commandNewBlank, Title: "New Blank Spreadsheet…", Category: category, Keywords: []string{"empty sheet", "blank sheet", "grid"}, Run: p.promptNewBlank})
	h.AddCommand(plugin.Command{ID: commandImportHere, Title: "Import CSV/TSV Here…", Category: category, Keywords: []string{"import data", "csv", "tsv", "excel", "data file"}, Enabled: withDocument, Run: func() { p.promptImport(false) }})
	h.AddCommand(plugin.Command{ID: commandImportNew, Title: "Import CSV/TSV as New Sheet…", Category: category, Keywords: []string{"import data", "csv", "tsv", "excel", "data file"}, Run: func() { p.promptImport(true) }})
	h.AddCommand(plugin.Command{ID: commandExportValue, Title: "Export CSV (Values)…", Category: category, Enabled: p.hasCurrentSheet, Run: func() { p.promptExport(sheet.ExportValues) }})
	h.AddCommand(plugin.Command{ID: commandExportRaw, Title: "Export CSV (Formulas)…", Category: category, Enabled: p.hasCurrentSheet, Run: func() { p.promptExport(sheet.ExportFormulas) }})
	p.registerScale()
	p.registerFollow()
	p.commands = p.gridCommands()
	for _, command := range p.commands {
		p.registerGridCommand(command)
	}
}

func items(ids ...string) []plugin.MenuItem {
	out := make([]plugin.MenuItem, len(ids))
	for i, id := range ids {
		if id == "" {
			out[i] = plugin.Separator()
			continue
		}
		out[i] = plugin.CommandItem(id)
	}
	return out
}

func gridItems(names ...string) []plugin.MenuItem {
	ids := make([]string, len(names))
	for i, name := range names {
		if name != "" {
			ids[i] = gridID(name)
		}
	}
	return items(ids...)
}

func (p *Plugin) registerMenus() {
	h := p.h
	h.AddMenuItems(plugin.MenuFile, 45, plugin.Submenu("Import and Export Sheets", items(commandImportHere, commandImportNew, "", commandExportValue, commandExportRaw)...))
	h.AddMenuItems(plugin.MenuInsert, 60, plugin.MenuItem{Command: commandNewSheet, Title: "Sheet…"})
	h.AddContextMenu(plugin.ContextEditor, func(ctx plugin.ContextInfo) []plugin.MenuItem {
		if ctx.Doc == nil || p.tables(ctx.Doc).addressableAt(ctx.Pos.Line) < 0 {
			return nil
		}
		return []plugin.MenuItem{plugin.CommandItem(commandOpen)}
	})
}

func alignmentItems() []plugin.MenuItem {
	return []plugin.MenuItem{
		{Command: gridID("align-default"), Title: "Automatic", Radio: true},
		{Command: gridID("align-left"), Title: "Left", Radio: true},
		{Command: gridID("align-center"), Title: "Center", Radio: true},
		{Command: gridID("align-right"), Title: "Right", Radio: true},
		plugin.Separator(),
		{Command: gridID("align-cycle"), Title: "Cycle Alignment"},
	}
}

func sortItems() []plugin.MenuItem {
	return []plugin.MenuItem{
		{Command: gridID("sort-ascending"), Title: "Ascending (A → Z)"},
		{Command: gridID("sort-descending"), Title: "Descending (Z → A)"},
	}
}

func (g *gridView) sheetItems() []plugin.MenuItem {
	var out []plugin.MenuItem
	for _, table := range g.set.indexes() {
		out = append(out, plugin.MenuItem{
			Title: g.set.label(table), Radio: true,
			Checked: func() bool { return g.table == table },
			Run:     func() { g.switchTo(table) },
		})
	}
	out = append(out, plugin.Separator())
	out = append(out, gridItems("next-sheet", "previous-sheet", "", "name-sheet", "duplicate-sheet")...)
	return append(out, plugin.MenuItem{Command: commandNewSheet, Title: "New Sheet…"})
}

func (g *gridView) Menu() (string, []plugin.MenuItem) {
	menu := gridItems("edit", "go-to-cell", "find", "")
	menu = append(menu,
		plugin.Submenu("Cells", gridItems("undo", "redo", "", "cut", "copy", "copy-values", "paste", "clear", "", "fill-down", "fill-right", "", "select-row", "select-column", "select-all")...),
		plugin.Submenu("Insert", gridItems("insert-row-above", "insert-row-below", "insert-column-left", "insert-column-right", "", "insert-total-row")...),
		plugin.Submenu("Delete", gridItems("delete-row", "delete-column")...),
		plugin.Submenu("Move", gridItems("move-row-up", "move-row-down", "move-column-left", "move-column-right")...),
		plugin.Submenu("Sort", sortItems()...),
		plugin.Submenu("Column", append(alignmentItems(), append([]plugin.MenuItem{plugin.Separator()}, append(gridItems("widen-column", "narrow-column", "auto-fit-column", ""), plugin.CommandItem(commandScale))...)...)...),
		plugin.Separator(),
		plugin.DynamicSubmenu("Sheets", g.sheetItems),
		plugin.Separator(),
	)
	menu = append(menu, gridItems("functions", "insert-date", "trace", "")...)
	return category, append(menu, plugin.CommandItem("view.write"))
}

func (g *gridView) cellMenu() []plugin.MenuItem {
	menu := append(g.extendTotalItems(), gridItems("edit", "", "cut", "copy", "paste", "clear", "", "fill-down", "fill-right", "")...)
	return append(menu,
		plugin.Submenu("Insert", gridItems("insert-row-above", "insert-row-below", "insert-column-left", "insert-column-right", "", "insert-total-row")...),
		plugin.Submenu("Delete", gridItems("delete-row", "delete-column")...),
		plugin.Submenu("Sort", sortItems()...),
	)
}

func (g *gridView) columnMenu() []plugin.MenuItem {
	menu := append(sortItems(), append([]plugin.MenuItem{plugin.Separator()}, gridItems("insert-column-left", "insert-column-right", "delete-column", "", "move-column-left", "move-column-right", "")...)...)
	menu = append(menu, plugin.Submenu("Align", alignmentItems()...), plugin.CommandItem(commandScale))
	return append(menu, gridItems("auto-fit-column", "widen-column", "narrow-column", "", "copy", "clear")...)
}

func (g *gridView) rowMenu() []plugin.MenuItem {
	return gridItems("insert-row-above", "insert-row-below", "insert-total-row", "delete-row", "", "move-row-up", "move-row-down", "", "copy", "clear")
}
