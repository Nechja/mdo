package editor

import (
	"mdoffice/internal/core/buffer"
	"mdoffice/internal/core/layout"
)

func (e *Editor) verticalOrigin(direction int, extend bool) buffer.Pos {
	sel := e.buf.Selection()
	if extend || sel.Empty() {
		return sel.Head
	}
	if direction < 0 {
		return sel.Range().Start
	}
	return sel.Range().End
}

func (e *Editor) stickyCell(from buffer.Pos) int {
	if x, ok := e.buf.StickyColumn(); ok {
		return x
	}
	_, x := e.rowOf(from)
	return x
}

func (e *Editor) moveRows(rows int, extend bool) {
	from := e.verticalOrigin(rows, extend)
	x := e.stickyCell(from)
	if e.heldAbove(from) {
		rows--
	}
	var to buffer.Pos
	if !e.hasBlocks && len(e.hidden) == 0 {
		start := buffer.Pos{Line: from.Line, Col: e.displayCol(from)}
		to = e.bufferPos(layout.MoveRows(displaySource{e}, e.layoutOptions(), start, x, rows))
	} else {
		to = e.moveTextRows(from, x, rows)
	}
	end, past := e.pastSoftEnd(to, x)
	if past {
		to = end
	}
	e.buf.MoveVertical(to, x, extend)
	if past {
		e.holdRowEnd(to)
	}
}

func (e *Editor) pastSoftEnd(pos buffer.Pos, x int) (end buffer.Pos, ok bool) {
	if !e.wrapping() {
		return pos, false
	}
	v := e.view(pos.Line)
	row, _ := v.locate(pos.Col)
	col, soft := v.softEnd(row)
	if r := v.layout.Row(row); !soft || x < r.Indent+r.Width {
		return pos, false
	}
	return buffer.Pos{Line: pos.Line, Col: col}, true
}

func (e *Editor) displayCol(pos buffer.Pos) int {
	if e.hooks.Decorate == nil {
		return pos.Col
	}
	return e.view(pos.Line).displayCol(pos.Col)
}

func (e *Editor) bufferPos(display buffer.Pos) buffer.Pos {
	if e.hooks.Decorate == nil {
		return display
	}
	col, _ := e.view(display.Line).bufferCol(display.Col)
	return buffer.Pos{Line: display.Line, Col: col}
}

func (e *Editor) pageRows() int { return max(e.metrics().h-1, 1) }

func (e *Editor) movePage(direction int, extend bool) {
	rows := direction * e.pageRows()
	e.moveRows(rows, extend)
	if e.sized() {
		e.ScrollBy(rows)
	}
}

func (e *Editor) moveRowStart(extend bool) {
	h := e.buf.Cursor()
	if e.wrapping() {
		v := e.view(h.Line)
		if ref, _ := e.rowOf(h); ref.row > 0 && v.rowStart(ref.row) != h.Col {
			e.buf.MoveTo(buffer.Pos{Line: h.Line, Col: v.rowStart(ref.row)}, extend)
			return
		}
	}
	e.buf.MoveLineStart(extend)
}

func (e *Editor) moveRowEnd(extend bool) {
	h := e.buf.Cursor()
	if e.wrapping() {
		v := e.view(h.Line)
		ref, _ := e.rowOf(h)
		if end, soft := v.softEnd(ref.row); soft {
			if !e.heldAbove(h) {
				to := buffer.Pos{Line: h.Line, Col: end}
				e.buf.MoveTo(to, extend)
				e.holdRowEnd(to)
				return
			}
		} else if v.rowEnd(ref.row) != h.Col {
			e.buf.MoveTo(buffer.Pos{Line: h.Line, Col: v.rowEnd(ref.row)}, extend)
			return
		}
	}
	e.buf.MoveLineEnd(extend)
}

func (e *Editor) moveTextRows(from buffer.Pos, x, n int) buffer.Pos {
	v := e.view(from.Line)
	row, _ := v.locate(from.Col)
	ref := rowRef{e.visibleLine(from.Line), row}
	if ref.line != from.Line {
		ref.row = 0
	}
	for n != 0 {
		var next rowRef
		moved := true
		if n > 0 {
			next, moved = e.rowsForward(ref, 1)
		} else {
			next = e.rowsBack(ref, 1)
			moved = next != ref
		}
		if !moved || next == ref {
			if n > 0 {
				return e.buf.End()
			}
			return buffer.Pos{}
		}
		ref = next
		if !e.isTextRow(ref) {
			continue
		}
		if n > 0 {
			n--
		} else {
			n++
		}
	}
	v = e.view(ref.line)
	col, _ := v.bufferCol(v.layout.Col(ref.row, x))
	return buffer.Pos{Line: ref.line, Col: col}
}
