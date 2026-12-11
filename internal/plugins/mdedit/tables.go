package mdedit

import (
	"slices"
	"sort"
	"strconv"
	"strings"

	"mdoffice/internal/core/buffer"
	"mdoffice/internal/core/markdown"
	"mdoffice/internal/core/sheet"
	"mdoffice/internal/plugin"
)

type tableWatch struct {
	tracked bool
	docID   int
	version uint64
	line    int
	first   int
	last    int
	row     int
	col     int
	dirty   bool
	busy    bool
}

func (w *tableWatch) forget(d plugin.Document) {
	if w.docID == d.ID() {
		*w = tableWatch{}
	}
}

func (w *tableWatch) touchedBy(c buffer.Change) bool {
	return c.FirstLine <= w.last && c.OldLastLine >= w.first
}

func (w *tableWatch) track(d plugin.Document, t *markdown.Table, line, row, col int, dirty bool) {
	*w = tableWatch{
		tracked: true, docID: d.ID(), version: d.Buffer().Version(), line: line,
		first: t.First, last: t.Last, row: row, col: col, dirty: dirty,
	}
}

func (p *Plugin) tableChanged(d plugin.Document, c buffer.Change) {
	w := &p.tables
	if p.h.ActiveViewID(d) != "" {
		w.forget(d)
		return
	}
	if !w.tracked || w.docID != d.ID() || w.busy {
		return
	}
	if w.touchedBy(c) {
		w.dirty = true
		w.last += c.NewLastLine - c.OldLastLine
	}
	before := d.Buffer().Selection()
	p.h.Post(func() {
		if !w.tracked || w.docID != d.ID() {
			return
		}
		if d.Buffer().CanRedo() {
			w.dirty = false
		}
		if d.Buffer().Selection() != before {
			return
		}
		w.version = d.Buffer().Version()
		if t, ok := tableAtCursor(d); ok && t.First == w.first {
			w.line = before.Head.Line
			w.row, w.col = t.Locate(before.Head.Line, before.Head.Col)
		}
	})
}

func tableAtCursor(d plugin.Document) (*markdown.Table, bool) {
	b := d.Buffer()
	line := b.Cursor().Line
	if structural(d, line) {
		return nil, false
	}
	return markdown.TableAt(bufferLines{b}, line)
}

func inTable(d plugin.Document) bool {
	_, ok := tableAtCursor(d)
	return ok
}

func (p *Plugin) tableCursorMoved(d plugin.Document) {
	w := &p.tables
	if w.busy {
		return
	}
	if p.h.ActiveViewID(d) != "" {
		w.forget(d)
		return
	}
	b := d.Buffer()
	locate := func() (t *markdown.Table, row, col int, ok bool) {
		if t, ok = tableAtCursor(d); ok {
			row, col = t.Locate(b.Cursor().Line, b.Cursor().Col)
		}
		return t, row, col, ok
	}
	t, row, col, here := locate()
	sameDoc := w.tracked && w.docID == d.ID()
	sameTable := sameDoc && here && t.First == w.first
	sameCell := sameTable && row == w.row && col == w.col
	navigated := sameDoc && b.Version() == w.version
	dirty := w.dirty && sameTable
	if navigated && w.dirty && !sameCell && !b.HasSelection() {
		p.formatTable(d, w.line)
		t, row, col, here = locate()
		dirty = false
	}
	if !here {
		*w = tableWatch{}
		return
	}
	w.track(d, t, b.Cursor().Line, row, col, dirty)
}

func (p *Plugin) formatTable(d plugin.Document, line int) {
	b := d.Buffer()
	if line < 0 || line >= b.LineCount() || structural(d, line) {
		return
	}
	t, ok := markdown.TableAt(bufferLines{b}, line)
	if !ok {
		return
	}
	dr := newDraft(b)
	dr.replace(t.Edit())
	edit, changed := dr.edit()
	if !changed {
		return
	}
	sel := b.Selection()
	if cur := sel.Head; sel.Empty() && cur.Line >= t.First && cur.Line <= t.Last {
		sel = caret(cellCaret(t, b.Line(cur.Line), cur))
	}
	p.tables.busy = true
	p.report("Format table", d.Apply([]buffer.Edit{edit}))
	b.SetSelection(sel)
	p.tables.busy = false
}

func cellCaret(t *markdown.Table, raw string, cur buffer.Pos) buffer.Pos {
	if cur.Line == t.First+1 {
		return buffer.Pos{Line: cur.Line, Col: min(cur.Col, len(t.Lines()[1]))}
	}
	row, col := t.Locate(cur.Line, cur.Col)
	line, start, end := t.CellSpan(row, col)
	return buffer.Pos{Line: line, Col: min(start+cellOffset(raw, col, cur.Col), end)}
}

func pipesIn(s string) []int {
	var out []int
	for i := 0; i < len(s); {
		switch s[i] {
		case '\\':
			i += 2
		case '|':
			out = append(out, i)
			i++
		case '`':
			j := i
			for j < len(s) && s[j] == '`' {
				j++
			}
			ticks := s[i:j]
			if k := closingTicks(s, j, ticks); k >= 0 {
				i = k + len(ticks)
			} else {
				i = j
			}
		default:
			i++
		}
	}
	return out
}

func closingTicks(s string, from int, ticks string) int {
	for i := from; i < len(s); {
		if s[i] != '`' {
			i++
			continue
		}
		j := i
		for j < len(s) && s[j] == '`' {
			j++
		}
		if j-i == len(ticks) {
			return i
		}
		i = j
	}
	return -1
}

func cellStarts(raw string) []int {
	body := skipBlanks(raw, parseItem(raw).quoteEnd)
	pipes := pipesIn(raw[body:])
	var starts []int
	from := body
	for k := 0; k <= len(pipes); k++ {
		end := len(raw)
		if k < len(pipes) {
			end = body + pipes[k]
		}
		edge := (k == 0 || k == len(pipes)) && len(pipes) > 0
		if !(edge && strings.TrimSpace(raw[from:end]) == "") {
			starts = append(starts, min(skipBlanks(raw, from), end))
		}
		from = end + 1
	}
	return starts
}

func cellOffset(raw string, col, cursor int) int {
	starts := cellStarts(raw)
	if col < 0 || col >= len(starts) {
		return 0
	}
	return max(0, cursor-starts[col])
}

func (p *Plugin) commitTable(d plugin.Document, t *markdown.Table, row, col int, selectCell bool) {
	dr := newDraft(d.Buffer())
	dr.replace(t.Edit())
	line, start, end := t.CellSpan(row, col)
	sel := caret(buffer.Pos{Line: line, Col: end})
	if selectCell {
		sel.Anchor.Col = start
	}
	p.tables.busy = true
	p.commit(d, dr, sel)
	p.tables.busy = false
	if fresh, ok := tableAtCursor(d); ok {
		p.tables.track(d, fresh, line, row, col, false)
	}
}

func (p *Plugin) tableTab(d plugin.Document, t *markdown.Table, direction int) bool {
	cur := d.Buffer().Cursor()
	row, col := t.Locate(cur.Line, cur.Col)
	onDelimiter := cur.Line == t.First+1
	var ok bool
	if direction > 0 {
		if onDelimiter {
			row, col, ok = 1, 0, len(t.Rows) > 1
		} else {
			row, col, ok = t.Next(row, col)
		}
		if !ok {
			row, col = t.InsertRow(len(t.Rows)), 0
		}
	} else if onDelimiter {
		row, col = 0, t.Columns()-1
	} else {
		row, col, _ = t.Prev(row, col)
	}
	p.commitTable(d, t, row, col, true)
	return true
}

func (p *Plugin) tablePipe(d plugin.Document) bool {
	b := d.Buffer()
	t, ok := tableAtCursor(d)
	cur := b.Cursor()
	if !ok || b.HasSelection() || cur.Line <= t.First+1 {
		return false
	}
	raw := b.Line(cur.Line)
	body := skipBlanks(raw, parseItem(raw).quoteEnd)
	if cur.Col < body || cur.Col > body && raw[cur.Col-1] == '\\' {
		return false
	}
	pipes := pipesIn(raw[body:])
	next := -1
	for _, pipe := range pipes {
		if body+pipe >= cur.Col {
			next = body + pipe
			break
		}
	}
	if next < 0 || strings.TrimSpace(raw[cur.Col:next]) != "" {
		return false
	}
	to := next + 1
	if row, _ := t.Locate(cur.Line, cur.Col); emptyRow(t.Rows[row]) && pipes[0] == 0 {
		to = body + 1
		if strings.TrimSpace(raw[body:cur.Col]) == "|" {
			to = cur.Col
		}
	}
	b.MoveTo(buffer.Pos{Line: cur.Line, Col: to}, false)
	p.reveal(d)
	return true
}

func emptyRow(cells []string) bool {
	for _, cell := range cells {
		if cell != "" {
			return false
		}
	}
	return true
}

func (p *Plugin) tableEnter(d plugin.Document, t *markdown.Table) bool {
	b := d.Buffer()
	cur := b.Cursor()
	raw := b.Line(cur.Line)
	if cur.Col <= skipBlanks(raw, parseItem(raw).quoteEnd) {
		return false
	}
	row, col := t.Locate(cur.Line, cur.Col)
	if cur.Line == t.First+1 {
		row, col = 0, 0
	}
	last := len(t.Rows) - 1
	if row == last && row > 0 && emptyRow(t.Rows[row]) {
		p.leaveTable(d, t, row)
		return true
	}
	target := row + 1
	if target > last {
		target = t.InsertRow(len(t.Rows))
	}
	p.commitTable(d, t, target, col, true)
	return true
}

func (p *Plugin) leaveTable(d plugin.Document, t *markdown.Table, row int) {
	t.DeleteRow(row)
	dr := newDraft(d.Buffer())
	dr.replace(t.Edit())
	after := t.First + len(t.Rows) + 1
	blankAt := func(line int) bool { return line < dr.Len() && strings.TrimSpace(dr.Line(line)) == "" }
	for _, line := range []int{after, after + 1} {
		if !blankAt(line) {
			dr.insert(line, "")
		}
	}
	if after+2 < dr.Len() && !blankAt(after+2) {
		dr.insert(after+2, "")
	}
	p.tables.busy = true
	p.commit(d, dr, caret(buffer.Pos{Line: after + 1}))
	p.tables.busy = false
	p.tables = tableWatch{}
}

type tableAction func(t *markdown.Table, row, col int) (newRow, newCol int, ok bool)

func (p *Plugin) tableCommand(id, title string, action tableAction) {
	p.tableCommandIn(id, title, func(plugin.Document) tableAction { return action })
}

func (p *Plugin) tableCommandIn(id, title string, actionIn func(d plugin.Document) tableAction) {
	p.commandWhen(id, title, "Table", inTable, func(d plugin.Document) {
		action := actionIn(d)
		t, ok := tableAtCursor(d)
		if !ok {
			return
		}
		b := d.Buffer()
		cur := b.Cursor()
		row, col := t.Locate(cur.Line, cur.Col)
		offset := cellOffset(b.Line(cur.Line), col, cur.Col)
		before := cloneRows(t.Rows)
		newRow, newCol, ok := action(t, row, col)
		if !ok {
			p.h.Toast(plugin.ToastWarn, title+" is not possible here")
			return
		}
		if edit := tableSheetEdits[id]; edit != nil {
			keepFormulas(t, before, p.numbers(b), func(sh *sheet.Sheet) error { return edit(sh, row, col, newRow, newCol) })
		}
		p.commitTable(d, t, newRow, newCol, false)
		if newRow == row && newCol == col {
			line, start, end := t.CellSpan(row, col)
			b.SetSelection(caret(buffer.Pos{Line: line, Col: min(start+offset, end)}))
		}
	})
}

func (p *Plugin) registerTableCommands() {
	p.tableCommand("mdedit.table-format", "Format Table", func(t *markdown.Table, row, col int) (int, int, bool) {
		return row, col, true
	})
	p.tableCommand("mdedit.table-row-above", "Insert Row Above", func(t *markdown.Table, row, col int) (int, int, bool) {
		return t.InsertRow(row), col, true
	})
	p.tableCommand("mdedit.table-row-below", "Insert Row Below", func(t *markdown.Table, row, col int) (int, int, bool) {
		return t.InsertRow(row + 1), col, true
	})
	p.tableCommand("mdedit.table-delete-row", "Delete Row", func(t *markdown.Table, row, col int) (int, int, bool) {
		if !t.DeleteRow(row) {
			return 0, 0, false
		}
		return min(row, len(t.Rows)-1), col, true
	})
	p.tableCommand("mdedit.table-column-left", "Insert Column Left", func(t *markdown.Table, row, col int) (int, int, bool) {
		return row, t.InsertColumn(col), true
	})
	p.tableCommand("mdedit.table-column-right", "Insert Column Right", func(t *markdown.Table, row, col int) (int, int, bool) {
		return row, t.InsertColumn(col + 1), true
	})
	p.tableCommand("mdedit.table-delete-column", "Delete Column", func(t *markdown.Table, row, col int) (int, int, bool) {
		if !t.DeleteColumn(col) {
			return 0, 0, false
		}
		return row, min(col, t.Columns()-1), true
	})
	p.tableCommand("mdedit.table-move-row-up", "Move Row Up", func(t *markdown.Table, row, col int) (int, int, bool) {
		return moveRow(t, row, -1), col, row >= 2
	})
	p.tableCommand("mdedit.table-move-row-down", "Move Row Down", func(t *markdown.Table, row, col int) (int, int, bool) {
		return moveRow(t, row, 1), col, row >= 1 && row < len(t.Rows)-1
	})
	p.tableCommand("mdedit.table-move-column-left", "Move Column Left", func(t *markdown.Table, row, col int) (int, int, bool) {
		return row, moveColumn(t, col, -1), col >= 1
	})
	p.tableCommand("mdedit.table-move-column-right", "Move Column Right", func(t *markdown.Table, row, col int) (int, int, bool) {
		return row, moveColumn(t, col, 1), col < t.Columns()-1
	})
	for _, a := range []struct {
		id, title string
		align     markdown.Align
	}{
		{"mdedit.table-align-left", "Align Column Left", markdown.AlignLeft},
		{"mdedit.table-align-center", "Align Column Center", markdown.AlignCenter},
		{"mdedit.table-align-right", "Align Column Right", markdown.AlignRight},
	} {
		p.tableCommand(a.id, a.title, func(t *markdown.Table, row, col int) (int, int, bool) {
			if t.Align[col] == a.align {
				t.Align[col] = markdown.AlignNone
			} else {
				t.Align[col] = a.align
			}
			return row, col, true
		})
	}
	p.tableCommandIn("mdedit.table-sort-ascending", "Sort Rows by Column (Ascending)", func(d plugin.Document) tableAction {
		return p.sortAction(d, false)
	})
	p.tableCommandIn("mdedit.table-sort-descending", "Sort Rows by Column (Descending)", func(d plugin.Document) tableAction {
		return p.sortAction(d, true)
	})
}

func moveRow(t *markdown.Table, row, delta int) int {
	target := row + delta
	if row < 1 || target < 1 || target >= len(t.Rows) {
		return row
	}
	t.Rows[row], t.Rows[target] = t.Rows[target], t.Rows[row]
	return target
}

func moveColumn(t *markdown.Table, col, delta int) int {
	target := col + delta
	if target < 0 || target >= t.Columns() {
		return col
	}
	t.Align[col], t.Align[target] = t.Align[target], t.Align[col]
	for _, cells := range t.Rows {
		cells[col], cells[target] = cells[target], cells[col]
	}
	return target
}

var numberNoise = strings.NewReplacer(",", "", "$", "", "€", "", "£", "", "%", "", " ", "", "\u00a0", "", "\u202f", "")

func cellNumber(cell string, comma bool) (float64, bool) {
	n, err := strconv.ParseFloat(numberNoise.Replace(sheet.LocalNumber(cell, comma)), 64)
	return n, err == nil
}

func cellLess(a, b string, comma bool) bool {
	x, xok := cellNumber(a, comma)
	y, yok := cellNumber(b, comma)
	switch {
	case xok && yok:
		return x < y
	case xok != yok:
		return xok
	}
	return strings.ToLower(a) < strings.ToLower(b)
}

func (p *Plugin) sortAction(d plugin.Document, descending bool) tableAction {
	numbers := p.numbers(d.Buffer())
	return func(t *markdown.Table, row, col int) (int, int, bool) {
		if len(t.Rows) < 3 {
			return row, col, false
		}
		to, moved := sortRows(t, row, col, descending, numbers)
		if len(moved) == 0 {
			p.h.SetStatusMessage("Rows are already in order by column " + sheet.ColumnName(col))
		} else {
			p.h.SetStatusMessage(sheet.SortedWords(moved, col, descending))
		}
		return to, col, true
	}
}

func sortRows(t *markdown.Table, row, col int, descending bool, numbers sheet.NumberStyle) (int, map[int]int) {
	if len(t.Rows) < 3 {
		return row, nil
	}
	if to, moved, ok := sortSheetRows(t, row, col, descending, numbers); ok {
		return to, moved
	}
	comma := numbers.Comma
	original := slices.Clone(t.Rows)
	body := t.Rows[1:]
	var current []string
	if row >= 1 {
		current = t.Rows[row]
	}
	sort.SliceStable(body, func(i, j int) bool {
		if descending {
			return cellLess(body[j][col], body[i][col], comma)
		}
		return cellLess(body[i][col], body[j][col], comma)
	})
	moved := map[int]int{}
	for to, cells := range t.Rows {
		if from := slices.IndexFunc(original, func(was []string) bool { return &was[0] == &cells[0] }); from != to {
			moved[from] = to
		}
	}
	if current == nil {
		return row, moved
	}
	return 1 + slices.IndexFunc(body, func(cells []string) bool { return &cells[0] == &current[0] }), moved
}

func tableSkeleton(columns, rows int) []string {
	header := make([]string, columns)
	for i := range header {
		header[i] = "Column " + strconv.Itoa(i+1)
	}
	lines := []string{"| " + strings.Join(header, " | ") + " |", "|" + strings.Repeat(" --- |", columns)}
	for i := 0; i < rows; i++ {
		lines = append(lines, "|"+strings.Repeat("  |", columns))
	}
	t, _ := markdown.TableAt(markdown.Lines(lines), 0)
	return t.Lines()
}

func parseTableSize(value string) (columns, rows int, ok bool) {
	parts := strings.FieldsFunc(strings.ToLower(value), func(c rune) bool {
		return c == 'x' || c == '×' || c == '*' || c == ',' || c == ' '
	})
	if len(parts) != 2 {
		return 0, 0, false
	}
	columns, errC := strconv.Atoi(parts[0])
	rows, errR := strconv.Atoi(parts[1])
	if errC != nil || errR != nil || columns < 1 || columns > 26 || rows < 1 || rows > 200 {
		return 0, 0, false
	}
	return columns, rows, true
}
