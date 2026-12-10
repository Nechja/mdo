package editor

import (
	"mdoffice/internal/core/buffer"
	"mdoffice/internal/plugin"
	"mdoffice/internal/ui/draw"
)

type dragMode uint8

const (
	dragNone dragMode = iota
	dragChars
	dragWords
	dragLines
)

type dragState struct {
	mode   dragMode
	origin buffer.Range
	x, y   int
	gutter bool
}

func (e *Editor) textMouse(ev draw.MouseEvent) {
	if e.stickyClicked(ev) || e.blockMouse(ev) {
		return
	}
	switch ev.Action {
	case draw.MouseWheel:
		e.wheel(ev)
	case draw.MouseHover:
		e.hover(ev, true)
	case draw.MouseLeave:
		e.hover(ev, false)
	case draw.MousePress:
		e.pressText(ev)
	case draw.MouseDrag:
		e.dragTo(ev.X, ev.Y)
	case draw.MouseRelease:
		e.drag = dragState{}
	}
}

func (e *Editor) gutterMouse(ev draw.MouseEvent) {
	switch ev.Action {
	case draw.MouseWheel:
		e.wheel(ev)
	case draw.MouseHover:
		e.gutterHover = -1
		if ref, _, ok := e.rowAt(0, ev.Y); ok && ref.row == 0 {
			e.gutterHover = ref.line
		}
	case draw.MouseLeave:
		e.gutterHover = -1
	case draw.MousePress:
		if e.chevronClicked(ev) || e.gutterClicked(ev) {
			return
		}
		if ev.Button == draw.ButtonLeft {
			e.pressGutter(ev)
		}
	case draw.MouseDrag:
		e.dragTo(0, ev.Y)
	case draw.MouseRelease:
		e.drag = dragState{}
	}
}

func (e *Editor) hover(ev draw.MouseEvent, inside bool) {
	if e.hooks.Hover == nil {
		return
	}
	pos, onText := e.hit(ev.X, ev.Y)
	e.hooks.Hover(pos, onText && inside, ev)
}

func (e *Editor) wheel(ev draw.MouseEvent) {
	speed := max(e.cfg.ScrollSpeed, 1)
	cols, rows := ev.WheelX, ev.WheelY
	if ev.Shift && !e.wrapping() {
		cols, rows = cols+rows, 0
	}
	if rows != 0 {
		e.ScrollBy(rows * speed)
	}
	e.scrollColumns(cols * speed)
}

func (e *Editor) pressText(ev draw.MouseEvent) {
	e.releaseRowEnd()
	pos, _ := e.hit(ev.X, ev.Y)
	switch ev.Button {
	case draw.ButtonLeft:
		if e.noteClicked(pos, ev) || e.clickConsumed(pos, ev) {
			return
		}
		e.beginDrag(pos, ev)
	case draw.ButtonRight:
		e.openContextMenu(pos, ev)
	case draw.ButtonMiddle:
		if e.hooks.MiddleClick != nil {
			e.hooks.MiddleClick(e.caretAt(ev.X, ev.Y))
		}
	}
}

func (e *Editor) clickConsumed(pos buffer.Pos, ev draw.MouseEvent) bool {
	if e.hooks.Click == nil {
		return false
	}
	tags := e.tagsAt(pos)
	special := ev.Ctrl || ev.Alt || ev.Clicks >= 2 || (!ev.Shift && wantsPlainClick(tags))
	return special && e.hooks.Click(pos, ev, tags)
}

type noteHit struct {
	y, from, to int
	tag         any
}

func (e *Editor) noteClicked(pos buffer.Pos, ev draw.MouseEvent) bool {
	if e.hooks.Click == nil || ev.Shift || ev.Clicks != 1 {
		return false
	}
	for _, h := range e.noteHits {
		if ev.Y == h.y && ev.X >= h.from && ev.X < h.to {
			return e.hooks.Click(pos, ev, []any{h.tag})
		}
	}
	return false
}

func wantsPlainClick(tags []any) bool {
	for _, tag := range tags {
		if t, ok := tag.(plugin.PlainClickTag); ok && t.PlainClick() {
			return true
		}
	}
	return false
}

func (e *Editor) openContextMenu(pos buffer.Pos, ev draw.MouseEvent) {
	if sel := e.buf.Selection(); sel.Empty() || !sel.Range().Contains(pos) {
		e.buf.MoveTo(pos, false)
	}
	if e.hooks.ContextMenu != nil {
		e.hooks.ContextMenu(pos, ev, e.tagsAt(pos))
	}
}

func (e *Editor) tagsAt(pos buffer.Pos) []any {
	var tags []any
	for _, span := range e.decorate(pos.Line).Spans {
		if span.Tag != nil && pos.Col >= span.Start && pos.Col < span.End {
			tags = append(tags, span.Tag)
		}
	}
	return tags
}

func (e *Editor) beginDrag(pos buffer.Pos, ev draw.MouseEvent) {
	e.drag = dragState{x: ev.X, y: ev.Y}
	switch {
	case ev.Clicks >= 3:
		e.drag.mode = dragLines
		e.drag.origin = buffer.Range{Start: buffer.Pos{Line: pos.Line}, End: buffer.Pos{Line: pos.Line}}
	case ev.Clicks == 2:
		e.drag.mode = dragWords
		e.drag.origin = e.buf.WordRangeAt(pos)
	default:
		e.drag.mode = dragChars
		e.buf.MoveTo(e.caretAt(ev.X, ev.Y), ev.Shift)
		return
	}
	e.extendDrag(pos)
}

func (e *Editor) pressGutter(ev draw.MouseEvent) {
	e.releaseRowEnd()
	pos, _ := e.hit(0, ev.Y)
	origin := pos.Line
	if ev.Shift {
		origin = e.buf.Selection().Anchor.Line
		if sel := e.buf.Selection(); sel.Head.Before(sel.Anchor) && sel.Anchor.Col == 0 && origin > 0 {
			origin--
		}
	}
	e.drag = dragState{
		mode:   dragLines,
		origin: buffer.Range{Start: buffer.Pos{Line: origin}, End: buffer.Pos{Line: origin}},
		y:      ev.Y,
		gutter: true,
	}
	e.extendDrag(pos)
}

func (e *Editor) dragTo(x, y int) {
	if e.drag.mode == dragNone {
		return
	}
	e.drag.x, e.drag.y = x, y
	e.extendDrag(e.dragPos())
}

func (e *Editor) dragPos() buffer.Pos {
	if e.drag.mode == dragChars {
		return e.caretAt(e.drag.x, e.drag.y)
	}
	pos, _ := e.hit(e.drag.x, e.drag.y)
	return pos
}

func (e *Editor) caretAt(x, y int) buffer.Pos {
	pos, trailing := e.caretHit(x, y)
	e.releaseRowEnd()
	if trailing {
		e.holdRowEnd(pos)
	}
	return pos
}

func (e *Editor) extendDrag(pos buffer.Pos) {
	switch e.drag.mode {
	case dragChars:
		e.buf.MoveTo(pos, true)
	case dragWords:
		e.selectWordsTo(pos)
	case dragLines:
		e.selectLinesTo(pos.Line)
	}
}

func (e *Editor) selectWordsTo(pos buffer.Pos) {
	origin, word := e.drag.origin, e.buf.WordRangeAt(pos)
	sel := buffer.Selection{Anchor: origin.Start, Head: origin.End}
	switch {
	case pos.Before(origin.Start):
		sel = buffer.Selection{Anchor: origin.End, Head: word.Start}
	case origin.End.Before(word.End):
		sel.Head = word.End
	}
	e.buf.SetSelection(sel)
}

func (e *Editor) selectLinesTo(line int) {
	origin := e.drag.origin.Start.Line
	end := e.lineBreakAfter
	if !e.drag.gutter {
		end = e.lineEnd
	}
	sel := buffer.Selection{Anchor: buffer.Pos{Line: origin}, Head: end(line)}
	if line < origin {
		sel = buffer.Selection{Anchor: end(origin), Head: buffer.Pos{Line: line}}
	}
	e.buf.SetSelection(sel)
}

func (e *Editor) lineEnd(line int) buffer.Pos {
	return buffer.Pos{Line: line, Col: len(e.buf.Line(line))}
}

func (e *Editor) dragOvershoot() (cols, rows int) {
	if e.drag.mode == dragNone {
		return 0, 0
	}
	m := e.metrics()
	rows = overshoot(e.drag.y, m.h)
	if !e.wrapping() && !e.drag.gutter {
		cols = overshoot(e.drag.x, m.textW)
	}
	return cols, rows
}

func overshoot(v, size int) int {
	switch {
	case v < 0:
		return v
	case v >= size:
		return v - size + 1
	}
	return 0
}

func autoScrollStep(overshoot int) int {
	return min(max(overshoot, -maxAutoScrollStep), maxAutoScrollStep)
}

func (e *Editor) AutoScrolling() bool {
	cols, rows := e.dragOvershoot()
	return cols != 0 || rows != 0
}

func (e *Editor) AutoScrollTick() {
	cols, rows := e.dragOvershoot()
	if cols == 0 && rows == 0 {
		return
	}
	if rows != 0 {
		e.ScrollBy(autoScrollStep(rows))
	}
	e.scrollColumns(autoScrollStep(cols))
	e.extendDrag(e.dragPos())
}

func (e *Editor) gutterClicked(ev draw.MouseEvent) bool {
	if e.hooks.GutterClick == nil {
		return false
	}
	pos, _ := e.hit(0, ev.Y)
	return e.hooks.GutterClick(pos.Line, e.decorate(pos.Line).Gutter, ev)
}

func (e *Editor) chevronClicked(ev draw.MouseEvent) bool {
	x, ok := e.chevronX()
	if !ok || ev.X != x || ev.Button != draw.ButtonLeft {
		return false
	}
	ref, _, ok := e.rowAt(0, ev.Y)
	if !ok || ref.row != 0 {
		return false
	}
	return e.ToggleFold(ref.line)
}

func (e *Editor) blockMouse(ev draw.MouseEvent) bool {
	if !e.hasBlocks || !e.sized() || e.drag.mode != dragNone {
		return false
	}
	ref, _, ok := e.rowAt(ev.X, ev.Y)
	if !ok || ev.Y < 0 || ev.Y >= e.metrics().h {
		return false
	}
	text := e.textRows(ref.line)
	if ref.row < text {
		return false
	}
	row := ref.row - text
	for _, b := range e.decorate(ref.line).Blocks {
		h := e.blockHeight(b)
		if row >= h {
			row -= h
			continue
		}
		ev.Y = row
		if ev.Action == draw.MouseWheel {
			return b.Mouse != nil && b.Mouse(ev, row)
		}
		if b.Mouse != nil {
			b.Mouse(ev, row)
		}
		return true
	}
	return false
}
