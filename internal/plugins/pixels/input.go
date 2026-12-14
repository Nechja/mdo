package pixels

import (
	"strings"

	px "mdoffice/internal/core/pixels"
	"mdoffice/internal/core/settings"
	"mdoffice/internal/plugin"
	"mdoffice/internal/ui/draw"
	"mdoffice/internal/ui/keys"
)

const keyboardStride = 4

func (v *canvasView) pixelAt(x, y int, alternate bool) px.Point {
	half := px.TopHalf
	if v.zoom == 1 && v.lowerHalf != alternate {
		half = px.BottomHalf
	}
	area := v.layout.canvas
	at := px.CellToPixel(v.viewport(), v.zoom, x-area.X, y-area.Y, half)
	if height := v.composite().Height(); half == px.BottomHalf && at.Y == height && height%2 == 1 {
		at.Y--
	}
	return at
}

func (v *canvasView) HandleMouse(e plugin.MouseEvent) bool {
	v.pointer = pointerState{x: e.X, y: e.Y, alt: e.Alt, known: e.Action != draw.MouseLeave}
	switch e.Action {
	case draw.MousePress:
		v.press(e)
	case draw.MouseDrag:
		v.dragTo(e)
	case draw.MouseRelease:
		v.release(e)
	case draw.MouseHover:
		v.hover(e)
	case draw.MouseLeave:
		v.pointerLeft()
	case draw.MouseWheel:
		v.wheel(e)
	}
	return true
}

func (v *canvasView) pointerLeft() {
	if !v.keyboardCursor {
		v.cursorShown = false
	}
}

func (v *canvasView) explainHover(x, y int) {
	tip := v.tipAt(x, y)
	if tip == v.shownTip {
		return
	}
	v.shownTip = tip
	v.p.h.SetStatusMessage(tip)
}

func (v *canvasView) hover(e plugin.MouseEvent) {
	v.explainHover(e.X, e.Y)
	if !v.layout.canvas.Contains(e.X, e.Y) {
		v.pointerLeft()
		return
	}
	at := v.pixelAt(e.X, e.Y, e.Alt)
	if !v.composite().Contains(at) {
		v.pointerLeft()
		return
	}
	if v.penDown {
		return
	}
	v.cursor, v.cursorShown, v.keyboardCursor = at, true, false
}

func (v *canvasView) press(e plugin.MouseEvent) {
	if v.drag.kind != dragNone {
		if e.Button != v.drag.button {
			v.cancelInteraction()
			return
		}
		v.release(e)
	}
	if !v.layout.canvas.Contains(e.X, e.Y) {
		v.pressChrome(e)
		return
	}
	v.finishPen()
	v.anchor = nil
	v.zone = zoneCanvas
	v.pressCanvas(e)
}

func (v *canvasView) pressChrome(e plugin.MouseEvent) {
	for i := len(v.hits) - 1; i >= 0; i-- {
		if v.hits[i].rect.Contains(e.X, e.Y) {
			v.finishPen()
			v.hits[i].run(e)
			return
		}
	}
}

func (v *canvasView) buttonColour(button draw.MouseButton) uint8 {
	switch {
	case v.tool == toolEraser:
		return v.composite().TransparentIndex()
	case button == draw.ButtonRight:
		return v.secondary
	}
	return v.primary
}

func (v *canvasView) pressCanvas(e plugin.MouseEvent) {
	at := v.pixelAt(e.X, e.Y, e.Alt)
	inside := v.composite().Contains(at)
	if inside {
		v.cursor, v.cursorShown, v.keyboardCursor = at, true, false
	}
	base := dragState{button: e.Button, start: at, last: at, cellX: e.X, cellY: e.Y, origin: v.origin}
	if e.Button == draw.ButtonMiddle || v.tool == toolPan {
		base.kind = dragPan
		v.drag = base
		return
	}
	if e.Button != draw.ButtonLeft && e.Button != draw.ButtonRight {
		return
	}
	base.colour = v.buttonColour(e.Button)
	switch {
	case v.tool.paints():
		base.kind = dragStroke
		v.drag = base
		v.ed.BeginStroke()
		v.ed.Stroke(at, at, v.brush, v.symmetry, base.colour)
	case v.tool == toolFill:
		if inside {
			v.ed.FloodFill(at, base.colour, px.FillOptions{Global: v.globalFill})
			v.commit()
		}
	case v.tool == toolPicker:
		v.pick(at, e.Button == draw.ButtonRight)
	case v.tool == toolSelect:
		v.pressSelect(base, at)
	default:
		base.kind = dragShape
		v.drag = base
	}
}

func (v *canvasView) pressSelect(base dragState, at px.Point) {
	if v.ed.HasSelection() && v.ed.Selection().Contains(at) {
		base.kind = dragMove
		v.drag = base
		v.ed.BeginStroke()
		return
	}
	bounds := v.composite().Bounds()
	base.start, base.last = clampPoint(at, bounds), clampPoint(at, bounds)
	base.kind = dragMarquee
	v.drag = base
}

func (v *canvasView) pick(at px.Point, secondary bool) {
	index, ok := v.composite().Pick(at)
	if !ok {
		return
	}
	if secondary {
		v.secondary = index
	} else {
		v.primary = index
	}
	v.revealColour(index)
	if v.previousTool != toolPicker {
		v.tool = v.previousTool
	}
}

func (v *canvasView) dragTo(e plugin.MouseEvent) {
	if v.drag.kind == dragNone {
		return
	}
	at := v.pixelAt(e.X, e.Y, e.Alt)
	bounds := v.composite().Bounds()
	if v.drag.kind != dragPan {
		v.cursor, v.cursorShown, v.keyboardCursor = clampPoint(at, bounds), true, false
	}
	switch v.drag.kind {
	case dragStroke:
		if at != v.drag.last {
			v.ed.Stroke(v.drag.last, at, v.brush, v.symmetry, v.drag.colour)
			v.drag.last, v.drag.moved = at, true
		}
	case dragShape:
		if e.Shift || v.constrained {
			at = constrain(v.tool, v.drag.start, at)
		}
		v.drag.last, v.drag.moved = at, true
	case dragMarquee:
		at = clampPoint(at, bounds)
		if at != v.drag.start {
			v.drag.moved = true
		}
		v.drag.last = at
	case dragMove:
		if at != v.drag.last {
			v.ed.MoveSelection(at.X-v.drag.last.X, at.Y-v.drag.last.Y)
			v.drag.last, v.drag.moved = at, true
		}
	case dragPan:
		v.origin = px.Point{
			X: v.drag.origin.X - (e.X-v.drag.cellX)/v.zoom,
			Y: v.drag.origin.Y - (e.Y-v.drag.cellY)*2/v.zoom,
		}
	}
}

func (v *canvasView) release(e plugin.MouseEvent) {
	v.finishDrag(!v.layout.canvas.Contains(e.X, e.Y))
}

func (v *canvasView) finishDrag(left bool) {
	drag := v.drag
	v.drag = dragState{}
	if left {
		v.pointerLeft()
	}
	switch drag.kind {
	case dragStroke, dragMove:
		v.ed.EndStroke()
		v.commit()
	case dragShape:
		if kind, ok := v.tool.shape(); ok {
			v.ed.DrawShape(v.shapeOf(kind, drag.start, drag.last), drag.colour)
			v.commit()
		}
	case dragMarquee:
		if drag.moved {
			v.ed.Select(px.RectFromCorners(drag.start, drag.last))
		} else {
			v.ed.Deselect()
		}
		v.commit()
	}
}

func (v *canvasView) shapeOf(kind px.ShapeKind, from, to px.Point) px.Shape {
	return px.Shape{
		Kind: kind, From: from, To: to, Brush: v.brush, Symmetry: v.symmetry,
		Filled: v.filled && kind != px.LineShape,
	}
}

func (v *canvasView) scrollStep() int { return max(1, 4/max(1, v.zoom)) }

func (v *canvasView) wheel(e plugin.MouseEvent) {
	switch {
	case v.layout.palette.Contains(e.X, e.Y):
		v.paletteScroll += e.WheelY + e.WheelX
	case e.Ctrl:
		area := v.layout.canvas
		v.zoomAround(nextZoom(v.zoom, -e.WheelY), e.X-area.X, e.Y-area.Y)
	case e.Shift || e.WheelX != 0:
		v.origin.X += (e.WheelY + e.WheelX) * v.scrollStep()
	default:
		v.origin.Y += e.WheelY * v.scrollStep()
	}
	v.retrack()
}

func (v *canvasView) retrack() {
	if !v.pointer.known || v.penDown || v.drag.kind != dragNone || v.keyboardCursor {
		return
	}
	v.settleViewport()
	v.hover(plugin.MouseEvent{X: v.pointer.x, Y: v.pointer.y, Alt: v.pointer.alt, Action: draw.MouseHover})
}

func (v *canvasView) zoomAround(zoom, cellX, cellY int) {
	if zoom == v.zoom || v.zoom == 0 {
		return
	}
	pivot := px.CellToPixel(v.viewport(), v.zoom, cellX, cellY, px.TopHalf)
	v.zoom = zoom
	v.origin = px.Point{X: pivot.X - cellX/zoom, Y: pivot.Y - 2*cellY/zoom}
}

func (v *canvasView) zoomPivot() (int, int) {
	if v.cursorShown {
		cellX, cellY, _ := px.PixelToCell(v.viewport(), v.zoom, v.cursor)
		return cellX, cellY
	}
	return v.layout.canvas.W / 2, v.layout.canvas.H / 2
}

func (v *canvasView) zoomIn() {
	x, y := v.zoomPivot()
	v.zoomAround(nextZoom(v.zoom, 1), x, y)
	v.retrack()
}

func (v *canvasView) zoomOut() {
	x, y := v.zoomPivot()
	v.zoomAround(nextZoom(v.zoom, -1), x, y)
	v.retrack()
}

func (v *canvasView) zoomFit() {
	c := v.composite()
	v.zoom = fitZoom(c.Width(), c.Height(), v.layout.canvas.W, v.layout.canvas.H)
	v.origin = px.Point{}
	v.retrack()
}

func (v *canvasView) revealCursor() {
	width, height := v.visiblePixels()
	width, height = max(1, width), max(1, height)
	if v.cursor.X < v.origin.X {
		v.origin.X = v.cursor.X
	}
	if v.cursor.X >= v.origin.X+width {
		v.origin.X = v.cursor.X - width + 1
	}
	if v.cursor.Y < v.origin.Y {
		v.origin.Y = v.cursor.Y
	}
	if v.cursor.Y >= v.origin.Y+height {
		v.origin.Y = v.cursor.Y - height + 1
	}
}

func arrowDelta(key string) (dx, dy int, ok bool) {
	stride := 1
	if rest, shifted := strings.CutPrefix(key, "shift+"); shifted {
		key, stride = rest, keyboardStride
	}
	switch key {
	case "left":
		return -stride, 0, true
	case "right":
		return stride, 0, true
	case "up":
		return 0, -stride, true
	case "down":
		return 0, stride, true
	}
	return 0, 0, false
}

func (v *canvasView) arrow(dx, dy int) {
	switch {
	case v.tool == toolPan:
		v.origin.X += dx
		v.origin.Y += dy
		v.retrack()
		return
	case v.tool == toolSelect && v.ed.HasSelection() && v.anchor == nil:
		v.ed.MoveSelection(dx, dy)
		v.commit()
		return
	}
	from := v.cursor
	v.cursor = clampPoint(px.Point{X: from.X + dx, Y: from.Y + dy}, v.composite().Bounds())
	v.cursorShown, v.keyboardCursor, v.steered = true, true, true
	if v.penDown && v.cursor != from {
		next := px.Point{X: from.X + unit(v.cursor.X-from.X), Y: from.Y + unit(v.cursor.Y-from.Y)}
		v.ed.Stroke(next, v.cursor, v.brush, v.symmetry, v.buttonColour(draw.ButtonLeft))
	}
	v.revealCursor()
}

func (v *canvasView) activate() {
	v.cursorShown, v.keyboardCursor, v.steered = true, true, true
	colour := v.buttonColour(draw.ButtonLeft)
	kind, isShape := v.tool.shape()
	switch {
	case v.tool.paints():
		if !v.penDown {
			v.ed.Stroke(v.cursor, v.cursor, v.brush, v.symmetry, colour)
			v.commit()
		}
	case v.tool == toolFill:
		v.ed.FloodFill(v.cursor, colour, px.FillOptions{Global: v.globalFill})
		v.commit()
	case v.tool == toolPicker:
		v.pick(v.cursor, false)
	case v.anchor == nil && (isShape || v.tool == toolSelect):
		anchor := v.cursor
		v.anchor = &anchor
	case isShape:
		v.ed.DrawShape(v.shapeOf(kind, *v.anchor, v.anchoredEnd()), colour)
		v.anchor = nil
		v.commit()
	case v.tool == toolSelect:
		v.ed.Select(px.RectFromCorners(*v.anchor, v.cursor))
		v.anchor = nil
		v.commit()
	}
}

func (v *canvasView) anchoredEnd() px.Point {
	if v.anchor == nil || !v.constrained {
		return v.cursor
	}
	return constrain(v.tool, *v.anchor, v.cursor)
}

func (v *canvasView) togglePen() {
	if !v.tool.paints() {
		v.setTool(toolPencil)
	}
	if v.penDown {
		v.finishPen()
		return
	}
	v.cursorShown, v.keyboardCursor, v.steered = true, true, true
	v.penDown = true
	v.ed.BeginStroke()
	v.ed.Stroke(v.cursor, v.cursor, v.brush, v.symmetry, v.buttonColour(draw.ButtonLeft))
}

func (v *canvasView) escape() {
	switch {
	case v.drag.kind != dragNone || v.penDown || v.anchor != nil:
		v.cancelInteraction()
	case v.ed.HasSelection():
		v.ed.Deselect()
		v.commit()
	default:
		v.backToWrite()
		v.p.h.Toast(plugin.ToastInfo, "Back to editing text · "+v.p.reopenHint()+" reopens the canvas")
	}
}

var leavingKeys = map[string]bool{"ctrl+q": true, "ctrl+w": true, "ctrl+f4": true}

func (v *canvasView) presetNavKey(key string) string {
	switch settings.NormalizeKeymap(v.p.h.Settings().Keymap) {
	case settings.KeymapThePro:
		switch key {
		case "alt+h":
			return "left"
		case "alt+j":
			return "down"
		case "alt+k":
			return "up"
		case "alt+l":
			return "right"
		}
	case settings.KeymapTheWizard:
		switch key {
		case "ctrl+b":
			return "left"
		case "ctrl+n":
			return "down"
		case "ctrl+p":
			return "up"
		case "ctrl+f":
			return "right"
		}
	}
	return key
}

func (v *canvasView) HandleKey(e plugin.KeyEvent) bool {
	if v.drag.kind == dragNone && v.zoneKey(e) {
		return true
	}
	key := keys.Normalize(e.Key)
	if key == "esc" {
		v.escape()
		return true
	}
	if v.drag.kind != dragNone {
		return !leavingKeys[key]
	}
	if dx, dy, ok := arrowDelta(v.presetNavKey(key)); ok {
		v.arrow(dx, dy)
		return true
	}
	if key == "space" || key == "enter" {
		v.activate()
		return true
	}
	if len(e.Text) == 1 && e.Text[0] >= '1' && e.Text[0] <= '9' {
		v.selectColour(int(e.Text[0] - '1'))
		return true
	}
	if a, ok := actionForKey(e); ok {
		v.run(a)
		return true
	}
	return false
}

func (v *canvasView) HandlePaste(text string) bool {
	v.pasteText(text)
	return true
}
