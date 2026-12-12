package editor

import (
	"mdoffice/internal/core/buffer"
)

const (
	minLineNumberDigits = 3
	horizontalMargin    = 4
	minMarkColumnText   = 8
	maxAutoScrollStep   = 3
	roomyEditorWidth    = 40
)

type metrics struct {
	gutterW int
	digits  int
	textX   int
	textW   int
	barX    int
	hasBar  bool
	h       int
}

func (e *Editor) metrics() metrics {
	m := metrics{h: e.height}
	w := e.width
	if w >= 2 {
		m.hasBar = true
		w--
	}
	m.barX = w
	extra := max(e.cfg.GutterExtra, 0)
	if digits := e.lineNumberDigits(); e.cfg.LineNumbers && w > digits+2+extra {
		m.digits = digits
		m.gutterW = digits + 2 + extra
	} else if digits := e.lineNumberDigits(); e.cfg.LineNumbers && w > digits+2 {
		m.digits = digits
		m.gutterW = digits + 2
	} else if (e.markColumn || len(e.hidden) > 0) && w > gutterMarkWidth+minMarkColumnText {
		m.gutterW = gutterMarkWidth
		if extra > 0 && w >= roomyEditorWidth {
			m.gutterW = gutterMarkWidth + extra
		}
	}
	m.textX = m.gutterW
	if m.gutterW == 0 && extra > 0 && w >= roomyEditorWidth {
		m.textX = extra
	}
	m.textW = max(w-m.textX, 0)
	return m
}

func (e *Editor) lineNumberDigits() int {
	return max(decimalDigits(e.buf.LineCount()), minLineNumberDigits)
}

func decimalDigits(n int) int {
	digits := 1
	for ; n >= 10; n /= 10 {
		digits++
	}
	return digits
}

func (e *Editor) sized() bool {
	m := e.metrics()
	return m.textW > 0 && m.h > 0
}

type rowRef struct{ line, row int }

func (a rowRef) before(b rowRef) bool {
	return a.line < b.line || (a.line == b.line && a.row < b.row)
}

func (e *Editor) topRef() rowRef { return rowRef{e.top, e.topRow} }

func (e *Editor) setTop(r rowRef) { e.top, e.topRow = r.line, r.row }

func (e *Editor) simpleRows() bool {
	return !e.wrapping() && !e.hasBlocks && len(e.hidden) == 0
}

func (e *Editor) rowCount(line int) int {
	if e.simpleRows() {
		return 1
	}
	if e.isHidden(line) {
		return 0
	}
	rows := e.textRows(line)
	if e.hasBlocks {
		rows += e.blockRows(line)
	}
	return rows
}

func (e *Editor) isTextRow(r rowRef) bool { return r.row < e.textRows(r.line) }

func (e *Editor) lastRow() rowRef {
	last := e.visibleLine(e.buf.LineCount() - 1)
	return rowRef{last, e.rowCount(last) - 1}
}

func (e *Editor) rowsBack(from rowRef, n int) rowRef {
	if e.simpleRows() {
		return rowRef{line: max(from.line-n, 0)}
	}
	for n > 0 {
		if from.row >= n {
			from.row -= n
			break
		}
		prev := e.prevVisible(from.line)
		if prev < 0 {
			return rowRef{}
		}
		n -= from.row + 1
		from = rowRef{prev, e.rowCount(prev) - 1}
	}
	return from
}

func (e *Editor) rowsForward(from rowRef, n int) (to rowRef, reached bool) {
	if e.simpleRows() {
		last := e.buf.LineCount() - 1
		if from.line+n > last {
			return rowRef{line: last}, false
		}
		return rowRef{line: from.line + n}, true
	}
	for n > 0 {
		rest := e.rowCount(from.line) - 1 - from.row
		if n <= rest {
			from.row += n
			break
		}
		next := e.nextVisible(from.line)
		if next < 0 {
			from.row += rest
			return from, false
		}
		n -= rest + 1
		from = rowRef{next, 0}
	}
	return from, true
}

func (e *Editor) rowDistance(from, to rowRef, limit int) (rows int, ok bool) {
	if to.before(from) {
		return 0, false
	}
	if e.simpleRows() {
		if to.line-from.line > limit {
			return 0, false
		}
		return to.line - from.line, true
	}
	if e.isHidden(to.line) {
		return 0, false
	}
	rows = to.row - from.row
	for line := from.line; line < to.line && line >= 0; line = e.nextVisible(line) {
		rows += e.rowCount(line)
		if rows-to.row > limit {
			return 0, false
		}
	}
	return rows, rows <= limit
}

func (e *Editor) clampScroll() {
	e.top = e.visibleLine(min(max(e.top, 0), e.buf.LineCount()-1))
	e.topRow = min(max(e.topRow, 0), e.rowCount(e.top)-1)
	if h := e.metrics().h; h > 0 {
		if bottom := e.rowsBack(e.lastRow(), h-1); bottom.before(e.topRef()) {
			e.setTop(bottom)
		}
	}
	e.left = max(e.left, 0)
	if e.wrapping() {
		e.left = 0
	}
}

func (e *Editor) rowOf(pos buffer.Pos) (ref rowRef, x int) {
	v := e.view(pos.Line)
	row, x := v.locate(pos.Col)
	if e.heldAbove(pos) {
		r := v.layout.Row(row - 1)
		return rowRef{pos.Line, row - 1}, r.Indent + r.Width
	}
	return rowRef{pos.Line, row}, x
}

func (e *Editor) holdRowEnd(pos buffer.Pos) {
	e.rowEnd = rowEndHold{active: true, pos: pos, version: e.buf.Version()}
}

func (e *Editor) releaseRowEnd() { e.rowEnd = rowEndHold{} }

func (e *Editor) heldAbove(pos buffer.Pos) bool {
	h := e.rowEnd
	if !h.active || h.pos != pos || e.buf.Cursor() != pos || h.version != e.buf.Version() || !e.wrapping() {
		return false
	}
	v := e.view(pos.Line)
	row, _ := v.locate(pos.Col)
	return row > 0 && v.rowStart(row) == pos.Col
}

func (e *Editor) scrollOff() int {
	return min(max(e.cfg.ScrollOff, 0), (e.metrics().h-1)/2)
}

func (e *Editor) RevealCursor() {
	if !e.sized() {
		e.pending = pendingReveal{active: true, cursor: true}
		return
	}
	e.reveal(e.buf.Cursor(), false)
}

func (e *Editor) Reveal(pos buffer.Pos, center bool) {
	pos = e.buf.Clamp(pos)
	if !e.sized() {
		e.pending = pendingReveal{active: true, pos: pos, center: center}
		return
	}
	e.reveal(pos, center)
}

func (e *Editor) resolvePendingReveal() {
	p := e.pending
	e.pending = pendingReveal{}
	switch {
	case !p.active:
	case p.cursor:
		e.reveal(e.buf.Cursor(), false)
	default:
		e.reveal(e.buf.Clamp(p.pos), p.center)
	}
}

func (e *Editor) reveal(pos buffer.Pos, center bool) {
	e.follow = pendingReveal{active: true, pos: pos, center: center}
	e.scrolled = false
	e.discoverAbove(pos.Line)
	e.place(pos, center)
}

func (e *Editor) place(pos buffer.Pos, center bool) {
	e.pending = pendingReveal{}
	e.unfoldAround(pos.Line)
	e.clampScroll()
	target, x := e.rowOf(pos)
	e.revealRow(target, center)
	e.clampScroll()
	e.revealCell(x)
}

func (e *Editor) revealRow(target rowRef, center bool) {
	h, off := e.metrics().h, e.scrollOff()
	if center {
		e.setTop(e.rowsBack(target, (h-1)/2))
		return
	}
	rows, below := e.rowDistance(e.topRef(), target, h+off)
	switch {
	case target.before(e.topRef()) || (below && rows < off):
		e.setTop(e.rowsBack(target, off))
	case !below || rows > h-1-off:
		e.setTop(e.rowsBack(target, h-1-off))
	}
}

func (e *Editor) revealCell(x int) {
	if e.wrapping() {
		e.left = 0
		return
	}
	w := e.metrics().textW
	margin := min(horizontalMargin, (w-1)/2)
	switch {
	case x < e.left+margin:
		e.left = max(x-margin, 0)
	case x > e.left+w-1-margin:
		e.left = x - (w - 1 - margin)
	}
}

func (e *Editor) ScrollTop() int { return e.top }

func (e *Editor) ScrollOffset() [3]int { return [3]int{e.top, e.topRow, e.left} }

func (e *Editor) SetScrollTop(line int) {
	e.pending, e.follow, e.scrolled = pendingReveal{}, pendingReveal{}, true
	e.top, e.topRow = line, 0
	e.clampScroll()
}

func (e *Editor) ScrollBy(rows int) {
	e.pending, e.follow, e.scrolled = pendingReveal{}, pendingReveal{}, true
	e.clampScroll()
	if rows < 0 {
		e.setTop(e.rowsBack(e.topRef(), -rows))
	} else {
		to, _ := e.rowsForward(e.topRef(), rows)
		e.setTop(to)
	}
	e.clampScroll()
}

func (e *Editor) scrollColumns(cols int) {
	if e.wrapping() || cols == 0 {
		return
	}
	limit := max(e.widestVisibleLine()-e.metrics().textW+1, e.left, 0)
	e.left = min(max(e.left+cols, 0), limit)
	e.scrolled = true
}

func (e *Editor) widestVisibleLine() int {
	widest := 0
	last := min(e.top+e.metrics().h, e.buf.LineCount())
	for line := e.top; line < last && line >= 0; line = e.nextVisible(line) {
		widest = max(widest, e.view(line).width())
	}
	return widest
}

func (e *Editor) cellOf(pos buffer.Pos) (x, y int, ok bool) {
	m := e.metrics()
	if m.textW <= 0 || m.h <= 0 {
		return 0, 0, false
	}
	e.clampScroll()
	pos = e.buf.Clamp(pos)
	if e.isHidden(pos.Line) {
		return 0, 0, false
	}
	target, cx := e.rowOf(pos)
	y, ok = e.rowDistance(e.topRef(), target, m.h-1)
	if !ok {
		return 0, 0, false
	}
	x = cx - e.left
	if e.wrapping() {
		x = min(x, m.textW-1)
	}
	if x < 0 || x >= m.textW {
		return 0, 0, false
	}
	return x, y, true
}

func (e *Editor) hit(x, y int) (pos buffer.Pos, onText bool) {
	if !e.sized() {
		return e.buf.Cursor(), false
	}
	ref, x, ok := e.rowAt(x, y)
	if !ok {
		return e.buf.End(), false
	}
	if !e.isTextRow(ref) {
		return buffer.Pos{Line: ref.line, Col: len(e.buf.Line(ref.line))}, false
	}
	col, onText := e.view(ref.line).colAt(ref.row, x)
	return buffer.Pos{Line: ref.line, Col: col}, onText
}

func (e *Editor) caretHit(x, y int) (pos buffer.Pos, trailing bool) {
	if !e.sized() {
		return e.buf.Cursor(), false
	}
	ref, x, ok := e.rowAt(x, y)
	if !ok {
		return e.buf.End(), false
	}
	if !e.isTextRow(ref) {
		return buffer.Pos{Line: ref.line, Col: len(e.buf.Line(ref.line))}, false
	}
	col, trailing := e.view(ref.line).caretAt(ref.row, x)
	return buffer.Pos{Line: ref.line, Col: col}, trailing
}

func (e *Editor) rowAt(x, y int) (ref rowRef, cell int, ok bool) {
	m := e.metrics()
	e.clampScroll()
	x = min(max(x, 0), m.textW-1)
	y = min(max(y, 0), m.h-1)
	ref, ok = e.rowsForward(e.topRef(), y)
	return ref, x + e.left, ok
}

func (e *Editor) CursorScreen() (x, y int, ok bool) {
	if e.decorating {
		return e.drawnCursor.x, e.drawnCursor.y, e.drawnCursor.ok
	}
	return e.ScreenPos(e.buf.Cursor())
}

func (e *Editor) ScreenPos(pos buffer.Pos) (x, y int, ok bool) {
	if e.decorating {
		return 0, 0, false
	}
	x, y, ok = e.cellOf(pos)
	if !ok {
		return 0, 0, false
	}
	return e.originX + e.metrics().textX + x, e.originY + y, true
}

func (e *Editor) PosAtScreen(x, y int) (pos buffer.Pos, onText bool) {
	m := e.metrics()
	x, y = x-e.originX-m.textX, y-e.originY
	pos, onText = e.hit(x, y)
	return pos, onText && x >= 0 && x < m.textW && y >= 0 && y < m.h
}

func (e *Editor) noteMarkColumn() {
	show := false
	if !e.cfg.LineNumbers && e.hooks.Decorate != nil {
		for line := e.top; line < e.buf.LineCount() && line < e.top+e.height; line++ {
			if len(e.decorate(line).Gutter) > 0 {
				show = true
				break
			}
		}
	}
	if show != e.markColumn {
		e.markColumn = show
		e.views = map[int]*lineView{}
	}
}

func (e *Editor) chevronX() (int, bool) {
	m := e.metrics()
	if m.gutterW == 0 {
		return 0, false
	}
	if m.digits > 0 {
		return gutterMarkWidth + m.digits, true
	}
	return 0, true
}
