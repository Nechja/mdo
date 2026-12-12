package editor

import (
	"slices"
	"sort"
	"strconv"
	"strings"

	"mdoffice/internal/core/buffer"
	"mdoffice/internal/core/layout"
	"mdoffice/internal/core/markdown"
	"mdoffice/internal/core/theme"
	"mdoffice/internal/icons"
	"mdoffice/internal/plugin"
	"mdoffice/internal/ui/draw"
)

const (
	replacement     = "�"
	annotationGap   = 2
	gutterMarkWidth = 1
)

func (e *Editor) Draw(c draw.Canvas, focused bool) {
	clear(e.decos)
	e.noteHits = e.noteHits[:0]
	e.refreshFolds()
	e.unfoldAround(e.buf.Cursor().Line)
	e.discoverBlocks(c.Height())
	e.attach(c)
	e.keepFollowing()
	e.noteMarkColumn()
	p := e.newPainter(c)
	c.Fill(c.Bounds(), p.base)
	if e.width == 0 || e.height == 0 {
		return
	}
	shown := p.drawLines()
	p.drawSticky()
	p.drawScrollbar(shown)
	p.registerZones()
	x, y, ok := e.cellOf(e.buf.Cursor())
	e.cursorInView = ok
	e.drawnPos = e.buf.Cursor()
	e.drawnCursor = screenCell{x: e.originX + p.m.textX + x, y: e.originY + y, ok: ok}
	if ok && focused {
		c.ShowCursor(p.m.textX+x, y, e.cfg.CursorShape)
	}
}

func (e *Editor) attach(c draw.Canvas) {
	w, h := c.Size()
	resized := e.width != w || e.height != h
	origin := c.ScreenRect()
	e.originX, e.originY, e.width, e.height = origin.X, origin.Y, w, h
	if !e.sized() {
		return
	}
	switch {
	case e.pending.active:
		e.resolvePendingReveal()
	case resized && e.cursorInView:
		e.reveal(e.buf.Cursor(), false)
	}
	e.clampScroll()
}

type painter struct {
	e       *Editor
	c       draw.Canvas
	text    draw.Canvas
	m       metrics
	pal     palette
	base    draw.Style
	textFG  draw.Color
	current draw.Color
	selFG   draw.Color
	selBG   draw.Color
	blank   draw.Color
	sel     buffer.Range
	cursor  buffer.Pos
}

func (e *Editor) newPainter(c draw.Canvas) *painter {
	m := e.metrics()
	pal := palette{c.Theme()}
	sel := pal.role(theme.Selection)
	return &painter{
		e:       e,
		c:       c,
		text:    c.Sub(draw.Rect{X: m.textX, W: m.textW, H: m.h}),
		m:       m,
		pal:     pal,
		base:    draw.FromTheme(c.Theme().On(theme.Text, theme.EditorBG)),
		textFG:  pal.role(theme.Text).FG,
		current: pal.role(theme.CurrentLine).BG,
		selFG:   sel.FG,
		selBG:   sel.BG,
		blank:   pal.role(theme.Whitespace).FG,
		sel:     e.buf.Selection().Range(),
		cursor:  e.buf.Cursor(),
	}
}

func (e *Editor) keepFollowing() {
	f := e.follow
	e.follow = pendingReveal{}
	if !e.sized() {
		return
	}
	target, center := e.drawnPos, false
	switch {
	case f.active:
		target, center = f.pos, f.center
	case !e.cursorInView || e.scrolled || e.buf.Cursor() != e.drawnPos:
		return
	}
	for range 2 {
		if !f.active && e.rowShown(target) {
			return
		}
		known := e.hasBlocks
		e.place(target, center)
		e.discoverBlocks(e.metrics().h)
		if e.hasBlocks == known {
			return
		}
	}
}

func (e *Editor) rowShown(pos buffer.Pos) bool {
	e.clampScroll()
	pos = e.buf.Clamp(pos)
	if e.isHidden(pos.Line) {
		return false
	}
	target, _ := e.rowOf(pos)
	_, ok := e.rowDistance(e.topRef(), target, e.metrics().h-1)
	return ok
}

func (e *Editor) discoverAbove(line int) {
	if e.hasBlocks || e.hooks.Decorate == nil {
		return
	}
	for l := max(line-e.metrics().h, 0); l < e.buf.LineCount() && l <= line && !e.hasBlocks; l++ {
		e.decorate(l)
	}
}

func (e *Editor) discoverBlocks(h int) {
	if e.hasBlocks || e.hooks.Decorate == nil {
		return
	}
	for line, n := max(e.top, 0), 0; line >= 0 && line < e.buf.LineCount() && n < h; line, n = e.nextVisible(line), n+1 {
		e.decorate(line)
	}
}

func (p *painter) drawLines() (shownLines int) {
	y := 0
	row := p.e.topRow
	for line := p.e.top; line >= 0 && line < p.e.buf.LineCount() && y < p.m.h; line = p.e.nextVisible(line) {
		y += p.drawLine(y, line, row)
		row = 0
		shownLines++
	}
	return shownLines
}

func (p *painter) drawLine(y, line, firstRow int) (rows int) {
	dec := p.e.decorate(line)
	lp := p.linePaint(line, dec)
	if firstRow == 0 {
		p.drawGutter(y, line, dec.Gutter)
	}
	notes := dec.EndOfLine
	if p.e.Collapsed(line) {
		span, _ := p.e.hiddenSpan(line + 1)
		notes = append(slices.Clone(notes), plugin.Annotation{Text: p.c.Icon(icons.Ellipsis) + " " + strconv.Itoa(span.to-span.from+1) + " lines", Role: theme.TextMuted})
	}
	count := lp.view.layout.RowCount()
	for row := firstRow; row < count && y+rows < p.m.h; row++ {
		endX := p.drawRow(y+rows, lp, row)
		if row == count-1 {
			p.drawLineEnd(endX-p.e.left, y+rows, lp, notes)
		}
		if row == 0 && p.e.cfg.IndentGuides {
			p.drawIndentGuides(y+rows, line)
		}
		rows++
	}
	if p.e.hasBlocks {
		rows += p.drawBlocks(y+rows, max(firstRow-count, 0), dec.Blocks)
	}
	return max(rows, 1)
}

func (p *painter) drawBlocks(y, skip int, blocks []plugin.Block) (rows int) {
	for _, b := range blocks {
		h := p.e.blockHeight(b)
		if skip >= h {
			skip -= h
			continue
		}
		shown := min(h-skip, p.m.h-(y+rows))
		if shown <= 0 {
			break
		}
		area := draw.Rect{Y: y + rows, W: p.m.textW, H: shown}
		p.text.Fill(area, p.base)
		if b.Draw != nil {
			b.Draw(p.text.Sub(area), skip)
		}
		rows += shown
		skip = 0
	}
	return rows
}

type linePaint struct {
	p        *painter
	view     *lineView
	spans    []markdown.Span
	info     markdown.Info
	gap      draw.Style
	ambient  draw.Style
	current  bool
	deco     []plugin.SpanDecoration
	selFrom  int
	selTo    int
	lastSpan int
	lastSt   draw.Style
}

func (p *painter) linePaint(line int, dec plugin.LineDecorations) *linePaint {
	lp := &linePaint{p: p, view: p.e.viewWith(line, dec.Inline), deco: byPriority(dec.Spans), lastSpan: -1}
	if p.e.md != nil {
		lp.spans, lp.info = p.e.md.Line(line), p.e.md.Info(line)
	}
	lp.gap = SpanStyle(p.pal.th, markdown.Span{}, lp.info, p.base)
	lp.ambient = lp.gap
	if p.e.cfg.HighlightCurrentLine && p.sel.Empty() && line == p.cursor.Line && p.current.Set {
		lp.current = true
		lp.ambient.BG = p.current
	}
	lp.selFrom, lp.selTo = p.selectedColumns(line, len(lp.view.text))
	return lp
}

func byPriority(spans []plugin.SpanDecoration) []plugin.SpanDecoration {
	byRank := func(a, b plugin.SpanDecoration) int { return a.Priority - b.Priority }
	if slices.IsSortedFunc(spans, byRank) {
		return spans
	}
	sorted := slices.Clone(spans)
	slices.SortStableFunc(sorted, byRank)
	return sorted
}

func (p *painter) selectedColumns(line, length int) (from, to int) {
	if p.sel.Empty() || line < p.sel.Start.Line || line > p.sel.End.Line {
		return 0, 0
	}
	from, to = 0, length+1
	if line == p.sel.Start.Line {
		from = p.sel.Start.Col
	}
	if line == p.sel.End.Line {
		to = p.sel.End.Col
	}
	return from, to
}

func (lp *linePaint) selected(col int) bool { return col >= lp.selFrom && col < lp.selTo }

func (lp *linePaint) syntax(col int) draw.Style {
	i := sort.Search(len(lp.spans), func(i int) bool { return lp.spans[i].End > col })
	if i == len(lp.spans) || lp.spans[i].Start > col {
		return lp.gap
	}
	if i != lp.lastSpan {
		lp.lastSpan = i
		lp.lastSt = SpanStyle(lp.p.pal.th, lp.spans[i], lp.info, lp.p.base)
	}
	return lp.lastSt
}

func (lp *linePaint) decorated(col int, st draw.Style) draw.Style {
	for i := range lp.deco {
		d := &lp.deco[i]
		if col < d.Start || col >= d.End {
			continue
		}
		layer := lp.p.pal.role(d.Role)
		if d.Style != nil {
			layer = *d.Style
		}
		origFG := layer.FG
		if d.KeepForeground && layer.BG.Set && readableOn(st.FG, layer.BG) {
			layer.FG = draw.Color{}
		}
		st = layer.Over(st)
		if layer.BG.Set && !readableOn(st.FG, st.BG) {
			st.FG = lp.p.contrastFG(st.BG, origFG)
		}
	}
	return st
}

const readableContrast = 4.5

func readableOn(fg, bg draw.Color) bool {
	return fg.Set && theme.Contrast(theme.RGB(fg.R, fg.G, fg.B), theme.RGB(bg.R, bg.G, bg.B)) >= readableContrast
}

func (p *painter) contrastFG(bg, preferred draw.Color) draw.Color {
	candidates := [5]draw.Color{
		preferred,
		p.textFG,
		p.base.BG,
		draw.RGB(255, 255, 255),
		draw.RGB(0, 0, 0),
	}
	best, bestRatio := draw.Color{}, -1.0
	for _, fg := range candidates {
		if !fg.Set {
			continue
		}
		ratio := theme.Contrast(theme.RGB(fg.R, fg.G, fg.B), theme.RGB(bg.R, bg.G, bg.B))
		if ratio >= readableContrast {
			return fg
		}
		if ratio > bestRatio {
			best, bestRatio = fg, ratio
		}
	}
	return best
}

func (lp *linePaint) cellStyle(col int, virtual *insert) draw.Style {
	var st draw.Style
	if virtual != nil {
		st = lp.p.pal.over(virtual.role, lp.gap)
	} else {
		st = lp.decorated(col, lp.syntax(col))
	}
	return lp.overlay(st, lp.selected(col))
}

func (lp *linePaint) overlay(st draw.Style, selected bool) draw.Style {
	if lp.current && st.BG == lp.gap.BG {
		st.BG = lp.p.current
		if !readableOn(st.FG, st.BG) {
			st.FG = lp.p.contrastFG(st.BG, draw.Color{})
		}
	}
	if selected && lp.p.selBG.Set {
		st.BG = lp.p.selBG
		if !readableOn(st.FG, st.BG) {
			st.FG = lp.p.contrastFG(st.BG, lp.p.selFG)
		}
	}
	return st
}

func (p *painter) drawRow(y int, lp *linePaint, row int) (endX int) {
	p.text.Fill(draw.Rect{Y: y, W: p.m.textW, H: 1}, lp.ambient)
	endX = lp.view.layout.Row(row).Indent
	for _, cell := range lp.view.layout.Cells(row) {
		endX = cell.X + cell.Width
		x := cell.X - p.e.left
		if x >= p.m.textW {
			continue
		}
		if x+cell.Width > 0 {
			p.drawCell(x, y, lp, cell)
		}
	}
	return endX
}

func (p *painter) drawCell(x, y int, lp *linePaint, cell layout.Cell) {
	col, virtual := lp.view.bufferCol(cell.Col)
	st := lp.cellStyle(col, virtual)
	source := lp.view.display[cell.Col:cell.End]
	switch {
	case source == "\t":
		p.drawTab(x, y, cell.Width, st)
	case source == " " && virtual == nil && p.e.cfg.ShowWhitespace:
		p.text.Set(x, y, p.text.Icon(icons.MiddleDot), 1, p.faded(st))
	case cell.Width > 2 || strings.HasPrefix(cell.Text, replacement):
		for i := 0; i < cell.Width; i++ {
			p.text.Set(x+i, y, replacement, 1, st)
		}
	case x < 0:
		p.text.Fill(draw.Rect{Y: y, W: x + cell.Width, H: 1}, st)
	default:
		p.text.Set(x, y, cell.Text, cell.Width, st)
	}
}

func (p *painter) faded(st draw.Style) draw.Style {
	if p.blank.Set {
		st.FG = p.blank
	}
	return st
}

func (p *painter) drawTab(x, y, width int, st draw.Style) {
	p.text.Fill(draw.Rect{X: x, Y: y, W: width, H: 1}, st)
	if p.e.cfg.ShowWhitespace {
		p.text.Set(x, y, p.text.Icon(icons.VisibleTab), 1, p.faded(st))
	}
}

func (p *painter) drawLineEnd(x, y int, lp *linePaint, notes []plugin.Annotation) {
	if lp.selected(len(lp.view.text)) {
		p.text.Set(x, y, " ", 1, lp.overlay(lp.gap, true))
	}
	for _, note := range notes {
		if !note.Joined {
			x += annotationGap
		}
		st := p.pal.over(note.Role, lp.ambient)
		if note.Style != nil {
			st = note.Style.Over(lp.ambient)
		}
		w := p.text.Text(x, y, virtualText(note.Text), st)
		if note.Tag != nil {
			p.e.noteHits = append(p.e.noteHits, noteHit{y: y, from: x, to: x + w, tag: note.Tag})
		}
		x += w
	}
}

func (p *painter) drawGutter(y, line int, marks []plugin.GutterMark) {
	if p.m.gutterW == 0 {
		return
	}
	gutter := p.c.Sub(draw.Rect{W: p.m.gutterW, H: p.m.h})
	if glyph, st, ok := p.gutterMark(marks); ok {
		if gutter.Monochrome() {
			glyph = monoGutterGlyph(marks, glyph)
		}
		gutter.TextMax(0, y, gutterMarkWidth, glyph, st)
	}
	role := theme.LineNumber
	if line == p.cursor.Line {
		role = theme.LineNumberActive
	}
	if p.m.digits > 0 {
		gutter.TextRight(gutterMarkWidth+p.m.digits, y, strconv.Itoa(line+1), p.pal.over(role, p.base))
	}
	if x, ok := p.e.chevronX(); ok && (p.m.digits > 0 || len(marks) == 0) {
		switch {
		case p.e.Collapsed(line):
			gutter.TextMax(x, y, 1, gutter.Icon(icons.ChevronRight), p.pal.over(theme.LineNumberActive, p.base))
		case line == p.e.gutterHover:
			if _, ok := p.e.foldStartingAt(line); ok {
				gutter.TextMax(x, y, 1, gutter.Icon(icons.ChevronDown), p.pal.over(theme.LineNumber, p.base))
			}
		}
	}
}

var gutterSeverity = map[theme.Role]int{
	theme.GutterError: 5, theme.DiagError: 5,
	theme.GutterWarning: 4, theme.DiagWarning: 4,
	theme.FindMatchActive: 3, theme.FindMatch: 2,
	theme.GutterInfo: 1, theme.DiagInfo: 1,
}

func blankGlyph(glyph string) bool { return strings.TrimSpace(glyph) == "" }

func monoGutterGlyph(marks []plugin.GutterMark, glyph string) string {
	for _, mark := range marks {
		if mark.Role == theme.GitAdded && mark.Glyph == glyph {
			return "+"
		}
	}
	return glyph
}

func (p *painter) gutterMark(marks []plugin.GutterMark) (glyph string, st draw.Style, ok bool) {
	if len(marks) == 0 {
		return "", draw.Style{}, false
	}
	symbol, band := -1, -1
	for i, mark := range marks {
		pick := &symbol
		if blankGlyph(mark.Glyph) {
			pick = &band
		}
		if *pick < 0 || gutterSeverity[mark.Role] > gutterSeverity[marks[*pick].Role] {
			*pick = i
		}
	}
	st = p.base
	if band >= 0 {
		glyph, st = marks[band].Glyph, p.pal.over(marks[band].Role, p.base)
	}
	if symbol >= 0 {
		glyph = marks[symbol].Glyph
		mark := p.pal.role(marks[symbol].Role)
		if band >= 0 {
			mark.BG = draw.Color{}
			if !readableOn(mark.FG, st.BG) {
				mark.FG = draw.Color{}
			}
		}
		st = mark.Over(st)
	}
	return glyph, st, true
}

func (p *painter) drawScrollbar(shownLines int) {
	if !p.m.hasBar {
		return
	}
	bar := draw.Scrollbar{Total: p.e.buf.LineCount(), Visible: max(shownLines, 1), Offset: p.e.top, WheelStep: p.e.cfg.ScrollSpeed}
	if !p.e.wrapping() {
		bar.Visible = p.m.h
	}
	bar.Draw(p.c, draw.Rect{X: p.m.barX, W: 1, H: p.m.h}, p.e.SetScrollTop)
}

func (p *painter) registerZones() {
	if p.m.gutterW > 0 {
		p.c.OnMouse(draw.Rect{W: p.m.gutterW, H: p.m.h}, p.e.gutterMouse)
	}
	p.c.OnMouse(draw.Rect{X: p.m.textX, W: p.m.textW, H: p.m.h}, p.e.textMouse)
}
