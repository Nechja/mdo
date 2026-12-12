package mathlines

import (
	"strconv"
	"strings"

	"mdoffice/internal/core/buffer"
	"mdoffice/internal/core/sheet"
	"mdoffice/internal/core/theme"
	"mdoffice/internal/icons"
	"mdoffice/internal/ui/draw"
)

const (
	minColumnWidth     = 3
	defaultMaxColumn   = 28
	maxManualColumn    = 80
	cellPadding        = 1
	barRow             = 0
	lettersRow         = 1
	frozenRow          = 2
	firstBodyRow       = 3
	minNameBoxWidth    = 8
	autoWidthSampleMax = 20000
)

type columnSlot struct {
	col  int
	x, w int
}

type tabSlot struct {
	table int
	x, w  int
}

type gridLayout struct {
	width, height int
	gutter        int
	bodyRows      int
	gridRight     int
	tabsRow       int
	slots         []columnSlot
	tabs          []tabSlot
	nameBox       draw.Rect
	formula       draw.Rect
	back          draw.Rect
	formulaTextX  int
	scrollbar     bool
}

type gridStyles struct {
	base, band, label, labelActive, header draw.Style
	separator, selected, ranged            draw.Style
	formula, failure, muted, warning       draw.Style
	bar, barMuted, button                  draw.Style
	tabBar, tabActive, tabInactive         draw.Style
	accents                                []draw.Color
}

func (g *gridView) styles(c draw.Canvas) gridStyles {
	th := c.Theme()
	base := c.StyleOn(theme.Text, theme.EditorBG)
	bandBG := c.Style(theme.CurrentLine).BG
	selection := c.Style(theme.Selection)
	st := gridStyles{
		base:        base,
		band:        base.WithBG(bandBG),
		label:       c.StyleOn(theme.LineNumber, theme.CurrentLine),
		labelActive: c.StyleOn(theme.LineNumberActive, theme.CurrentLine).With(draw.Bold),
		header:      c.StyleOn(theme.MDTableHeader, theme.CurrentLine).With(draw.Bold),
		separator:   base.WithFG(base.BG.Mix(c.StyleOn(theme.Border, theme.EditorBG).FG, 0.5)),
		selected:    selection.Over(base),
		ranged:      base.WithBG(base.BG.Mix(selection.BG, 0.35)),
		formula:     base.WithFG(base.FG.Mix(c.StyleOn(theme.MDMath, theme.EditorBG).FG, 0.55)).With(draw.Italic),
		failure:     c.Style(theme.DiagError).Over(base),
		warning:     c.Style(theme.DiagWarning).Over(base),
		muted:       c.StyleOn(theme.TextMuted, theme.EditorBG),
		bar:         c.Style(theme.Input),
		barMuted:    c.StyleOn(theme.TextMuted, theme.Input),
		button:      c.Style(theme.Button),
		tabBar:      c.Style(theme.TabBar),
		tabActive:   c.StyleOn(theme.TabActive, theme.TabBar),
		tabInactive: c.StyleOn(theme.TabInactive, theme.TabBar),
	}
	if c.Monochrome() {
		st.ranged.Underline = draw.UnderlineSingle
	}
	for i := 0; i < 6; i++ {
		st.accents = append(st.accents, draw.FromThemeColor(th.Accent(i)))
	}
	return st
}

func (s gridStyles) accent(i int) draw.Color { return s.accents[i%len(s.accents)] }

func (s gridStyles) traced(st draw.Style, accent draw.Color, line draw.Underline) draw.Style {
	st = s.tint(st, accent, 0.1)
	st.Underline, st.UL = line, accent
	return st
}

func (s gridStyles) tint(st draw.Style, accent draw.Color, amount float64) draw.Style {
	return s.onBG(st, st.BG.Mix(accent, amount), s.base.FG, s.selected.FG, s.base.BG)
}

func (s gridStyles) onBG(style draw.Style, bg draw.Color, fallbacks ...draw.Color) draw.Style {
	style = style.WithBG(bg)
	if !style.FG.Set || !bg.Set || theme.Contrast(style.FG.Color, bg.Color) >= 4.5 {
		return style
	}
	best, bestRatio := style.FG, theme.Contrast(style.FG.Color, bg.Color)
	for _, cand := range fallbacks {
		if !cand.Set {
			continue
		}
		if ratio := theme.Contrast(cand.Color, bg.Color); ratio >= 4.5 {
			return style.WithFG(cand)
		} else if ratio > bestRatio {
			best, bestRatio = cand, ratio
		}
	}
	if bestRatio < 4.5 {
		best = draw.FromThemeColor(best.Color.WithContrast(4.5, bg.Color))
	}
	return style.WithFG(best)
}

func (g *gridView) maxAutoWidth() int {
	if g.p.maxColumnWidth > 0 {
		return g.p.maxColumnWidth
	}
	return defaultMaxColumn
}

func (g *gridView) columnPlaces(col int) int {
	if g.decimals == nil {
		g.decimals = make([]int, g.sh.Columns())
		for c := range g.decimals {
			g.decimals[c] = min(g.sh.ColumnPlaces(c), g.p.maxDecimals)
		}
	}
	if col < len(g.decimals) {
		return g.decimals[col]
	}
	return 0
}

func (g *gridView) cellDisplay(ref sheet.Ref) string {
	return strings.ReplaceAll(g.sh.ShownWith(ref, g.columnPlaces(ref.Col)), `\|`, "|")
}

func (g *gridView) shown(ref sheet.Ref) string {
	if shownText(g.sh, ref) == "" {
		return ""
	}
	return g.cellDisplay(ref)
}

func (g *gridView) autoWidths() []int {
	if g.auto != nil {
		return g.auto
	}
	rows, columns := g.sh.Rows(), g.sh.Columns()
	g.auto = make([]int, columns)
	step := max(1, rows*columns/autoWidthSampleMax)
	limit := g.maxAutoWidth()
	for col := range g.auto {
		width := minColumnWidth
		for row := 0; row < rows && width < limit; row += step {
			width = max(width, draw.TextWidth(g.cellDisplay(sheet.Ref{Col: col, Row: row})))
		}
		g.auto[col] = min(width, limit)
	}
	return g.auto
}

func (g *gridView) columnWidth(col int) int {
	if width, ok := g.manual[col]; ok && width > 0 {
		return width
	}
	auto := g.autoWidths()
	if col < len(auto) {
		return auto[col]
	}
	return minColumnWidth
}

func (g *gridView) setColumnWidth(col, width int) {
	g.manual[col] = min(max(minColumnWidth, width), maxManualColumn)
}

func (g *gridView) resizeColumns(delta int) {
	sel := g.selection()
	for col := sel.col0; col <= sel.col1; col++ {
		g.setColumnWidth(col, g.columnWidth(col)+delta)
	}
}

func (g *gridView) autoFitColumns() {
	sel := g.selection()
	for col := sel.col0; col <= sel.col1; col++ {
		g.autoFit(col)
	}
}

func (g *gridView) autoFit(col int) {
	width := minColumnWidth
	for row := 0; row < g.sh.Rows(); row++ {
		width = max(width, draw.TextWidth(g.cellDisplay(sheet.Ref{Col: col, Row: row})))
	}
	g.setColumnWidth(col, width)
}

func (g *gridView) slotsFrom(left, gutter, right int) []columnSlot {
	var slots []columnSlot
	x := gutter
	for col := left; col < g.sh.Columns() && x < right; col++ {
		w := g.columnWidth(col) + 2*cellPadding
		if len(slots) == 0 {
			w = min(w, max(minColumnWidth, right-x-1))
		}
		slots = append(slots, columnSlot{col: col, x: x, w: w})
		x += w + 1
	}
	return slots
}

func fullyVisible(slots []columnSlot, col, right int) bool {
	for _, slot := range slots {
		if slot.col == col {
			return slot.x+slot.w <= right
		}
	}
	return false
}

func (g *gridView) revealedRef() sheet.Ref {
	if g.edit != nil && g.edit.point != nil {
		return g.edit.point.head
	}
	if g.drag.kind == dragFill {
		return g.drag.to
	}
	return g.cur
}

func (g *gridView) layout(c draw.Canvas) gridLayout {
	lay := gridLayout{width: c.Width(), height: c.Height()}
	lay.gutter = len(strconv.Itoa(g.sh.Rows())) + 2
	lay.tabsRow = lay.height - 1
	if lay.height < firstBodyRow+3 {
		lay.tabsRow = -1
	}
	lay.bodyRows = max(0, lay.height-firstBodyRow)
	if lay.tabsRow >= 0 {
		lay.bodyRows--
	}
	lay.scrollbar = g.sh.Rows()-1 > lay.bodyRows && lay.bodyRows > 0
	lay.gridRight = lay.width
	if lay.scrollbar {
		lay.gridRight--
	}
	target := g.revealedRef()
	if g.reveal {
		g.left = min(g.left, target.Col)
		g.top = min(g.top, max(1, target.Row))
		g.top = max(g.top, target.Row-lay.bodyRows+1)
	}
	g.top = min(max(1, g.top), max(1, g.sh.Rows()-max(1, lay.bodyRows)))
	g.left = min(max(0, g.left), g.sh.Columns()-1)
	lay.slots = g.slotsFrom(g.left, lay.gutter, lay.gridRight)
	for g.reveal && g.left < target.Col && !fullyVisible(lay.slots, target.Col, lay.gridRight) {
		g.left++
		lay.slots = g.slotsFrom(g.left, lay.gutter, lay.gridRight)
	}
	g.reveal = false
	return lay
}

func (lay gridLayout) slotOf(col int) (columnSlot, bool) {
	for _, slot := range lay.slots {
		if slot.col == col {
			return slot, true
		}
	}
	return columnSlot{}, false
}

func (g *gridView) rowY(row int) (int, bool) {
	if row == 0 {
		return frozenRow, true
	}
	y := firstBodyRow + row - g.top
	return y, row >= g.top && y < firstBodyRow+g.lay.bodyRows
}

type cellMarks struct {
	refs       []refToken
	precedents map[sheet.Ref]bool
	dependents map[sheet.Ref]bool
	cut        area
	cutting    bool
}

func (g *gridView) marks() cellMarks {
	var marks cellMarks
	if clip := g.pendingCut(); clip != nil && clip.table == g.table {
		marks.cut, marks.cutting = clip.source, true
	}
	if g.edit != nil {
		marks.refs = scanRefs(g.edit.value(), g.sh.Rows())
		return marks
	}
	if !g.trace {
		return marks
	}
	marks.precedents, marks.dependents = map[sheet.Ref]bool{}, map[sheet.Ref]bool{}
	for _, ref := range g.sh.Precedents(g.cur) {
		marks.precedents[ref] = true
	}
	for _, ref := range g.sh.Dependents(g.cur) {
		marks.dependents[ref] = true
	}
	return marks
}

func refColorIndex(refs []refToken, i int) int {
	for j := 0; j < i; j++ {
		if refs[j].area == refs[i].area && strings.EqualFold(refs[j].sheet, refs[i].sheet) {
			return refColorIndex(refs, j)
		}
	}
	distinct := 0
	for j := 0; j < i; j++ {
		if refColorIndex(refs, j) == distinct {
			distinct++
		}
	}
	return distinct
}

func (g *gridView) cellStyle(ref sheet.Ref, st gridStyles, marks cellMarks, sel area) draw.Style {
	style := st.base
	if ref.Row == 0 {
		style = st.header
	}
	switch {
	case g.sh.Value(ref).IsError() && g.sh.IsFormula(ref):
		style = st.onBG(st.failure, style.BG, st.base.FG, st.base.BG)
	case g.sh.IsFormula(ref) && ref.Row > 0:
		style = st.onBG(st.formula, style.BG, st.base.FG, st.base.BG)
		if g.flaggedShort(ref) {
			style = st.onBG(st.warning, style.BG, st.base.FG, st.base.BG)
		}
	}
	if marks.cutting && marks.cut.contains(ref) {
		style.Underline, style.UL = draw.UnderlineDashed, st.accent(0)
	}
	for i, token := range marks.refs {
		if g.refersHere(token) && token.area.contains(ref) {
			accent := st.accent(refColorIndex(marks.refs, i))
			style = st.tint(style, accent, 0.18)
			style.Underline, style.UL = draw.UnderlineSingle, accent
			return style
		}
	}
	if fill := g.drag.fill; g.drag.kind == dragFill && fill.contains(ref) && !g.drag.source.contains(ref) {
		style = st.onBG(style, st.ranged.BG, st.base.FG, st.selected.FG, st.base.BG)
		style.Underline, style.UL = draw.UnderlineDashed, st.selected.BG
		return style
	}
	switch {
	case g.edit == nil && ref == g.cur:
		return st.onBG(style, st.selected.BG, st.selected.FG, st.base.FG, st.base.BG)
	case g.edit == nil && !sel.single() && sel.contains(ref):
		style = st.onBG(style, st.ranged.BG, st.base.FG, st.selected.FG, st.base.BG)
		if st.ranged.Underline != draw.UnderlineNone {
			style.Underline = st.ranged.Underline
		}
		return style
	case marks.precedents[ref]:
		return st.traced(style, st.accent(1), draw.UnderlineDotted)
	case marks.dependents[ref]:
		return st.traced(style, st.accent(4), draw.UnderlineDashed)
	}
	return style
}

func (g *gridView) refersHere(token refToken) bool {
	if token.sheet == "" {
		return !g.away()
	}
	return strings.EqualFold(token.sheet, g.sh.Name())
}

func (g *gridView) alignmentOf(ref sheet.Ref) sheet.Alignment {
	if alignment := g.sh.Alignment(ref.Col); alignment != sheet.AlignNone {
		return alignment
	}
	if ref.Row > 0 && g.sh.Value(ref).Kind == sheet.KindNumber {
		return sheet.AlignRight
	}
	return sheet.AlignLeft
}

func drawAligned(c draw.Canvas, x, y, w int, text string, alignment sheet.Alignment, style draw.Style) {
	text = draw.Truncate(text, w, c.Icon(icons.Ellipsis))
	free := w - draw.TextWidth(text)
	switch alignment {
	case sheet.AlignRight:
		x += free
	case sheet.AlignCenter:
		x += free / 2
	}
	c.Text(x, y, text, style)
}

func (g *gridView) drawCell(c draw.Canvas, slot columnSlot, y int, ref sheet.Ref, style draw.Style) {
	c.Fill(draw.Rect{X: slot.x, Y: y, W: slot.w, H: 1}, style)
	drawAligned(c, slot.x+cellPadding, y, slot.w-2*cellPadding, g.shown(ref), g.alignmentOf(ref), style)
}

func (g *gridView) drawRow(c draw.Canvas, lay gridLayout, st gridStyles, marks cellMarks, sel area, row, y int) {
	label := st.label
	if row >= sel.row0 && row <= sel.row1 {
		label = st.labelActive
	}
	c.Fill(draw.Rect{Y: y, W: lay.gutter, H: 1}, label)
	c.TextRight(lay.gutter-1, y, strconv.Itoa(row+1), label)
	separator := st.separator
	if row == 0 {
		separator = separator.WithBG(st.band.BG)
		c.Fill(draw.Rect{X: lay.gutter, Y: y, W: lay.gridRight - lay.gutter, H: 1}, st.band)
	}
	grid := c.Sub(draw.Rect{W: lay.gridRight, H: lay.height})
	for _, slot := range lay.slots {
		ref := sheet.Ref{Col: slot.col, Row: row}
		g.drawCell(grid, slot, y, ref, g.cellStyle(ref, st, marks, sel))
		grid.Text(slot.x+slot.w, y, c.Icon(icons.Splitter), separator)
	}
}

func (g *gridView) drawLetters(c draw.Canvas, lay gridLayout, st gridStyles, sel area) {
	c.Fill(draw.Rect{Y: lettersRow, W: lay.width, H: 1}, st.band)
	grid := c.Sub(draw.Rect{W: lay.gridRight, H: lay.height})
	for _, slot := range lay.slots {
		label := st.label
		if slot.col >= sel.col0 && slot.col <= sel.col1 {
			label = st.labelActive
		}
		grid.TextCentered(draw.Rect{X: slot.x, Y: lettersRow, W: slot.w, H: 1}, sheet.ColumnName(slot.col), label)
		grid.Text(slot.x+slot.w, lettersRow, c.Icon(icons.Splitter), st.label)
	}
}

func (g *gridView) Draw(c draw.Canvas, focused bool) {
	if c.Width() < 4 || c.Height() < firstBodyRow {
		return
	}
	st := g.styles(c)
	if c.Width() != g.lay.width || c.Height() != g.lay.height {
		g.reveal, g.revealTab = true, true
	}
	lay := g.layout(c)
	g.lay = lay
	c.Clear(st.base)
	sel := g.selection()
	marks := g.marks()
	g.drawLetters(c, lay, st, sel)
	g.drawRow(c, lay, st, marks, sel, 0, frozenRow)
	for i := 0; i < lay.bodyRows && g.top+i < g.sh.Rows(); i++ {
		g.drawRow(c, lay, st, marks, sel, g.top+i, firstBodyRow+i)
	}
	if lay.scrollbar {
		bar := draw.Scrollbar{Total: g.sh.Rows() - 1, Visible: lay.bodyRows, Offset: g.top - 1}
		bar.Draw(c, draw.Rect{X: lay.width - 1, Y: firstBodyRow, W: 1, H: lay.bodyRows}, func(offset int) { g.top = offset + 1 })
	}
	g.drawHandle(c, st)
	g.drawTabs(c, &g.lay, st)
	g.drawBar(c, &g.lay, st, marks, focused)
	g.drawEditor(c, g.lay, st, marks, focused)
}

func (g *gridView) drawHandle(c draw.Canvas, st gridStyles) {
	x, y, ok := g.handlePosition()
	if !ok {
		return
	}
	c.Text(x, y, c.Icon(icons.Splitter), draw.Style{FG: st.base.BG, BG: c.Style(theme.BorderFocused).FG})
}

func (g *gridView) tabLabel(table int) string { return " " + g.set.label(table) + " " }

func (g *gridView) drawTabs(c draw.Canvas, lay *gridLayout, st gridStyles) {
	lay.tabs = lay.tabs[:0]
	if lay.tabsRow < 0 {
		return
	}
	y := lay.tabsRow
	c.Fill(draw.Rect{Y: y, W: lay.width, H: 1}, st.tabBar)
	indexes := g.set.indexes()
	active := 0
	for i, table := range indexes {
		if table == g.table {
			active = i
		}
	}
	g.tabScroll = min(max(0, g.tabScroll), len(indexes)-1)
	avail := lay.width - 4
	fits := func(from int) bool {
		used := 0
		for i := from; i <= active; i++ {
			used += draw.TextWidth(g.tabLabel(indexes[i])) + 1
		}
		return used <= avail
	}
	if g.revealTab {
		g.tabScroll = min(g.tabScroll, active)
		for g.tabScroll < active && !fits(g.tabScroll) {
			g.tabScroll++
		}
		g.revealTab = false
	}
	x := 1
	if g.tabScroll > 0 {
		c.Text(0, y, c.Icon(icons.ScrollLeft), st.tabInactive)
		x = 2
	}
	for i := g.tabScroll; i < len(indexes); i++ {
		label := g.tabLabel(indexes[i])
		w := draw.TextWidth(label)
		if x+w > lay.width-2 {
			c.Text(lay.width-1, y, c.Icon(icons.ScrollRight), st.tabInactive)
			break
		}
		style := st.tabInactive
		if indexes[i] == g.table {
			style = st.tabActive
		}
		c.Text(x, y, label, style)
		lay.tabs = append(lay.tabs, tabSlot{table: indexes[i], x: x, w: w})
		x += w + 1
	}
	if !g.intro {
		return
	}
	for _, hint := range gridIntroductions {
		if w := draw.TextWidth(hint); x+w+2 <= lay.width {
			c.Text(lay.width-w-1, y, hint, st.tabInactive.With(draw.Italic))
			return
		}
	}
}

func (g *gridView) backLabel(c draw.Canvas, width int) string {
	if width < 56 {
		return " " + c.Icon(icons.Write) + " "
	}
	return " " + c.Icon(icons.Write) + " Write "
}

func (g *gridView) barMessage() (string, bool) {
	if g.edit != nil {
		return g.signatureHint(), false
	}
	if g.notice != "" {
		return g.notice, true
	}
	_, message, failed := cellError(g.sh, g.cur)
	if t, short := g.shortTotalHere(); short && !failed {
		message = shortTotalText(t) + " · the cell menu extends it"
	}
	if message == "" && g.cur.Row == 0 && g.empty(g.cur) {
		message = "Type a heading for column " + sheet.ColumnName(g.cur.Col)
	}
	if table := g.unnamedSheetIn(g.cur); table >= 0 {
		message = g.unnamedSheetHint(table)
	}
	return message, failed
}

func (g *gridView) drawBar(c draw.Canvas, lay *gridLayout, st gridStyles, marks cellMarks, focused bool) {
	c.Fill(draw.Rect{Y: barRow, W: lay.width, H: 1}, st.bar)
	label := g.selectionLabel()
	if g.edit != nil {
		label = g.edit.ref.String()
		if name := g.set.book.Sheet(g.edit.home).Name(); g.away() && name != "" {
			label = name + "!" + label
		}
	}
	lay.nameBox = draw.Rect{X: 0, Y: barRow, W: min(max(minNameBoxWidth, draw.TextWidth(label)+2), lay.width/3), H: 1}
	if g.nameBox != nil {
		g.nameBox.Draw(c.Sub(draw.Rect{X: 1, Y: barRow, W: lay.nameBox.W - 1, H: 1}), focused)
	} else {
		c.TextTruncated(1, barRow, lay.nameBox.W-2, label, st.bar.With(draw.Bold))
	}
	back := g.backLabel(c, lay.width)
	lay.back = draw.Rect{X: lay.width - draw.TextWidth(back), Y: barRow, W: draw.TextWidth(back), H: 1}
	c.Text(lay.back.X, barRow, back, st.button)
	x := lay.nameBox.W
	x += c.Text(x, barRow, c.Icon(icons.Splitter), st.barMuted.WithFG(st.separator.FG)) + 1
	x += c.Text(x, barRow, "fx", st.barMuted.With(draw.Italic)) + 1
	lay.formula = draw.Rect{X: x, Y: barRow, W: max(0, lay.back.X-x-1), H: 1}
	lay.formulaTextX = x
	g.drawBarContent(c, *lay, st, marks, focused)
}

func (g *gridView) drawBarContent(c draw.Canvas, lay gridLayout, st gridStyles, marks cellMarks, focused bool) {
	area := c.Sub(lay.formula)
	width := area.Width()
	if width <= 0 {
		return
	}
	if g.finder != nil {
		g.drawFind(area, st, focused)
		return
	}
	message, failed := g.barMessage()
	messageStyle := st.barMuted
	if failed {
		messageStyle = c.Style(theme.DiagError).Over(st.bar)
		messageStyle.Underline = draw.UnderlineNone
	}
	text := editableText(g.sh, g.cur)
	if ed := g.edit; ed != nil {
		text = ed.value()
		caret := buffer.ColToCell(text, ed.caret(), 1)
		textWidth := width
		if room := width - draw.TextWidth(text) - 3; message != "" && room >= minHintWidth {
			shown := min(draw.TextWidth(message), room)
			textWidth = width - shown - 2
			area.TextTruncated(width-shown, 0, shown, message, messageStyle)
		}
		ed.barScroll = scrollFor(ed.barScroll, caret, draw.TextWidth(text), textWidth)
		drawFormulaText(area.Sub(draw.Rect{W: textWidth, H: 1}), text, ed.barScroll, marks.refs, st, st.bar)
		if focused && (ed.inBar || g.away()) && g.nameBox == nil {
			area.ShowCursor(caret-ed.barScroll, 0, draw.CursorBar)
		}
		return
	}
	used := area.TextTruncated(0, 0, width, text, st.bar)
	if message == "" {
		return
	}
	if used+2+draw.TextWidth(message) <= width {
		area.TextRight(width, 0, message, messageStyle)
		return
	}
	area.TextTruncated(used+2, 0, width-used-2, message, messageStyle)
}

const minHintWidth = 12

func scrollFor(scroll, caret, textWidth, width int) int {
	if caret < scroll {
		scroll = caret
	}
	if caret >= scroll+width {
		scroll = caret - width + 1
	}
	return min(max(0, scroll), max(0, textWidth+1-width))
}

func drawFormulaText(c draw.Canvas, text string, scroll int, refs []refToken, st gridStyles, base draw.Style) {
	c.Fill(c.Bounds(), base)
	x := -scroll
	buffer.EachCluster(text, func(start, end, cw int) bool {
		if x >= c.Width() {
			return false
		}
		if x >= 0 {
			style := base
			for i, token := range refs {
				if start >= token.start && start < token.end {
					style = base.WithFG(st.accent(refColorIndex(refs, i))).With(draw.Bold)
				}
			}
			c.TextMax(x, 0, cw, text[start:end], style)
		}
		x += cw
		return true
	})
}

func (g *gridView) editorRect(lay gridLayout) (draw.Rect, bool) {
	ed := g.edit
	slot, ok := lay.slotOf(ed.ref.Col)
	y, visible := g.rowY(ed.ref.Row)
	if !ok || !visible || g.away() {
		return draw.Rect{}, false
	}
	w := max(slot.w, draw.TextWidth(ed.value())+2)
	w = min(w, lay.gridRight-slot.x)
	return draw.Rect{X: slot.x, Y: y, W: w, H: 1}, w > 1
}

func (g *gridView) drawEditor(c draw.Canvas, lay gridLayout, st gridStyles, marks cellMarks, focused bool) {
	ed := g.edit
	if ed == nil {
		return
	}
	rect, ok := g.editorRect(lay)
	if !ok {
		return
	}
	field := st.bar
	field.Underline, field.UL = draw.UnderlineSingle, c.Style(theme.BorderFocused).FG
	c.Fill(rect, field)
	text := ed.value()
	caret := buffer.ColToCell(text, ed.caret(), 1)
	inner := draw.Rect{X: rect.X + cellPadding, Y: rect.Y, W: rect.W - cellPadding, H: 1}
	ed.scroll = scrollFor(ed.scroll, caret, draw.TextWidth(text), inner.W)
	drawFormulaText(c.Sub(inner), text, ed.scroll, marks.refs, st, field)
	if focused && !ed.inBar && g.nameBox == nil {
		c.ShowCursor(inner.X+caret-ed.scroll, inner.Y, draw.CursorBar)
	}
	g.drawNames(c, lay, rect)
}

func (g *gridView) drawNames(c draw.Canvas, lay gridLayout, cell draw.Rect) {
	ed := g.edit
	if !ed.namesShown() {
		return
	}
	below := lay.height - cell.Y - 1
	above := cell.Y - firstBodyRow + 1
	w, h := ed.names.Measure(lay.width, max(below, above))
	y := cell.Y + 1
	if h > below && above > below {
		h = min(h, above)
		y = cell.Y - h
	} else {
		h = min(h, below)
	}
	if h < 3 {
		return
	}
	x := min(cell.X, max(0, lay.width-w))
	ed.names.Draw(c.Sub(draw.Rect{X: x, Y: y, W: w, H: h}))
}
