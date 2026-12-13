package mathlines

import (
	"slices"
	"sort"
	"strings"
	"time"

	"mdoffice/internal/core/buffer"
	"mdoffice/internal/core/sheet"
	"mdoffice/internal/core/theme"
	"mdoffice/internal/icons"
	"mdoffice/internal/plugin"
	"mdoffice/internal/ui/draw"
)

const (
	inlineDebounce  = 120 * time.Millisecond
	instantCells    = 6000
	instantDocLines = 8000
)

type docState struct {
	set      *tableSet
	spans    []sheet.TableSpan
	formulas []bool
	version  uint64
	cells    int
	stale    bool
	widths   map[int][]int
	places   map[*sheet.Sheet][]int
}

func newDocState(set *tableSet, version uint64) *docState {
	st := &docState{set: set, version: version}
	for i := 0; i < set.book.Tables(); i++ {
		st.spans = append(st.spans, set.book.Span(i))
		st.cells += set.book.Sheet(i).Rows() * set.book.Sheet(i).Columns()
		st.formulas = append(st.formulas, set.addressable[i] && hasFormulas(set.book.Sheet(i)))
	}
	return st
}

func (st *docState) shift(change buffer.Change) {
	delta := change.NewLastLine - change.OldLastLine
	if delta == 0 {
		return
	}
	for i := range st.spans {
		span := &st.spans[i]
		switch {
		case change.OldLastLine < span.First:
			span.First += delta
			span.End += delta
		case change.FirstLine < span.End:
			span.End = max(span.First+2, span.End+delta)
		}
	}
}

func (st *docState) touches(change buffer.Change) bool {
	for _, span := range st.spans {
		if change.FirstLine <= span.End+1 && change.OldLastLine >= span.First-2 {
			return true
		}
	}
	return false
}

func (st *docState) tableAt(line int) int {
	i := sort.Search(len(st.spans), func(i int) bool { return st.spans[i].End > line })
	if i < len(st.spans) && line >= st.spans[i].First {
		return i
	}
	return -1
}

func (p *Plugin) registerInline() {
	p.states = map[int]*docState{}
	p.dirty = map[int]plugin.Document{}
	p.refresh = p.h.Debounce(inlineDebounce, p.recomputeDirty)
	p.h.AddDocumentListener(p.documentEvent)
	p.h.AddDecorator(p.decorate)
	p.h.AddHoverProvider(p.hover)
	p.h.AddCursorListener(p.hintSheet)
}

func (p *Plugin) hintSheet(d plugin.Document) {
	st := p.states[d.ID()]
	if st == nil || st.stale || p.h.ActiveDocument() != d || p.h.ActiveViewID(d) != "" {
		return
	}
	table := st.tableAt(d.Buffer().Cursor().Line)
	if table < 0 || !st.set.addressable[table] {
		p.hinted = tableHint{}
		return
	}
	at := tableHint{doc: d.ID(), first: st.spans[table].First, set: true}
	if p.hinted == at {
		return
	}
	p.hinted = at
	keys := p.h.CommandKeys(commandOpen)
	if keys == "" {
		return
	}
	p.h.SetStatusMessage(keys + " opens the sheet")
	if !p.h.Memory().Bool(sheetHintShown, false) && hasFormula(d, st.spans[table]) {
		p.h.Remember(sheetHintShown, true)
		p.h.Toast(plugin.ToastInfo, keys+" opens this table as a sheet, with its formulas worked out.")
	}
}

func hasFormula(d plugin.Document, span sheet.TableSpan) bool {
	for line := span.First; line < span.End && line < d.Buffer().LineCount(); line++ {
		for _, cell := range strings.Split(d.Buffer().Line(line), "|") {
			if strings.HasPrefix(strings.TrimSpace(cell), "=") {
				return true
			}
		}
	}
	return false
}

const sheetHintShown = "sheet_hint_shown"

func (p *Plugin) documentEvent(e plugin.DocumentEvent) {
	switch e.Kind {
	case plugin.DocumentOpened, plugin.DocumentActivated:
		if st := p.states[e.Doc.ID()]; st == nil || st.version != e.Doc.Buffer().Version() {
			p.recompute(e.Doc)
		}
	case plugin.DocumentChanged:
		p.documentChanged(e.Doc, e.Change)
	case plugin.DocumentClosed:
		delete(p.states, e.Doc.ID())
		delete(p.dirty, e.Doc.ID())
		delete(p.grids, e.Doc.ID())
		delete(p.shortSeen, e.Doc.ID())
		delete(p.shortFlagged, e.Doc.ID())
		delete(p.follow, e.Doc.ID())
	}
}

func (p *Plugin) documentChanged(d plugin.Document, change buffer.Change) {
	st := p.states[d.ID()]
	if !p.inline {
		return
	}
	if d.Buffer().LineCount() <= instantDocLines && (st == nil || st.cells <= instantCells) {
		var before *tableSet
		if _, waiting := p.dirty[d.ID()]; st != nil && !st.stale && !waiting {
			before = st.set
		}
		delete(p.dirty, d.ID())
		now := newDocState(p.tables(d), d.Buffer().Version())
		p.states[d.ID()] = now
		p.hintSheet(d)
		p.noticeShortTotals(d, now.set)
		p.forgetRetyped(d, before, now.set)
		p.reconcileOutside(d, before, now.set, change)
		return
	}
	if st != nil {
		st.stale = st.stale || st.touches(change)
		st.shift(change)
	}
	p.dirty[d.ID()] = d
	p.refresh()
}

func (p *Plugin) recomputeDirty() {
	for id, d := range p.dirty {
		delete(p.dirty, id)
		p.recompute(d)
	}
}

func (p *Plugin) recompute(d plugin.Document) {
	if !p.inline {
		delete(p.states, d.ID())
		return
	}
	lines := d.Buffer().Lines()
	version := d.Buffer().Version()
	id := d.ID()
	decimals := p.maxDecimals
	tab := sheet.WithTabWidth(d.Buffer().Options().TabWidth)
	numbers := p.numbers(lines)
	plugin.Async(p.h, func() (*docState, error) {
		return newDocState(parseTables(lines, decimals, tab, numbers), version), nil
	}, func(st *docState, _ error) {
		if d.Buffer().Version() == version {
			p.states[id] = st
			p.hintSheet(d)
			p.noticeShortTotals(d, st.set)
		}
	})
}

func (p *Plugin) arrow() string {
	if p.h.Icons().Kind() == icons.KindASCII {
		return "->"
	}
	return "→"
}

func (p *Plugin) times() string {
	if p.h.Icons().Kind() == icons.KindASCII {
		return "x"
	}
	return "×"
}

type inlineCell struct {
	span  cellSpan
	ref   sheet.Ref
	sheet *sheet.Sheet
}

type tableLine struct {
	table     int
	row       int
	delimiter bool
	spans     []cellSpan
	cells     []inlineCell
}

func (p *Plugin) formulaTableAt(d plugin.Document, line int) (*docState, int) {
	st := p.states[d.ID()]
	if st == nil || !p.inline || st.stale {
		return nil, -1
	}
	table := st.tableAt(line)
	if table < 0 || !st.formulas[table] {
		return nil, -1
	}
	return st, table
}

func readTableLine(st *docState, table int, text string, line int) (tableLine, bool) {
	span := st.spans[table]
	sh := st.set.book.Sheet(table)
	out := tableLine{table: table, delimiter: line == span.First+1}
	if out.delimiter {
		out.spans = rowCellSpans(text, prefixLength(sh, 0, text))
		return out, true
	}
	row, ok := sheetRowOfLine(span, line)
	if !ok {
		return out, false
	}
	out.row = row
	out.spans = rowCellSpans(text, prefixLength(sh, row, text))
	if !strings.Contains(text, "=") {
		return out, true
	}
	for col, cell := range out.spans {
		ref := sheet.Ref{Col: col, Row: row}
		if sh.IsFormula(ref) && text[cell.start:cell.end] == sh.Text(ref) {
			out.cells = append(out.cells, inlineCell{span: cell, ref: ref, sheet: sh})
		}
	}
	return out, true
}

func (p *Plugin) formulaCells(d plugin.Document, line int) []inlineCell {
	st, table := p.formulaTableAt(d, line)
	if st == nil {
		return nil
	}
	read, _ := readTableLine(st, table, d.Buffer().Line(line), line)
	return read.cells
}

func (st *docState) placesOf(sh *sheet.Sheet) []int {
	if places, ok := st.places[sh]; ok {
		return places
	}
	places := make([]int, sh.Columns())
	for col := range places {
		places[col] = sh.ColumnPlaces(col)
	}
	if st.places == nil {
		st.places = map[*sheet.Sheet][]int{}
	}
	st.places[sh] = places
	return places
}

func (p *Plugin) inlineResult(st *docState, cell inlineCell) (plugin.InlineText, bool) {
	role := theme.TextMuted
	if cell.sheet.Value(cell.ref).IsError() {
		if awaitsInput(cell.sheet, cell.ref, map[sheet.Ref]bool{}) {
			return plugin.InlineText{Col: cell.span.end, Text: " " + p.arrow() + " —", Role: role}, true
		}
		role = theme.DiagError
	}
	shown := cell.sheet.ShownWith(cell.ref, st.placesOf(cell.sheet)[cell.ref.Col])
	return plugin.InlineText{Col: cell.span.end, Text: " " + p.arrow() + " " + strings.ReplaceAll(shown, `\|`, "|"), Role: role}, true
}

const maxInlinePaddedWidth = 68

func (p *Plugin) inlineWidths(d plugin.Document, st *docState, table int) []int {
	if widths, ok := st.widths[table]; ok {
		return widths
	}
	widths := make([]int, st.set.book.Sheet(table).Columns())
	span := st.spans[table]
	b := d.Buffer()
	if st.widths == nil {
		st.widths = map[int][]int{}
	}
	if !handAligned(b, span) {
		st.widths[table] = widths
		return widths
	}
	maxLine := 0
	for line := span.First; line < span.End && line < b.LineCount(); line++ {
		text := b.Line(line)
		maxLine = max(maxLine, draw.TextWidth(text))
		read, _ := readTableLine(st, table, text, line)
		for _, cell := range read.cells {
			if result, ok := p.inlineResult(st, cell); ok && cell.ref.Col < len(widths) {
				widths[cell.ref.Col] = max(widths[cell.ref.Col], draw.TextWidth(result.Text))
			}
		}
	}
	extra := 0
	for _, w := range widths {
		extra += w
	}
	if maxLine+extra > maxInlinePaddedWidth {
		clear(widths)
	}
	st.widths[table] = widths
	return widths
}

func handAligned(b *buffer.Buffer, span sheet.TableSpan) bool {
	var first []int
	for line := span.First; line < span.End && line < b.LineCount(); line++ {
		text := b.Line(line)
		var columns []int
		for _, at := range pipePositions(text) {
			columns = append(columns, draw.TextWidth(text[:at]))
		}
		if line == span.First {
			first = columns
		} else if !slices.Equal(first, columns) {
			return false
		}
	}
	return true
}

func (p *Plugin) decorate(d plugin.Document, line int) plugin.LineDecorations {
	var out plugin.LineDecorations
	if !d.Markdown().IsMarkdown() {
		return out
	}
	st, table := p.formulaTableAt(d, line)
	if st == nil {
		return out
	}
	read, ok := readTableLine(st, table, d.Buffer().Line(line), line)
	if !ok {
		return out
	}
	widths := p.inlineWidths(d, st, table)
	results := map[int]plugin.InlineText{}
	for _, cell := range read.cells {
		if result, ok := p.inlineResult(st, cell); ok {
			results[cell.ref.Col] = result
		}
	}
	sh := st.set.book.Sheet(table)
	for col, cell := range read.spans {
		result, has := results[col]
		pad := 0
		if col < len(widths) {
			pad = max(0, widths[col]-draw.TextWidth(result.Text))
		}
		switch {
		case pad == 0:
			if has {
				out.Inline = append(out.Inline, result)
			}
		case read.delimiter:
			out.Inline = append(out.Inline, plugin.InlineText{Col: min(cell.start+1, cell.end), Text: strings.Repeat("-", pad), Role: theme.MDTableDelimiter})
		case has:
			result.Text += strings.Repeat(" ", pad)
			out.Inline = append(out.Inline, result)
		case sh.Alignment(col) == sheet.AlignRight:
			out.Inline = append(out.Inline, plugin.InlineText{Col: cell.start, Text: strings.Repeat(" ", pad), Role: theme.TextMuted})
		default:
			out.Inline = append(out.Inline, plugin.InlineText{Col: cell.end, Text: strings.Repeat(" ", pad), Role: theme.TextMuted})
		}
	}
	return out
}

func (p *Plugin) hover(d plugin.Document, pos buffer.Pos) (plugin.Hover, bool) {
	for _, cell := range p.formulaCells(d, pos.Line) {
		if pos.Col < cell.span.start || pos.Col > cell.span.end {
			continue
		}
		code, message, failed := cellError(cell.sheet, cell.ref)
		if !failed {
			return plugin.Hover{}, false
		}
		return plugin.Hover{
			Range: buffer.Range{Start: buffer.Pos{Line: pos.Line, Col: cell.span.start}, End: buffer.Pos{Line: pos.Line, Col: cell.span.end}},
			Title: code + " in " + cell.ref.String(),
			Lines: []string{message},
		}, true
	}
	return plugin.Hover{}, false
}
