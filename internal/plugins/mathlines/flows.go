package mathlines

import (
	"cmp"
	"fmt"
	"path/filepath"
	"slices"
	"strings"

	"mdoffice/internal/core/buffer"
	"mdoffice/internal/core/sheet"
	"mdoffice/internal/icons"
	"mdoffice/internal/plugin"
)

const defaultSheetSize = "4x5"

func (p *Plugin) openAt(d plugin.Document, line int) {
	if p.hinted.set && p.hinted.doc == d.ID() {
		p.h.SetStatusMessage("")
	}
	p.fail("Mathlines", p.h.OpenView(d, viewID, line))
}

func (p *Plugin) openFresh(d plugin.Document, line int) {
	p.startAtData = true
	p.openAt(d, line)
	p.startAtData = false
}

func (p *Plugin) openSheet() {
	d := p.h.ActiveDocument()
	if d == nil {
		p.newDocument(starters[0])
		return
	}
	if g := p.activeGrid(); g != nil {
		g.commitEdit()
		p.pickSheet(d, g.set, g.table)
		return
	}
	line := d.Buffer().Cursor().Line
	set := p.tables(d)
	switch {
	case set.addressableAt(line) >= 0:
		p.openAt(d, line)
	case set.at(line) >= 0:
		p.h.Toast(plugin.ToastWarn, "Indent the table under its list item to open it as a sheet")
	case set.count() == 0:
		p.promptNewSheet(d)
	case set.count() == 1:
		p.openAt(d, set.book.Span(set.indexes()[0]).First)
	default:
		p.pickSheet(d, set, -1)
	}
}

func (p *Plugin) pickSheet(d plugin.Document, set *tableSet, current int) {
	var items []plugin.PickItem
	for _, table := range set.indexes() {
		items = append(items, plugin.PickItem{
			Label: set.label(table), Detail: set.describe(table), Current: table == current, Data: set.book.Span(table).First,
		})
	}
	p.h.Pick(plugin.PickOptions{
		Title: "Open Sheet", Placeholder: "Pick a table of this document", Items: items,
		EmptyText: "No matching table",
		OnAccept: func(item plugin.PickItem) {
			line := item.Data.(int)
			if g := p.activeGrid(); g != nil && g.doc.ID() == d.ID() {
				g.switchTo(g.set.addressableAt(line))
				return
			}
			p.openAt(d, line)
		},
	})
}

func (p *Plugin) newSheet() {
	d := p.h.ActiveDocument()
	if d == nil {
		p.newDocument(starters[0])
		return
	}
	if g := p.activeGrid(); g != nil {
		g.commitEdit()
	}
	p.promptNewSheet(d)
}

func (p *Plugin) promptNewSheet(d plugin.Document) {
	p.h.Prompt(plugin.PromptOptions{
		Title: "Insert Sheet", Label: "Columns × rows (includes header row)", Initial: defaultSheetSize, Placeholder: defaultSheetSize,
		Validate: func(value string) string {
			if _, _, ok := parseSheetSize(value); !ok {
				return fmt.Sprintf("Type columns x rows, from 1x2 up to %dx%d", maxNewColumns, maxNewRows)
			}
			return ""
		},
		OnAccept: func(value string) {
			if columns, rows, ok := parseSheetSize(value); ok {
				p.startAt = &sheet.Ref{}
				p.insertSheet(d, blankSheetLines(columns, rows))
				p.startAt = nil
			}
		},
	})
}

func (p *Plugin) promptNewBlank() {
	p.h.Prompt(plugin.PromptOptions{
		Title: "New Spreadsheet", Label: "Columns × rows (includes header row)", Initial: defaultSheetSize, Placeholder: defaultSheetSize,
		Validate: func(value string) string {
			if _, _, ok := parseSheetSize(value); !ok {
				return fmt.Sprintf("Type columns x rows, from 1x2 up to %dx%d", maxNewColumns, maxNewRows)
			}
			return ""
		},
		OnAccept: func(value string) {
			if columns, rows, ok := parseSheetSize(value); ok {
				p.openCreated(p.h.NewDocument(strings.Join(blankSheetLines(columns, rows), "\n") + "\n"))
			}
		},
	})
}

func (p *Plugin) pickNewDocument() {
	items := make([]plugin.PickItem, 0, len(starters)+1)
	for _, s := range starters {
		items = append(items, plugin.PickItem{Label: s.name, Detail: s.detail, Icon: icons.Sheet, HasIcon: true, Data: s})
	}
	items = append(items, plugin.PickItem{Label: "Custom Size…", Detail: "Choose columns and rows", Icon: icons.Sheet, HasIcon: true})
	p.h.Pick(plugin.PickOptions{
		Title: "New Spreadsheet", Placeholder: "What kind of sheet?", Items: items,
		OnAccept: func(item plugin.PickItem) {
			if s, ok := item.Data.(starter); ok {
				p.newDocument(s)
				return
			}
			p.promptNewBlank()
		},
	})
}

func (p *Plugin) newDocument(s starter) {
	p.openCreated(p.h.NewDocument(s.content()))
}

func (p *Plugin) openCreated(d plugin.Document) {
	line, start, ok := startCell(d.Buffer().Lines())
	if !ok {
		p.h.RevealPosition(d, buffer.Pos{})
		return
	}
	p.startAt = &start
	p.openFresh(d, line)
	p.startAt = nil
}

func blank(line string) bool { return strings.TrimSpace(line) == "" }

func insertBlock(d plugin.Document, line int, lines []string) (first int, err error) {
	b := d.Buffer()
	line = min(max(0, line), b.LineCount()-1)
	var block []string
	first = line
	switch {
	case !blank(b.Line(line)):
		block = append(block, b.Line(line), "")
		first = line + 2
	case line > 0 && !blank(b.Line(line-1)):
		block = append(block, "")
		first = line + 1
	}
	block = append(block, lines...)
	if line+1 < b.LineCount() && !blank(b.Line(line+1)) {
		block = append(block, "")
	}
	return first, d.ReplaceLines(line, line, block)
}

func (p *Plugin) insertSheet(d plugin.Document, lines []string) {
	line := d.Buffer().Cursor().Line
	if g := p.grids[d.ID()]; g != nil && p.h.ActiveViewID(d) == viewID {
		line = g.span().End - 1
		g.expectLine = g.span().First
	}
	first, err := insertBlock(d, line, lines)
	if g := p.grids[d.ID()]; g != nil {
		g.expectLine = -1
	}
	if !p.fail("New sheet", err) {
		return
	}
	d.Buffer().MoveTo(buffer.Pos{Line: first}, false)
	p.h.ActivateDocument(d)
	p.openFresh(d, first)
}

func (p *Plugin) absolute(path string) string {
	path = strings.TrimSpace(path)
	if filepath.IsAbs(path) {
		return filepath.Clean(path)
	}
	return filepath.Join(p.h.VaultRoot(), path)
}

func isDataFile(path string) bool {
	switch strings.ToLower(filepath.Ext(path)) {
	case ".csv", ".tsv", ".tab":
		return true
	}
	return false
}

func (p *Plugin) dataFiles(typed string) []string {
	var out []string
	for _, file := range p.h.Files() {
		if rel := p.h.RelPath(file); isDataFile(rel) && strings.HasPrefix(strings.ToLower(rel), strings.ToLower(typed)) {
			out = append(out, rel)
		}
	}
	return out
}

func (p *Plugin) promptImport(newDocument bool) {
	title := "Import CSV/TSV as a Table Here"
	if newDocument || p.h.ActiveDocument() == nil {
		title, newDocument = "Import CSV/TSV as a New Document", true
	}
	files := p.dataFiles("")
	if len(files) == 0 {
		p.typeImportPath(title, newDocument, "")
		return
	}
	near := ""
	if d := p.h.ActiveDocument(); d != nil && !d.Untitled() {
		near = filepath.Dir(p.h.RelPath(d.Path()))
	}
	slices.SortStableFunc(files, func(a, b string) int {
		return cmp.Or(-cmp.Compare(boolRank(filepath.Dir(a) == near), boolRank(filepath.Dir(b) == near)), strings.Compare(a, b))
	})
	listed := make([]plugin.PickItem, 0, len(files))
	for _, file := range files {
		listed = append(listed, plugin.PickItem{Label: filepath.Base(file), Detail: filepath.Dir(file), FilterText: file, Icon: icons.Sheet, HasIcon: true, Data: file})
	}
	items := func(query string) []plugin.PickItem {
		typed := strings.TrimSpace(query)
		if !isDataFile(typed) || slices.ContainsFunc(files, func(file string) bool { return strings.EqualFold(file, typed) }) {
			return listed
		}
		return append([]plugin.PickItem{{Label: "Import " + typed, Detail: "the file at this path", FilterText: query, Data: typedPath(typed)}}, listed...)
	}
	p.h.Pick(plugin.PickOptions{
		Title: title, Placeholder: "Pick a .csv or .tsv file, or type its path", Items: listed,
		Actions: []plugin.PickAction{{Label: "Type a Path…", Detail: "a file that is not in this list", Run: func() { p.typeImportPath(title, newDocument, "") }}},
		OnQuery: func(query string, picker plugin.Picker) { picker.SetItems(items(query)) },
		OnAccept: func(item plugin.PickItem) {
			switch data := item.Data.(type) {
			case string:
				p.importFile(data, newDocument)
			case typedPath:
				p.importTyped(title, newDocument, string(data))
			}
		},
	})
}

type typedPath string

func (p *Plugin) importTyped(title string, newDocument bool, path string) {
	if info, err := p.h.FS().Stat(p.absolute(path)); err == nil && !info.IsDir() {
		p.importFile(path, newDocument)
		return
	}
	p.typeImportPath(title, newDocument, path)
}

func boolRank(b bool) int {
	if b {
		return 1
	}
	return 0
}

func (p *Plugin) typeImportPath(title string, newDocument bool, initial string) {
	p.h.Prompt(plugin.PromptOptions{
		Title: title, Label: "File", Placeholder: "data.csv", Initial: initial,
		Complete: p.dataFiles,
		Validate: func(value string) string {
			if strings.TrimSpace(value) == "" {
				return "Type the path of a .csv or .tsv file"
			}
			if info, err := p.h.FS().Stat(p.absolute(value)); err != nil || info.IsDir() {
				return "No such file"
			}
			return ""
		},
		OnAccept: func(value string) { p.importFile(value, newDocument) },
	})
}

func (p *Plugin) importFile(path string, newDocument bool) {
	data, err := p.h.FS().ReadFile(p.absolute(path))
	if !p.fail("Import", err) {
		return
	}
	text := string(data)
	delimiter := delimiterOfPath(path)
	if delimiter == ',' {
		delimiter = sniffDelimiter(text)
	}
	imported := sheet.FromCSV(text, delimiter)
	alignNumericColumns(imported)
	d := p.h.ActiveDocument()
	if newDocument || d == nil {
		p.openFresh(p.h.NewDocument(imported.Markdown()), 0)
	} else {
		p.insertSheet(d, imported.Lines())
	}
	p.h.Toast(plugin.ToastSuccess, fmt.Sprintf("Imported %d rows %s %d columns from %s", imported.Rows()-1, p.times(), imported.Columns(), filepath.Base(path)))
}

func alignNumericColumns(sh *sheet.Sheet) {
	for col := 0; col < sh.Columns(); col++ {
		stats := statsOf(sh, area{col, 1, col, sh.Rows() - 1})
		if stats.count > 0 && stats.numbers == stats.count {
			_ = sh.SetAlignment(col, sheet.AlignRight)
		}
	}
}

type currentSheet struct {
	doc   plugin.Document
	sheet *sheet.Sheet
	label string
}

func (p *Plugin) currentSheet() (currentSheet, bool) {
	d := p.h.ActiveDocument()
	if d == nil {
		return currentSheet{}, false
	}
	if g := p.activeGrid(); g != nil {
		return currentSheet{d, g.sh, g.set.label(g.table)}, true
	}
	if p.h.ActiveViewID(d) != "" {
		return currentSheet{}, false
	}
	line := d.Buffer().Cursor().Line
	if st := p.states[d.ID()]; st != nil && st.version == d.Buffer().Version() {
		if table := st.set.addressableAt(line); table >= 0 {
			return currentSheet{d, st.set.book.Sheet(table), st.set.label(table)}, true
		}
		return currentSheet{}, false
	}
	set := p.tables(d)
	if table := set.addressableAt(line); table >= 0 {
		return currentSheet{d, set.book.Sheet(table), set.label(table)}, true
	}
	return currentSheet{}, false
}

func (p *Plugin) hasCurrentSheet() bool {
	_, ok := p.currentSheet()
	return ok
}

func exportName(current currentSheet) string {
	base := strings.TrimSuffix(current.doc.Name(), filepath.Ext(current.doc.Name()))
	label := strings.ToLower(strings.ReplaceAll(current.label, " ", "-"))
	return base + "-" + label + ".csv"
}

func (p *Plugin) promptExport(content sheet.CellContent) {
	if g := p.activeGrid(); g != nil {
		g.commitEdit()
	}
	current, ok := p.currentSheet()
	if !ok {
		p.h.Toast(plugin.ToastWarn, "Place the cursor in a table to export it")
		return
	}
	title := "Export Sheet to CSV (Values)"
	if content == sheet.ExportFormulas {
		title = "Export Sheet to CSV (Formulas)"
	}
	p.h.Prompt(plugin.PromptOptions{
		Title: title, Label: "Save as", Initial: exportName(current),
		Validate: func(value string) string {
			if strings.TrimSpace(value) == "" {
				return "Type a file name"
			}
			return ""
		},
		OnAccept: func(value string) { p.export(current, value, content) },
	})
}

func (p *Plugin) export(current currentSheet, path string, content sheet.CellContent) {
	target := p.absolute(path)
	write := func() {
		data := current.sheet.CSV(delimiterOfPath(target), content)
		if !p.fail("Export", p.h.FS().MkdirAll(filepath.Dir(target))) || !p.fail("Export", p.h.FS().WriteFile(target, []byte(data))) {
			return
		}
		p.h.Toast(plugin.ToastSuccess, fmt.Sprintf("Exported %s to %s", current.label, p.h.RelPath(target)))
	}
	if _, err := p.h.FS().Stat(target); err != nil {
		write()
		return
	}
	p.h.Confirm(plugin.ConfirmOptions{
		Title: "Replace File?", Message: p.h.RelPath(target) + " already exists.",
		Buttons: []plugin.Button{{Label: "Replace", Danger: true}, {Label: "Cancel", Default: true}},
		OnChoice: func(index int) {
			if index == 0 {
				write()
			}
		},
	})
}

func (g *gridView) pickFunction() {
	var items []plugin.PickItem
	for _, name := range functionNames() {
		hint := hintFor(name)
		items = append(items, plugin.PickItem{Label: hint.signature, Detail: hint.summary, FilterText: name + " " + hint.summary, Data: name})
	}
	g.p.h.Pick(plugin.PickOptions{
		Title: "Function Reference", Placeholder: "Search functions", Items: items,
		EmptyText: "No matching function",
		OnAccept:  func(item plugin.PickItem) { g.insertFunction(item.Data.(string)) },
	})
}
