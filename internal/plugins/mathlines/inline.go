package mathlines

import (
	"sort"
	"strings"
	"time"

	"mdoffice/internal/core/buffer"
	"mdoffice/internal/core/sheet"
	"mdoffice/internal/core/theme"
	"mdoffice/internal/icons"
	"mdoffice/internal/plugin"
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
}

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
	}
}

func (p *Plugin) documentChanged(d plugin.Document, change buffer.Change) {
	st := p.states[d.ID()]
	if !p.inline {
		return
	}
	if d.Buffer().LineCount() <= instantDocLines && (st == nil || st.cells <= instantCells) {
		delete(p.dirty, d.ID())
		p.states[d.ID()] = newDocState(p.tables(d), d.Buffer().Version())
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
	lines := documentLines(d)
	version := d.Buffer().Version()
	id := d.ID()
	decimals := p.maxDecimals
	tab := sheet.WithTabWidth(d.Buffer().Options().TabWidth)
	plugin.Async(p.h, func() (*docState, error) {
		return newDocState(parseTables(lines, decimals, tab), version), nil
	}, func(st *docState, _ error) {
		if d.Buffer().Version() == version {
			p.states[id] = st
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

func (p *Plugin) formulaCells(d plugin.Document, line int) []inlineCell {
	st := p.states[d.ID()]
	if st == nil || !p.inline || st.stale {
		return nil
	}
	table := st.tableAt(line)
	if table < 0 || !st.formulas[table] {
		return nil
	}
	row, ok := sheetRowOfLine(st.spans[table], line)
	if !ok {
		return nil
	}
	sh := st.set.book.Sheet(table)
	text := d.Buffer().Line(line)
	if !strings.Contains(text, "=") {
		return nil
	}
	var cells []inlineCell
	for col, span := range rowCellSpans(text, prefixLength(sh, row, text)) {
		ref := sheet.Ref{Col: col, Row: row}
		if sh.IsFormula(ref) && text[span.start:span.end] == sh.Text(ref) {
			cells = append(cells, inlineCell{span: span, ref: ref, sheet: sh})
		}
	}
	return cells
}

func (p *Plugin) decorate(d plugin.Document, line int) plugin.LineDecorations {
	var out plugin.LineDecorations
	if !d.Markdown().IsMarkdown() {
		return out
	}
	for _, cell := range p.formulaCells(d, line) {
		role := theme.TextMuted
		if cell.sheet.Value(cell.ref).IsError() {
			role = theme.DiagError
		}
		out.Inline = append(out.Inline, plugin.InlineText{
			Col: cell.span.end, Text: " " + p.arrow() + " " + displayText(cell.sheet, cell.ref), Role: role,
		})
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
