package mathlines

import (
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"mdoffice/internal/core/buffer"
	"mdoffice/internal/core/sheet"
	"mdoffice/internal/plugin"
)

const maxPasteColumns = 200

func (g *gridView) eachSelected(visit func(ref sheet.Ref)) {
	sel := g.selection()
	for row := sel.row0; row <= sel.row1; row++ {
		for col := sel.col0; col <= sel.col1; col++ {
			visit(sheet.Ref{Col: col, Row: row})
		}
	}
}

func (g *gridView) setCells(action string, cells map[sheet.Ref]string) {
	changed := false
	for ref, text := range cells {
		refs, err := g.sh.SetCell(ref, text)
		if !g.report(action, err) {
			break
		}
		changed = changed || refs != nil
	}
	if changed {
		g.write(action)
	}
}

func (g *gridView) clearSelection() {
	cells := map[sheet.Ref]string{}
	g.eachSelected(func(ref sheet.Ref) { cells[ref] = "" })
	g.setCells("Clear cells", cells)
}

func (g *gridView) copyValues() {
	g.copySelection(false)
	for r, row := range g.clip.raw {
		for c := range row {
			row[c] = g.cellDisplay(sheet.Ref{Col: g.clip.source.col0 + c, Row: g.clip.source.row0 + r})
		}
	}
	g.clip.values = true
	g.p.h.SetStatusMessage("Copied the values of " + g.clip.source.text())
}

func (g *gridView) copySelection(cut bool) {
	sel := g.selection()
	shown := make([][]string, sel.rows())
	raw := make([][]string, sel.rows())
	for r := range shown {
		shown[r] = make([]string, sel.columns())
		raw[r] = make([]string, sel.columns())
		for c := range shown[r] {
			ref := sheet.Ref{Col: sel.col0 + c, Row: sel.row0 + r}
			shown[r][c] = g.cellDisplay(ref)
			raw[r][c] = editableText(g.sh, ref)
		}
	}
	g.clip = &clipState{tsv: formatTSV(shown), raw: raw, source: sel, table: g.table, cut: cut}
	g.p.h.CopyText(g.clip.tsv)
	if cut {
		g.p.h.SetStatusMessage("Cut " + sel.text() + ", paste to move it")
		return
	}
	g.p.h.SetStatusMessage("Copied " + sel.text())
}

func (g *gridView) pendingCut() *clipState {
	clip := g.clip
	if clip == nil || !clip.cut || clip.table >= g.set.book.Tables() {
		return nil
	}
	source := g.set.book.Sheet(clip.table)
	for r, row := range clip.raw {
		for c, raw := range row {
			if editableText(source, sheet.Ref{Col: clip.source.col0 + c, Row: clip.source.row0 + r}) != raw {
				return nil
			}
		}
	}
	return clip
}

func (g *gridView) cancelCut() bool {
	if g.pendingCut() == nil {
		return false
	}
	g.clip.cut = false
	g.p.h.SetStatusMessage("Cancelled the cut")
	return true
}

func (g *gridView) moveCut(clip *clipState) {
	sel := g.selection()
	target := area{sel.col0, sel.row0, sel.col0 + clip.source.columns() - 1, sel.row0 + clip.source.rows() - 1}
	if !g.growTo(target) {
		return
	}
	var err error
	if clip.table == g.table {
		err = g.set.book.MoveRange(g.table, clip.source.first(), clip.source.last(), target.first())
	} else {
		err = g.moveAcross(clip, target)
	}
	if !g.report("Move cells", err) {
		g.adopt(g.p.tables(g.doc), g.table)
		return
	}
	g.write("Move cells")
	g.clip = &clipState{tsv: clip.tsv, raw: g.rawGrid(target), source: target, table: g.table}
	g.selectArea(target)
	g.p.h.SetStatusMessage("Moved " + clip.source.text() + " to " + target.text())
}

func (g *gridView) moveAcross(clip *clipState, target area) error {
	err := g.set.book.MoveRangeAcross(clip.table, clip.source.first(), clip.source.last(), g.table, target.first())
	if errors.Is(err, sheet.ErrUnnamedSheet) {
		return errors.New("name both sheets first, so the formulas can follow the cells")
	}
	return err
}

func (g *gridView) paste() { g.pasteText(g.p.h.ClipboardText()) }

func (g *gridView) pasteText(text string) {
	if clip := g.clip; clip != nil && (text == clip.tsv || text == "") {
		if clip.cut {
			if pending := g.pendingCut(); pending != nil {
				g.moveCut(pending)
				return
			}
			clip.cut = false
		}
		g.pasteGrid(clip.raw, func(raw string, target sheet.Ref, r, c int) string {
			if clip.cut || clip.values {
				return raw
			}
			return sheet.ShiftFormula(raw, target.Col-(clip.source.col0+c), target.Row-(clip.source.row0+r))
		})
		return
	}
	grid := parseClipboard(text)
	if len(grid) == 0 {
		g.p.h.SetStatusMessage("Nothing to paste")
		return
	}
	g.pasteGrid(grid, func(raw string, _ sheet.Ref, _, _ int) string { return raw })
}

func pasteTarget(sel area, rows, columns int) area {
	target := area{sel.col0, sel.row0, sel.col0 + columns - 1, sel.row0 + rows - 1}
	if sel.rows()%rows == 0 && sel.columns()%columns == 0 {
		target.col1, target.row1 = sel.col1, sel.row1
	}
	return target
}

func (g *gridView) growTo(target area) bool {
	if target.col1 >= maxPasteColumns {
		g.p.h.Toast(plugin.ToastWarn, fmt.Sprintf("Cannot paste past column %s", sheet.ColumnName(maxPasteColumns-1)))
		return false
	}
	for g.sh.Rows() <= target.row1 {
		if !g.report("Paste", g.set.book.InsertRow(g.table, g.sh.Rows())) {
			return false
		}
	}
	for g.sh.Columns() <= target.col1 {
		if !g.report("Paste", g.set.book.InsertColumn(g.table, g.sh.Columns())) {
			return false
		}
	}
	return true
}

func (g *gridView) pasteGrid(grid [][]string, adapt func(raw string, target sheet.Ref, r, c int) string) {
	rows, columns := len(grid), len(grid[0])
	target := pasteTarget(g.selection(), rows, columns)
	grew := target.row1 >= g.sh.Rows() || target.col1 >= g.sh.Columns()
	if !g.growTo(target) {
		return
	}
	changed := grew
	for row := target.row0; row <= target.row1; row++ {
		for col := target.col0; col <= target.col1; col++ {
			r, c := (row-target.row0)%rows, (col-target.col0)%columns
			ref := sheet.Ref{Col: col, Row: row}
			refs, err := g.sh.SetCell(ref, adapt(grid[r][c], ref, r, c))
			if !g.report("Paste", err) {
				return
			}
			changed = changed || refs != nil
		}
	}
	if changed {
		g.write("Paste")
	}
	g.selectArea(target)
	g.p.h.SetStatusMessage("Pasted " + target.text())
}

func (g *gridView) fill(action string, source func(sel area) (from sheet.Ref, first, last sheet.Ref, ok bool)) {
	sel := g.selection()
	changed := false
	for {
		from, first, last, ok := source(sel)
		if !ok {
			break
		}
		refs, err := g.sh.Fill(from, first, last)
		if !g.report(action, err) {
			return
		}
		changed = changed || len(refs) > 0
	}
	if changed {
		g.write(action)
	}
}

func (g *gridView) fillDown() {
	sel := g.selection()
	if sel.single() {
		if sel.row0 < 2 {
			return
		}
		sel.row0--
	}
	col := sel.col0
	g.fill("Fill down", func(area) (sheet.Ref, sheet.Ref, sheet.Ref, bool) {
		if col > sel.col1 {
			return sheet.Ref{}, sheet.Ref{}, sheet.Ref{}, false
		}
		from := sheet.Ref{Col: col, Row: sel.row0}
		col++
		return from, sheet.Ref{Col: from.Col, Row: sel.row0 + 1}, sheet.Ref{Col: from.Col, Row: sel.row1}, true
	})
}

func (g *gridView) fillRight() {
	sel := g.selection()
	if sel.single() {
		if sel.col0 < 1 {
			return
		}
		sel.col0--
	}
	row := sel.row0
	g.fill("Fill right", func(area) (sheet.Ref, sheet.Ref, sheet.Ref, bool) {
		if row > sel.row1 {
			return sheet.Ref{}, sheet.Ref{}, sheet.Ref{}, false
		}
		from := sheet.Ref{Col: sel.col0, Row: row}
		row++
		return from, sheet.Ref{Col: sel.col0 + 1, Row: from.Row}, sheet.Ref{Col: sel.col1, Row: from.Row}, true
	})
}

func (g *gridView) rawGrid(a area) [][]string {
	raw := make([][]string, a.rows())
	for r := range raw {
		raw[r] = make([]string, a.columns())
		for c := range raw[r] {
			raw[r][c] = editableText(g.sh, sheet.Ref{Col: a.col0 + c, Row: a.row0 + r})
		}
	}
	return raw
}

func (g *gridView) fillFrom(source, fill area) {
	fill = fill.clamp(g.sh.Columns(), g.sh.Rows())
	raw := g.rawGrid(source)
	down := fill.row1 > source.row1
	series := seriesOf(raw, down)
	cells := map[sheet.Ref]string{}
	for row := fill.row0; row <= fill.row1; row++ {
		for col := fill.col0; col <= fill.col1; col++ {
			ref := sheet.Ref{Col: col, Row: row}
			if source.contains(ref) {
				continue
			}
			r, c := (row-source.row0)%source.rows(), (col-source.col0)%source.columns()
			line, step := c, row-source.row0
			if !down {
				line, step = r, col-source.col0
			}
			if text, ok := series[line].at(step); ok {
				cells[ref] = text
				continue
			}
			cells[ref] = sheet.ShiftFormula(raw[r][c], col-(source.col0+c), row-(source.row0+r))
		}
	}
	g.setCells("Fill", cells)
	g.selectArea(fill)
	g.p.h.SetStatusMessage("Filled " + fill.text())
}

func (g *gridView) fillToNeighbour(sel area) {
	below := sel.row1 + 1
	last := sel.row1
	for _, col := range []int{sel.col0 - 1, sel.col1 + 1} {
		row := below
		for g.sh.Contains(sheet.Ref{Col: col, Row: row}) && !g.empty(sheet.Ref{Col: col, Row: row}) {
			row++
		}
		if row-1 > last {
			last = row - 1
			break
		}
	}
	if last == sel.row1 {
		g.p.h.SetStatusMessage("No neighbouring data to fill down to")
		return
	}
	fill := sel
	fill.row1 = last
	g.fillFrom(sel, fill)
}

func (g *gridView) structural(action string, err error) bool {
	g.filled = filledCells{}
	if !g.report(action, err) {
		g.adopt(g.p.tables(g.doc), g.table)
		return false
	}
	g.write(action)
	return true
}

func (g *gridView) insertRow(below bool) {
	sel := g.selection()
	if g.wholeColumnsSelected() && sel.rows() > 1 {
		sel.row0, sel.row1 = g.cur.Row, g.cur.Row
	}
	at, count := sel.row0, sel.rows()
	if g.keepGrownRow(count) {
		return
	}
	if below {
		at = sel.row1 + 1
	}
	if at < 1 {
		g.p.h.Toast(plugin.ToastWarn, "Rows cannot go above the header row")
		return
	}
	insert := g.set.book.InsertRow
	if g.sh.AggregatesRowsAbove(at) && !g.sh.AggregatesRowsAbove(at-1) {
		insert = g.set.book.ExtendRows
	}
	var err error
	for i := 0; i < count && err == nil; i++ {
		err = insert(g.table, at)
	}
	for row := at; row < at+count && err == nil; row++ {
		g.sh.FillFormulasFromAbove(row)
	}
	if !g.structural("Insert row", err) {
		return
	}
	g.rememberFilled(at, at+count-1)
	if col, ok := g.firstEmptyColumn(at); ok && count == 1 && sel.single() {
		g.moveTo(sheet.Ref{Col: col, Row: at}, false)
		return
	}
	g.selectArea(area{sel.col0, at, sel.col1, at + count - 1})
}

type filledCells struct {
	table int
	cells map[sheet.Ref]string
}

func (g *gridView) rememberFilled(first, last int) {
	cells := map[sheet.Ref]string{}
	for row := first; row <= last; row++ {
		for col := 0; col < g.sh.Columns(); col++ {
			if ref := (sheet.Ref{Col: col, Row: row}); g.sh.IsFormula(ref) {
				cells[ref] = g.sh.Text(ref)
			}
		}
	}
	g.filled = filledCells{table: g.table, cells: cells}
}

func (g *gridView) autoFilled(ref sheet.Ref) bool {
	text, ok := g.filled.cells[ref]
	return ok && g.filled.table == g.table && g.sh.Text(ref) == text
}

func (g *gridView) firstEmptyColumn(row int) (int, bool) {
	for col := 0; col < g.sh.Columns(); col++ {
		if g.empty(sheet.Ref{Col: col, Row: row}) {
			return col, true
		}
	}
	return 0, false
}

func (g *gridView) typeOverFilled(text string) {
	ref := g.cur
	g.p.h.Confirm(plugin.ConfirmOptions{
		Title:   "Replace the Formula?",
		Message: ref.String() + " was filled in from the row above with " + g.sh.Text(ref) + ".",
		Buttons: []plugin.Button{{Label: "Replace"}, {Label: "Keep Formula", Default: true}},
		OnChoice: func(index int) {
			if index != 0 || g.cur != ref || !g.autoFilled(ref) {
				return
			}
			delete(g.filled.cells, ref)
			g.beginEdit(text, true)
		},
	})
}

func (g *gridView) keepGrownRow(count int) bool {
	grown := g.grown
	if count != 1 || !grown.set || grown.table != g.table || grown.row != g.cur.Row || grown.version != g.doc.Buffer().Version() {
		return false
	}
	g.grown = grownRow{}
	g.p.h.SetStatusMessage("Kept the new row " + strconv.Itoa(grown.row+1))
	return true
}

func (g *gridView) deleteRows() {
	sel := g.selection()
	first := max(1, sel.row0)
	if sel.row1 < 1 {
		g.p.h.Toast(plugin.ToastWarn, "The header row cannot be deleted")
		return
	}
	var err error
	for row := sel.row1; row >= first && err == nil; row-- {
		err = g.set.book.DeleteRow(g.table, row)
	}
	if g.structural("Delete row", err) {
		g.moveTo(sheet.Ref{Col: g.cur.Col, Row: first}, false)
	}
}

func (g *gridView) widthsAfterInsert(at int) {
	shifted := map[int]int{}
	for col, width := range g.manual {
		if col >= at {
			col++
		}
		shifted[col] = width
	}
	g.manual = shifted
}

func (g *gridView) widthsAfterDelete(first, last int) {
	shifted := map[int]int{}
	for col, width := range g.manual {
		switch {
		case col < first:
			shifted[col] = width
		case col > last:
			shifted[col-(last-first+1)] = width
		}
	}
	g.manual = shifted
}

func (g *gridView) insertColumn(right bool) {
	sel := g.selection()
	if g.wholeRowsSelected() && sel.columns() > 1 {
		sel.col0, sel.col1 = g.cur.Col, g.cur.Col
	}
	at, count := sel.col0, sel.columns()
	if right {
		at = sel.col1 + 1
	}
	if g.sh.Columns()+count > maxPasteColumns {
		g.p.h.Toast(plugin.ToastWarn, fmt.Sprintf("A sheet holds at most %d columns", maxPasteColumns))
		return
	}
	step := g.widthsBefore()
	insert := g.set.book.InsertColumn
	if at > 0 && g.sh.AggregatesColumnsLeft(at) && !g.sh.AggregatesColumnsLeft(at-1) {
		insert = g.set.book.ExtendColumns
	}
	var err error
	for i := 0; i < count && err == nil; i++ {
		err = insert(g.table, at)
	}
	if g.structural("Insert column", err) {
		for i := 0; i < count; i++ {
			g.widthsAfterInsert(at)
		}
		g.rememberWidths(step)
		g.selectArea(area{at, sel.row0, at + count - 1, sel.row1})
	}
}

func (g *gridView) deleteColumns() {
	sel := g.selection()
	if sel.columns() >= g.sh.Columns() {
		g.p.h.Toast(plugin.ToastWarn, "A sheet keeps at least one column")
		return
	}
	step := g.widthsBefore()
	var err error
	for col := sel.col1; col >= sel.col0 && err == nil; col-- {
		err = g.set.book.DeleteColumn(g.table, col)
	}
	if g.structural("Delete column", err) {
		g.widthsAfterDelete(sel.col0, sel.col1)
		g.rememberWidths(step)
		g.moveTo(sheet.Ref{Col: sel.col0, Row: g.cur.Row}, false)
	}
}

func (g *gridView) moveRow(delta int) {
	from, to := g.cur.Row, g.cur.Row+delta
	if from < 1 || to < 1 || to >= g.sh.Rows() {
		return
	}
	if g.structural("Move row", g.set.book.MoveRow(g.table, from, to)) {
		g.moveTo(sheet.Ref{Col: g.cur.Col, Row: to}, false)
	}
}

func (g *gridView) moveColumn(delta int) {
	from, to := g.cur.Col, g.cur.Col+delta
	if to < 0 || to >= g.sh.Columns() {
		return
	}
	step := g.widthsBefore()
	if g.structural("Move column", g.set.book.MoveColumn(g.table, from, to)) {
		g.manual = swappedWidths(g.manual, from, to)
		g.rememberWidths(step)
		g.moveTo(sheet.Ref{Col: to, Row: g.cur.Row}, false)
	}
}

func (g *gridView) sortBlocks() []sheet.RowBlock {
	sel := g.selection()
	if sel.rows() > 1 && !g.wholeColumnsSelected() {
		return []sheet.RowBlock{{First: max(1, sel.row0), Last: sel.row1}}
	}
	return g.sh.SortBlocks()
}

func rowsText(blocks []sheet.RowBlock) string {
	var parts []string
	rows := 0
	for _, b := range blocks {
		rows += b.Last - b.First + 1
		if b.First == b.Last {
			parts = append(parts, strconv.Itoa(b.First+1))
			continue
		}
		parts = append(parts, strconv.Itoa(b.First+1)+"-"+strconv.Itoa(b.Last+1))
	}
	noun := "rows "
	if rows == 1 {
		noun = "row "
	}
	if len(parts) == 1 {
		return noun + parts[0]
	}
	return noun + strings.Join(parts[:len(parts)-1], ", ") + " and " + parts[len(parts)-1]
}

func (g *gridView) keptRows(blocks []sheet.RowBlock) []sheet.RowBlock {
	if len(blocks) == 0 {
		return nil
	}
	var kept []sheet.RowBlock
	for row := blocks[0].First; row <= blocks[len(blocks)-1].Last || row < g.sh.Rows() && g.sh.FixedRow(row); row++ {
		inside := slices.ContainsFunc(blocks, func(b sheet.RowBlock) bool { return row >= b.First && row <= b.Last })
		if inside || g.rowBlank(row) {
			continue
		}
		if n := len(kept); n > 0 && kept[n-1].Last == row-1 {
			kept[n-1].Last = row
			continue
		}
		kept = append(kept, sheet.RowBlock{First: row, Last: row})
	}
	return kept
}

func (g *gridView) sortBy(descending bool) {
	blocks := slices.DeleteFunc(g.sortBlocks(), func(b sheet.RowBlock) bool { return b.Last <= b.First })
	if len(blocks) == 0 {
		g.p.h.SetStatusMessage("Nothing to sort")
		return
	}
	column := g.cur.Col
	order := "ascending"
	if descending {
		order = "descending"
	}
	moved, err := g.set.book.SortWithin(g.table, column, descending, blocks)
	if !g.structural("Sort", err) {
		return
	}
	if len(moved) == 0 {
		g.p.h.SetStatusMessage(fmt.Sprintf("%s are already in %s order by column %s", capitalised(rowsText(blocks)), order, sheet.ColumnName(column)))
		return
	}
	message := fmt.Sprintf("Sorted %s by column %s, %s", rowsText(blocks), sheet.ColumnName(column), order)
	if kept := g.keptRows(blocks); len(kept) > 0 {
		message += " · " + rowsText(kept) + " kept in place"
	}
	g.p.h.SetStatusMessage(message)
}

func capitalised(text string) string { return strings.ToUpper(text[:1]) + text[1:] }

func (g *gridView) setAlignment(alignment sheet.Alignment) {
	sel := g.selection()
	var err error
	for col := sel.col0; col <= sel.col1 && err == nil; col++ {
		err = g.sh.SetAlignment(col, alignment)
	}
	g.structural("Align column", err)
}

func (g *gridView) cycleAlignment() {
	next := map[sheet.Alignment]sheet.Alignment{
		sheet.AlignNone: sheet.AlignLeft, sheet.AlignLeft: sheet.AlignCenter,
		sheet.AlignCenter: sheet.AlignRight, sheet.AlignRight: sheet.AlignNone,
	}
	g.setAlignment(next[g.sh.Alignment(g.cur.Col)])
}

func changedArea(before, after *sheet.Sheet) (area, bool) {
	switch {
	case before.Columns() != after.Columns():
		first, last := changedLines(before.Columns(), after.Columns(), func(b, a int) bool {
			return sameLine(before, after, min(before.Rows(), after.Rows()), func(i int) (sheet.Ref, sheet.Ref) {
				return sheet.Ref{Col: b, Row: i}, sheet.Ref{Col: a, Row: i}
			})
		})
		return area{first, 0, last, after.Rows() - 1}, true
	case before.Rows() != after.Rows():
		first, last := changedLines(before.Rows(), after.Rows(), func(b, a int) bool {
			return sameLine(before, after, after.Columns(), func(i int) (sheet.Ref, sheet.Ref) {
				return sheet.Ref{Col: i, Row: b}, sheet.Ref{Col: i, Row: a}
			})
		})
		return area{0, first, after.Columns() - 1, last}, true
	}
	changed := area{after.Columns(), after.Rows(), -1, -1}
	for row := 0; row < after.Rows(); row++ {
		for col := 0; col < after.Columns(); col++ {
			ref := sheet.Ref{Col: col, Row: row}
			if before.Text(ref) != after.Text(ref) {
				changed = area{min(changed.col0, col), min(changed.row0, row), max(changed.col1, col), max(changed.row1, row)}
			}
		}
	}
	return changed, changed.col1 >= 0
}

func sameLine(before, after *sheet.Sheet, length int, refs func(i int) (sheet.Ref, sheet.Ref)) bool {
	for i := 0; i < length; i++ {
		b, a := refs(i)
		if before.Display(b) != after.Display(a) {
			return false
		}
	}
	return true
}

func changedLines(before, after int, same func(b, a int) bool) (first, last int) {
	lead := 0
	for lead < min(before, after) && same(lead, lead) {
		lead++
	}
	trail := 0
	for trail < min(before, after)-lead && same(before-1-trail, after-1-trail) {
		trail++
	}
	last = after - 1 - trail
	if last < lead {
		at := min(lead, after-1)
		return at, at
	}
	return lead, last
}

func swappedWidths(manual map[int]int, a, b int) map[int]int {
	out := map[int]int{}
	for col, width := range manual {
		switch col {
		case a:
			col = b
		case b:
			col = a
		}
		out[col] = width
	}
	return out
}

type widthStep struct {
	table         int
	before, after string
	widthsBefore  map[int]int
	widthsAfter   map[int]int
}

func (g *gridView) sheetKey() string { return strings.Join(g.sh.Lines(), "\n") }

func copyWidths(manual map[int]int) map[int]int {
	out := make(map[int]int, len(manual))
	for col, width := range manual {
		out[col] = width
	}
	return out
}

func (g *gridView) widthsBefore() widthStep {
	return widthStep{table: g.table, before: g.sheetKey(), widthsBefore: copyWidths(g.manual)}
}

func (g *gridView) rememberWidths(step widthStep) {
	step.after, step.widthsAfter = g.sheetKey(), copyWidths(g.manual)
	g.widthUndo = append(g.widthUndo, step)
	g.widthRedo = nil
}

func (g *gridView) replayWidths(from *[]widthStep, to *[]widthStep, was string, undoing bool) {
	if len(*from) == 0 {
		return
	}
	step := (*from)[len(*from)-1]
	fromKey, toKey, widths := step.after, step.before, step.widthsBefore
	if !undoing {
		fromKey, toKey, widths = step.before, step.after, step.widthsAfter
	}
	if step.table != g.table || was != fromKey || g.sheetKey() != toKey {
		return
	}
	*from = (*from)[:len(*from)-1]
	*to = append(*to, step)
	g.manual = copyWidths(widths)
}

func (g *gridView) timeTravel(step func() bool, undoing bool, nothing, outside string) {
	g.filled = filledCells{}
	before, table := g.sh, g.table
	was := g.sheetKey()
	if !step() {
		g.p.h.SetStatusMessage(nothing)
		return
	}
	if g.p.grids[g.doc.ID()] != g {
		return
	}
	if table == g.table {
		if undoing {
			g.replayWidths(&g.widthUndo, &g.widthRedo, was, true)
		} else {
			g.replayWidths(&g.widthRedo, &g.widthUndo, was, false)
		}
	}
	changed, ok := changedArea(before, g.sh)
	if !ok || table != g.table {
		g.p.h.SetStatusMessage(outside)
		return
	}
	g.selectArea(changed)
}

func (g *gridView) undo() {
	g.timeTravel(g.doc.Buffer().Undo, true, "Nothing to undo", "Undid a change outside this sheet")
}

func (g *gridView) redo() {
	g.timeTravel(g.doc.Buffer().Redo, false, "Nothing to redo", "Redid a change outside this sheet")
}

func (g *gridView) switchTo(table int) {
	if table == g.table || table < 0 || table >= len(g.set.addressable) || !g.set.addressable[table] {
		return
	}
	if g.edit != nil && (g.away() || g.canPoint()) {
		g.visit(table)
		return
	}
	g.commitEdit()
	g.show(table)
}

func (g *gridView) show(table int) {
	g.nameBox = nil
	g.places[g.table] = sheetPlace{cur: g.cur, anchor: g.anchor, top: g.top, left: g.left, manual: g.manual}
	place, seen := g.places[table]
	if !seen {
		place = sheetPlace{cur: sheet.Ref{Row: 1}, anchor: sheet.Ref{Row: 1}, top: 1, manual: map[int]int{}}
	}
	g.cur, g.anchor, g.top, g.left, g.manual = place.cur, place.anchor, place.top, place.left, place.manual
	g.adopt(g.set, table)
	g.moveTo(g.cur, true)
	g.revealTab = true
}

func (g *gridView) stepSheet(delta int) {
	indexes := g.set.indexes()
	for i, table := range indexes {
		if table == g.table {
			g.switchTo(indexes[(i+delta+len(indexes))%len(indexes)])
			return
		}
	}
}

var (
	sheetCommentPattern = regexp.MustCompile(`(?i)^[\s>]*<!--\s*sheet\s*:.*-->\s*$`)
	sheetNamePattern    = regexp.MustCompile(`^[\pL_][\pL\pN_.]*$`)
)

func (g *gridView) nameCommentLine() int {
	b := g.doc.Buffer()
	for line := g.span().First - 1; line >= 0; line-- {
		text := b.Line(line)
		if strings.TrimSpace(text) == "" {
			continue
		}
		if sheetCommentPattern.MatchString(text) {
			return line
		}
		break
	}
	return -1
}

func (g *gridView) validateSheetName(name string) string {
	name = strings.TrimSpace(name)
	switch {
	case name == "":
		if g.sh.Name() == "" {
			return "Type a name"
		}
		return ""
	case !sheetNamePattern.MatchString(name):
		return "Use letters, digits, _ and . only, starting with a letter"
	}
	if _, isCell := sheet.ParseRef(name); isCell {
		return "A cell address cannot be a sheet name"
	}
	for _, i := range g.set.indexes() {
		if i != g.table && strings.EqualFold(g.set.book.Sheet(i).Name(), name) {
			return "Another sheet already has this name"
		}
	}
	return ""
}

func (g *gridView) duplicateSheet() {
	g.commitEdit()
	original := g.set.label(g.table)
	g.expectLine = g.span().First
	first, err := insertBlock(g.doc, g.set.book.Span(g.set.book.Tables()-1).End-1, g.sh.Lines())
	g.expectLine = -1
	if !g.p.fail("Duplicate sheet", err) {
		return
	}
	g.adopt(g.p.tables(g.doc), g.table)
	if table := g.set.addressableAt(first); table >= 0 {
		g.switchTo(table)
	}
	g.p.h.SetStatusMessage("This is a copy of " + original + ", after the last sheet. Alt+N names it")
}

func (g *gridView) promptName() {
	g.commitEdit()
	g.p.h.Prompt(plugin.PromptOptions{
		Title: "Name This Sheet", Label: "Name", Initial: g.sh.Name(), Placeholder: "budget",
		Validate: g.validateSheetName,
		OnAccept: func(value string) { g.rename(strings.TrimSpace(value)) },
	})
}

func (g *gridView) rename(name string) {
	if name == g.sh.Name() {
		return
	}
	b := g.doc.Buffer()
	first := g.span().First
	existing := g.nameCommentLine()
	indent := b.Line(first)
	indent = indent[:len(indent)-len(strings.TrimLeft(indent, " \t>"))]
	comment := indent + "<!-- sheet: " + name + " -->"
	at := func(line, col int) buffer.Pos { return buffer.Pos{Line: line, Col: col} }
	var naming buffer.Edit
	switch {
	case existing >= 0 && name == "":
		g.expectLine = first - 1
		naming = buffer.Edit{Range: buffer.Range{Start: at(existing, 0), End: at(existing+1, 0)}}
	case existing >= 0:
		g.expectLine = first
		naming = buffer.Edit{Range: buffer.Range{Start: at(existing, 0), End: at(existing, len(b.Line(existing)))}, Text: comment}
	default:
		g.expectLine = first + 1
		naming = buffer.Edit{Range: buffer.Range{Start: at(first, 0), End: at(first, 0)}, Text: comment + "\n"}
	}
	if !g.report("Name sheet", g.set.book.RenameSheet(g.table, name)) {
		g.expectLine = -1
		return
	}
	err := g.p.applyOwn(g.doc, append([]buffer.Edit{naming}, g.tableEdits()...))
	g.expectLine = -1
	if g.report("Name sheet", err) {
		g.revealTab = true
	}
}
