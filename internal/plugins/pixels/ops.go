package pixels

import (
	"fmt"
	"strings"

	px "mdoffice/internal/core/pixels"
	"mdoffice/internal/plugin"
	"mdoffice/internal/ui/draw"
)

func (v *canvasView) say(format string, args ...any) {
	v.p.h.SetStatusMessage(fmt.Sprintf(format, args...))
}

func (v *canvasView) setTool(t tool) {
	if t == v.tool {
		return
	}
	v.anchor = nil
	v.previousTool, v.tool = v.tool, t
}

func (v *canvasView) revealColour(index uint8) {
	visible := max(1, v.paletteVisible)
	if int(index) < v.paletteScroll {
		v.paletteScroll = int(index)
	}
	if int(index) >= v.paletteScroll+visible {
		v.paletteScroll = int(index) - visible + 1
	}
}

func (v *canvasView) selectColour(index int) {
	if index < 0 || index >= v.composite().PaletteSize() {
		return
	}
	v.primary = uint8(index)
	v.revealColour(v.primary)
}

func (v *canvasView) stepColour(delta int) {
	size := v.composite().PaletteSize()
	v.selectColour((int(v.primary) + delta + size) % size)
}

func (v *canvasView) clickSwatch(index uint8, e plugin.MouseEvent) {
	switch {
	case e.Button == draw.ButtonRight:
		v.secondary = index
	case e.Clicks >= 2:
		v.primary = index
		v.promptEditColour()
	default:
		v.primary = index
	}
}

func (v *canvasView) swapColours() { v.primary, v.secondary = v.secondary, v.primary }

func (v *canvasView) resizeBrush(delta int) {
	v.brush.Size = max(1, min(px.MaxBrushSize, v.brush.Size+delta))
}

func (v *canvasView) toggleBrushShape() {
	if v.brush.Shape == px.RoundBrush {
		v.brush.Shape = px.SquareBrush
		return
	}
	v.brush.Shape = px.RoundBrush
}

func (v *canvasView) toggleFilled() { v.filled = !v.filled }

func (v *canvasView) toggleConstrained() {
	v.constrained = !v.constrained
	if v.constrained {
		v.say("Constrained: lines snap to 45 degrees, rectangles are squares, ellipses are circles")
		return
	}
	v.say("Shapes are free again")
}

func (v *canvasView) toggleFillMode() { v.globalFill = !v.globalFill }
func (v *canvasView) toggleGrid()     { v.grid = !v.grid }
func (v *canvasView) toggleHalf()     { v.lowerHalf = !v.lowerHalf }

func (v *canvasView) cycleMirror() {
	modes := []px.Symmetry{{}, {Horizontal: true}, {Vertical: true}, {Horizontal: true, Vertical: true}}
	names := []string{"off", "left and right", "top and bottom", "four ways"}
	for i, mode := range modes {
		if mode == v.symmetry {
			next := (i + 1) % len(modes)
			v.symmetry = modes[next]
			v.say("Mirror %s", names[next])
			return
		}
	}
}

func (v *canvasView) undo() {
	if v.anchor != nil {
		v.cancelInteraction()
		v.say("Cancelled the shape in progress")
		return
	}
	v.cancelInteraction()
	v.outsideChange = false
	if !v.doc.Buffer().Undo() {
		v.say("Nothing to undo")
		return
	}
	if v.outsideChange && !v.closed {
		v.say("Undid a change outside the drawing")
	}
}

func (v *canvasView) redo() {
	v.cancelInteraction()
	v.outsideChange = false
	if !v.doc.Buffer().Redo() {
		v.say("Nothing to redo")
		return
	}
	if v.outsideChange && !v.closed {
		v.say("Redid a change outside the drawing")
	}
}

func (v *canvasView) apply(operation func(c *px.Canvas) px.Rect) {
	v.keepColours(func() { v.ed.Apply(operation) })
	v.commit()
}

func (v *canvasView) selectAll() {
	v.setTool(toolSelect)
	v.ed.SelectAll()
	v.commit()
}

func (v *canvasView) deselect() {
	v.ed.Deselect()
	v.commit()
}

func clipText(clip *px.Canvas) string {
	return strings.Join(px.FencedBlock(clip), "\n") + "\n"
}

func (v *canvasView) copy() {
	clip := v.ed.Copy()
	if clip == nil {
		clip = v.composite().Clone()
		clip.Meta = nil
	}
	v.p.h.CopyText(clipText(clip))
	v.say("Copied %s", v.sizeLabel(clip.Width(), clip.Height()))
}

func (v *canvasView) cut() {
	clip := v.ed.Cut()
	if clip == nil {
		return
	}
	v.p.h.CopyText(clipText(clip))
	v.commit()
	v.say("Cut %s", v.sizeLabel(clip.Width(), clip.Height()))
}

func parseClip(text string) (*px.Canvas, bool) {
	lines := strings.Split(strings.ReplaceAll(text, "\r\n", "\n"), "\n")
	body := lines
	if blocks := px.FindBlocks(lines); len(blocks) > 0 {
		body = blocks[0].Body(lines)
	}
	hasSize := false
	for _, line := range body {
		hasSize = hasSize || strings.HasPrefix(strings.TrimSpace(line), "size:")
	}
	if !hasSize {
		return nil, false
	}
	canvas, err := px.ParseLines(body)
	return canvas, err == nil
}

func (v *canvasView) pasteClipboard() { v.pasteText(v.p.h.ClipboardText()) }

func (v *canvasView) pasteText(text string) {
	clip, ok := parseClip(text)
	if !ok {
		v.p.h.Toast(plugin.ToastWarn, "The clipboard does not hold a drawing")
		return
	}
	v.cancelInteraction()
	at := px.Point{X: max(0, v.origin.X), Y: max(0, v.origin.Y)}
	if v.cursorShown {
		at = v.cursor
	}
	v.setTool(toolSelect)
	v.keepColours(func() { v.ed.Paste(clip, at) })
	v.commit()
	if c := v.ed.Canvas(); clip.Width() > c.Width() || clip.Height() > c.Height() {
		v.p.h.Toast(plugin.ToastWarn, fmt.Sprintf("Pasted %s into a %s canvas: what hangs over the edge is cut off when you deselect. Undo and Resize Canvas first to keep it all.",
			v.sizeLabel(clip.Width(), clip.Height()), v.sizeLabel(c.Width(), c.Height())))
		return
	}
	v.say("Pasted %s, drag or use the arrows to place it", v.sizeLabel(clip.Width(), clip.Height()))
}

func (v *canvasView) deleteSelection() {
	v.ed.DeleteSelection()
	v.commit()
}

func (v *canvasView) flip(horizontal bool) {
	v.ed.FlipSelection(horizontal)
	v.commit()
}

func (v *canvasView) rotate(clockwise bool) {
	v.ed.RotateSelection(clockwise)
	v.commit()
}

func (v *canvasView) cropToSelection() {
	v.ed.CropToSelection()
	v.origin = px.Point{}
	v.commit()
}

func (v *canvasView) toggleTransparentPaste() {
	v.ed.SetTransparentPaste(!v.ed.TransparentPaste())
	v.commit()
}

func (v *canvasView) cropToContent() {
	if v.composite().ContentBounds().Empty() {
		v.say("The canvas is empty, nothing to crop to")
		return
	}
	v.apply((*px.Canvas).CropToContent)
}

func (v *canvasView) scaleDouble() {
	c := v.composite()
	if c.Width()*2 > maxCanvasSide || c.Height()*2 > maxCanvasSide {
		v.p.h.Toast(plugin.ToastWarn, fmt.Sprintf("Scale 2× would make %s, and drawings stop at %d pixels a side",
			v.sizeLabel(c.Width()*2, c.Height()*2), maxCanvasSide))
		return
	}
	v.apply((*px.Canvas).ScaleDouble)
	c = v.composite()
	v.say("Scaled to %s", v.sizeLabel(c.Width(), c.Height()))
}

func (v *canvasView) scaleHalf() {
	c := v.composite()
	if c.Width() < 2 && c.Height() < 2 {
		v.say("The canvas cannot get any smaller")
		return
	}
	v.apply((*px.Canvas).ScaleHalf)
	c = v.composite()
	v.say("Scaled to %s", v.sizeLabel(c.Width(), c.Height()))
}

func (v *canvasView) clear() { v.apply((*px.Canvas).Clear) }

func (v *canvasView) removeUnusedColours() {
	removed := 0
	v.apply(func(c *px.Canvas) px.Rect {
		removed = c.RemoveUnusedColours()
		return px.Rect{}
	})
	v.say("Removed %s", plural(removed, "unused colour"))
}

func (v *canvasView) addColour(colour px.RGB) {
	if index, found := v.composite().FindColour(colour); found {
		v.primary = index
		v.revealColour(index)
		v.say("%s is already in the palette", px.Hex(colour))
		return
	}
	added, ok := uint8(0), false
	v.apply(func(c *px.Canvas) px.Rect {
		added, ok = c.AddColour(colour)
		return px.Rect{}
	})
	if !ok {
		v.p.h.Toast(plugin.ToastWarn, "The palette is full")
		return
	}
	v.primary = added
	v.revealColour(added)
}

func (v *canvasView) recolour(index uint8, colour px.RGB) {
	v.apply(func(c *px.Canvas) px.Rect {
		c.SetColour(index, colour)
		return c.Bounds()
	})
}

func (v *canvasView) replaceColour(from, to uint8) {
	v.apply(func(c *px.Canvas) px.Rect { return c.ReplaceColour(from, to) })
}

func (v *canvasView) remapPalette(colours []px.RGB) {
	v.apply(func(c *px.Canvas) px.Rect { return c.RemapPalette(colours) })
}
