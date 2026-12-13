package mathlines

import (
	"fmt"
	"strings"

	"mdoffice/internal/core/buffer"
	"mdoffice/internal/core/sheet"
	"mdoffice/internal/core/theme"
	"mdoffice/internal/plugin"
	"mdoffice/internal/ui/draw"
	"mdoffice/internal/ui/widget"
)

type clipState struct {
	tsv    string
	raw    [][]string
	source area
	table  int
	cut    bool
	values bool
}

type sheetPlace struct {
	cur, anchor sheet.Ref
	top, left   int
	manual      map[int]int
}

type gridView struct {
	places   map[int]sheetPlace
	decimals []int

	p   *Plugin
	doc plugin.Document

	set        *tableSet
	table      int
	sh         *sheet.Sheet
	anchorLine int
	expectLine int

	cur, anchor sheet.Ref
	top, left   int
	reveal      bool
	manual      map[int]int
	auto        []int
	widthUndo   []widthStep
	widthRedo   []widthStep

	grown  grownRow
	filled filledCells

	edit    *cellEditor
	nameBox *widget.Input
	notice  string
	finder  *gridFind
	spare   *spareRow
	trace   bool
	clip    *clipState

	lay       gridLayout
	drag      dragState
	armed     *area
	tabStart  int
	tabScroll int
	revealTab bool

	stats      selectionStats
	statsArea  area
	statsValid bool
}

func (p *Plugin) openGrid(d plugin.Document, line int) plugin.DocumentView {
	set := p.tables(d)
	table := set.addressableAt(line)
	if table < 0 {
		indexes := set.indexes()
		if len(indexes) == 0 {
			return nil
		}
		table = nearestTable(set, indexes, line)
	}
	g := &gridView{p: p, doc: d, expectLine: -1, manual: map[int]int{}, places: map[int]sheetPlace{}, tabStart: -1, top: 1, trace: p.traceByDefault}
	g.adopt(set, table)
	g.cur = g.cellUnderCursor(line)
	if p.startAtData {
		g.cur = g.clampRef(sheet.Ref{Row: 1})
	}
	if p.startAt != nil {
		g.cur = g.clampRef(*p.startAt)
	}
	g.anchor = g.cur
	g.reveal, g.revealTab = true, true
	if h, ok := p.h.(interface{ DismissHints() }); ok {
		h.DismissHints()
	}
	p.grids[d.ID()] = g
	p.rememberGrid(d, g.anchorLine)
	return g
}

func nearestTable(set *tableSet, indexes []int, line int) int {
	best := indexes[0]
	for _, i := range indexes {
		if set.book.Span(i).First <= line {
			best = i
		}
	}
	return best
}

func (g *gridView) cellUnderCursor(line int) sheet.Ref {
	span := g.span()
	fallback := sheet.Ref{Row: min(1, g.sh.Rows()-1)}
	cursor := g.doc.Buffer().Cursor()
	if cursor.Line != line {
		return fallback
	}
	row, ok := sheetRowOfLine(span, line)
	if !ok {
		return fallback
	}
	text := g.doc.Buffer().Line(line)
	col := columnAtByte(text, prefixLength(g.sh, row, text), cursor.Col)
	return g.clampRef(sheet.Ref{Col: col, Row: row})
}

func (g *gridView) adopt(set *tableSet, table int) {
	g.set, g.table = set, table
	g.sh = set.book.Sheet(table)
	g.anchorLine = set.book.Span(table).First
	g.auto, g.decimals = nil, nil
	g.statsValid = false
	g.cur, g.anchor = g.clampRef(g.cur), g.clampRef(g.anchor)
	g.top = min(max(1, g.top), max(1, g.sh.Rows()-1))
	g.left = min(max(0, g.left), g.sh.Columns()-1)
	if g.edit != nil && (g.edit.home != table || !g.sh.Contains(g.edit.ref)) {
		g.edit = nil
	}
}

func (g *gridView) span() sheet.TableSpan { return g.set.book.Span(g.table) }

func (g *gridView) clampRef(ref sheet.Ref) sheet.Ref {
	return sheet.Ref{Col: min(max(0, ref.Col), g.sh.Columns()-1), Row: min(max(0, ref.Row), g.sh.Rows()-1)}
}

func (g *gridView) selection() area { return areaOf(g.anchor, g.cur) }

func (g *gridView) selectionLabel() string {
	if sel := g.selection(); !sel.single() {
		return sel.text()
	}
	return g.cur.String()
}

func (g *gridView) sameTableAfterReload(set *tableSet) int {
	if name := g.sh.Name(); name != "" {
		for _, i := range set.indexes() {
			if strings.EqualFold(set.book.Sheet(i).Name(), name) {
				return i
			}
		}
	}
	if set.book.Tables() == g.set.book.Tables() && g.table < len(set.addressable) && set.addressable[g.table] {
		return g.table
	}
	return -1
}

func (g *gridView) reload(line int) bool {
	set := g.p.tables(g.doc)
	table := set.addressableAt(line)
	if table < 0 {
		table = g.sameTableAfterReload(set)
	}
	if table < 0 {
		return false
	}
	if set.book.Tables() != g.set.book.Tables() {
		g.places = map[int]sheetPlace{}
	}
	if g.edit != nil && !g.away() {
		g.edit.home = table
	}
	g.adopt(set, table)
	return true
}

func (g *gridView) DocumentChanged(change buffer.Change) {
	line := g.anchorLine
	switch {
	case g.expectLine >= 0:
		line = g.expectLine
	case change.OldLastLine < line:
		line += change.NewLastLine - change.OldLastLine
	}
	ours := g.expectLine >= 0
	if g.reload(line) {
		if !ours {
			g.dropOverwrittenEdit()
			g.p.noticeShortTotals(g.doc, g.set)
		}
		return
	}
	g.edit = nil
	g.p.h.Toast(plugin.ToastWarn, "The table is gone, back to Write")
	g.p.h.CloseView(g.doc)
}

func (g *gridView) dropOverwrittenEdit() {
	ed := g.edit
	if ed == nil || ed.home >= g.set.book.Tables() {
		return
	}
	home := g.set.book.Sheet(ed.home)
	if home.Contains(ed.ref) && editableText(home, ed.ref) == ed.original {
		return
	}
	g.cancelEdit()
	g.p.h.Toast(plugin.ToastWarn, ed.ref.String()+" changed while being edited, edit cancelled")
}

func (g *gridView) Close() {
	g.dropUnusedGrowth(true)
	if g.p.grids[g.doc.ID()] == g {
		delete(g.p.grids, g.doc.ID())
	}
	g.p.leftGrid(g.doc)
	span := g.span()
	line := lineOfSheetRow(span, g.cur.Row)
	b := g.doc.Buffer()
	if line >= b.LineCount() {
		return
	}
	col := 0
	if spans := rowCellSpans(b.Line(line), prefixLength(g.sh, g.cur.Row, b.Line(line))); g.cur.Col < len(spans) {
		col = spans[g.cur.Col].start
	}
	b.MoveTo(b.Clamp(buffer.Pos{Line: line, Col: col}), false)
}

func (g *gridView) report(action string, err error) bool {
	if err != nil {
		g.p.h.Toast(plugin.ToastError, action+": "+err.Error())
		return false
	}
	return true
}

func (g *gridView) tableEdits() []buffer.Edit {
	b := g.doc.Buffer()
	var edits []buffer.Edit
	for table := 0; table < g.set.book.Tables(); table++ {
		span := g.set.book.Span(table)
		lines := g.set.book.Sheet(table).Lines()
		if sameLines(b, span, lines) {
			continue
		}
		edits = append(edits, buffer.Edit{
			Range: buffer.Range{Start: buffer.Pos{Line: span.First}, End: buffer.Pos{Line: span.End - 1, Col: len(b.Line(span.End - 1))}},
			Text:  strings.Join(lines, "\n"),
		})
	}
	return edits
}

func (g *gridView) write(action string) {
	edits := g.tableEdits()
	if len(edits) == 0 {
		g.adopt(g.p.tables(g.doc), g.table)
		return
	}
	g.expectLine = g.span().First
	err := g.p.applyOwn(g.doc, edits)
	g.expectLine = -1
	g.report(action, err)
}

func sameLines(b *buffer.Buffer, span sheet.TableSpan, lines []string) bool {
	if span.End-span.First != len(lines) {
		return false
	}
	for i, line := range lines {
		if b.Line(span.First+i) != line {
			return false
		}
	}
	return true
}

func (g *gridView) moveTo(ref sheet.Ref, extend bool) {
	g.cur = g.clampRef(ref)
	if !extend {
		g.anchor = g.cur
	}
	g.reveal = true
	g.statsValid = false
}

func (g *gridView) selectArea(a area) {
	a = a.clamp(g.sh.Columns(), g.sh.Rows())
	g.cur, g.anchor = a.first(), a.last()
	g.reveal = true
	g.statsValid = false
}

func (g *gridView) move(dCol, dRow int, extend bool) {
	g.moveTo(sheet.Ref{Col: g.cur.Col + dCol, Row: g.cur.Row + dRow}, extend)
}

func (g *gridView) empty(ref sheet.Ref) bool { return g.sh.Text(ref) == "" }

func (g *gridView) dataEdge(dCol, dRow int) sheet.Ref {
	ref := g.cur
	next := func(r sheet.Ref) sheet.Ref { return sheet.Ref{Col: r.Col + dCol, Row: r.Row + dRow} }
	if !g.sh.Contains(next(ref)) {
		return ref
	}
	if g.empty(ref) || g.empty(next(ref)) {
		ref = next(ref)
		for g.sh.Contains(next(ref)) && g.empty(ref) {
			ref = next(ref)
		}
		return ref
	}
	for g.sh.Contains(next(ref)) && !g.empty(next(ref)) {
		ref = next(ref)
	}
	return ref
}

func (g *gridView) pageRows() int { return max(1, g.lay.bodyRows-1) }

func (g *gridView) selectionStats() selectionStats {
	sel := g.selection()
	if !g.statsValid || g.statsArea != sel {
		g.stats, g.statsArea, g.statsValid = statsOf(g.sh, sel), sel, true
	}
	return g.stats
}

func (g *gridView) statsText() string { return g.statsWith(false) }

func (g *gridView) statsFit(width int) string {
	for _, text := range []string{g.statsWith(true), g.statsSum()} {
		if draw.TextWidth(text) <= width {
			return text
		}
	}
	return ""
}

func (g *gridView) statsSum() string {
	if g.selection().single() {
		return ""
	}
	stats := g.selectionStats()
	if stats.numbers == 0 {
		return ""
	}
	return "SUM " + g.sh.Localized(formatNumber(stats.sum, g.p.maxDecimals))
}

func (g *gridView) statsWith(compact bool) string {
	if g.selection().single() {
		return ""
	}
	stats := g.selectionStats()
	if stats.numbers == 0 {
		if stats.count == 0 {
			return ""
		}
		if compact {
			return fmt.Sprintf("N %d", stats.count)
		}
		return fmt.Sprintf("COUNT %d", stats.count)
	}
	decimals := g.p.maxDecimals
	sum := g.sh.Localized(formatNumber(stats.sum, decimals))
	average := g.sh.Localized(formatNumber(stats.sum/float64(stats.numbers), decimals))
	if !compact {
		return fmt.Sprintf("SUM %s  AVERAGE %s  COUNT %d", sum, average, stats.count)
	}
	return fmt.Sprintf("SUM %s AVG %s N %d", sum, average, stats.count)
}

func (g *gridView) cellText() string {
	if g.selection().single() {
		return "Cell " + g.cur.String()
	}
	return "Range " + g.selection().text()
}

func (g *gridView) sizeText() string {
	return fmt.Sprintf("%d rows %s %d columns", g.sh.Rows(), g.p.times(), g.sh.Columns())
}

func (g *gridView) hintText() string {
	if g.edit != nil {
		return "Enter save · Esc cancel · F3 functions"
	}
	return "Enter edit · = formula · F3 functions · Esc Write"
}

func (g *gridView) hintFit(width int) string {
	options := []string{"F2 edit · F3 functions · Esc Write", "Esc Write"}
	if g.edit != nil {
		options = []string{"Enter save · Esc cancel", "Esc cancel"}
	}
	for _, text := range options {
		if draw.TextWidth(text) <= width {
			return text
		}
	}
	return ""
}

func (g *gridView) StatusSegments() []plugin.StatusSegment {
	return []plugin.StatusSegment{
		{
			ID: viewID + ".cell", Side: plugin.SideLeft, Priority: plugin.StatusPriorityViewPrimary, Role: theme.StatusAccent, HasRole: true,
			Text:    g.cellText,
			OnClick: g.focusNameBox,
		},
		{
			ID: viewID + ".hint", Side: plugin.SideLeft, Priority: plugin.StatusPriorityInactiveFeature,
			Text: g.hintText, Fit: g.hintFit,
		},
		{
			ID: viewID + ".stats", Side: plugin.SideRight, Priority: plugin.StatusPrioritySelection,
			Text: g.statsText, Fit: g.statsFit,
		},
		{
			ID: viewID + ".size", Side: plugin.SideRight, Priority: plugin.StatusPriorityLinks,
			Text: g.sizeText,
		},
	}
}

var pastedBreaks = strings.NewReplacer("\r\n", "<br>", "\n", "<br>", "\r", "<br>", "\t", " ")

func singleLine(text string) string {
	return pastedBreaks.Replace(strings.TrimRight(text, "\r\n"))
}

func (g *gridView) HandlePaste(text string) bool {
	switch {
	case g.nameBox != nil:
		return g.nameBox.HandlePaste(text)
	case g.finder != nil:
		handled := g.finder.input.HandlePaste(singleLine(text))
		g.p.lastFind = g.finder.input.Value()
		g.findHits()
		g.findStep(0)
		return handled
	case g.edit != nil:
		g.edit.point = nil
		handled := g.edit.input.HandlePaste(singleLine(text))
		g.refreshNames()
		return handled
	}
	g.pasteText(text)
	return true
}

var _ plugin.DocumentView = (*gridView)(nil)
var _ plugin.Paster = (*gridView)(nil)
var _ plugin.Closer = (*gridView)(nil)
var _ plugin.StatusProvider = (*gridView)(nil)
var _ plugin.MenuProvider = (*gridView)(nil)

func (g *gridView) HasPendingEdit() bool { return g.edit != nil }

func (g *gridView) CommitPendingEdit() bool {
	if g.edit == nil {
		return true
	}
	g.commitEdit()
	g.reveal = true
	return g.edit == nil
}
