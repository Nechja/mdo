package testplugin

import (
	"fmt"

	"mdoffice/internal/core/theme"
	"mdoffice/internal/plugin"
	"mdoffice/internal/ui/draw"
)

func (p *Plugin) registerOverlays() {
	p.command("overlay-modal", "Open a Modal Overlay", p.openModalOverlay)
	p.command("overlay-cursor", "Open an Overlay at the Cursor", p.openCursorOverlay)
	p.command("overlay-point", "Open an Overlay at a Point", p.openPointOverlay)
	p.command("overlay-measured", "Open a Self-sizing Overlay", p.openMeasuredOverlay)
	p.command("overlay-draft", "Open an Overlay That Confirms Before Closing", p.openDraftOverlay)
}

type counterOverlay struct {
	p              *Plugin
	handle         plugin.OverlayHandle
	spaces         int
	pasted         string
	clickX, clickY int
	clicked        bool
}

func (p *Plugin) openModalOverlay() {
	body := &counterOverlay{p: p}
	body.handle = p.h.OpenOverlay(plugin.Overlay{
		Component: body, Title: "Test Overlay", Width: 44, Height: 5, Modal: true,
		OnClose: func() { p.events.add("modal overlay closed") },
	})
}

func (o *counterOverlay) Draw(c draw.Canvas, focused bool) {
	text := c.StyleOn(theme.Text, theme.Dialog)
	muted := c.StyleOn(theme.TextMuted, theme.Dialog)
	w, h := c.Size()
	click := "Click: none"
	if o.clicked {
		click = fmt.Sprintf("Click: %d,%d", o.clickX, o.clickY)
	}
	c.TextTruncated(1, 0, w-2, fmt.Sprintf("Space pressed %d times", o.spaces), text)
	c.TextTruncated(1, 1, w-2, "Pasted: "+o.pasted, text)
	c.TextTruncated(1, 2, w-2, click, text)
	c.TextTruncated(1, 3, w-2, fmt.Sprintf("Body is %d×%d", w, h), muted)
	c.TextTruncated(1, h-1, w-2, "Space counts · g grows · x closes · Esc cancels", muted)
}

func (o *counterOverlay) HandleKey(e plugin.KeyEvent) bool {
	switch {
	case e.Key == "space":
		o.spaces++
	case e.Text == "g":
		o.handle.Resize(60, 9)
	case e.Text == "x":
		o.handle.Close()
	default:
		return false
	}
	return true
}

func (o *counterOverlay) HandleMouse(e plugin.MouseEvent) bool {
	if e.Action != draw.MousePress {
		return false
	}
	o.clickX, o.clickY, o.clicked = e.X, e.Y, true
	return true
}

func (o *counterOverlay) HandlePaste(text string) bool {
	o.pasted = text
	return true
}

func (o *counterOverlay) Close() { o.p.events.add("modal overlay component released") }

type labelOverlay struct{ lines []string }

func (l labelOverlay) Draw(c draw.Canvas, focused bool) {
	text := c.StyleOn(theme.Text, theme.Dialog)
	for y, line := range l.lines {
		c.TextTruncated(1, y, c.Width()-2, line, text)
	}
}

func (labelOverlay) HandleKey(plugin.KeyEvent) bool     { return false }
func (labelOverlay) HandleMouse(plugin.MouseEvent) bool { return false }

func (l labelOverlay) measure(maxW, maxH int) (w, h int) {
	for _, line := range l.lines {
		w = max(w, draw.TextWidth(line)+2)
	}
	return min(w, maxW), min(len(l.lines), maxH)
}

func (p *Plugin) openCursorOverlay() {
	p.h.OpenOverlay(plugin.Overlay{
		Component: labelOverlay{lines: []string{"Anchored at the cursor"}},
		Width:     24, Height: 1, Anchor: plugin.AnchorCursor,
		OnClose: func() { p.events.add("cursor overlay closed") },
	})
}

const pointOverlayX, pointOverlayY = 30, 12

func (p *Plugin) openPointOverlay() {
	p.h.OpenOverlay(plugin.Overlay{
		Component: labelOverlay{lines: []string{"Anchored at a point"}},
		Width:     21, Height: 1, Anchor: plugin.AnchorPoint, X: pointOverlayX, Y: pointOverlayY, Borderless: true,
	})
}

func (p *Plugin) openMeasuredOverlay() {
	body := labelOverlay{lines: []string{"This overlay", "measures its own content", "and is exactly that large."}}
	p.h.OpenOverlay(plugin.Overlay{Component: body, Title: "Measured", Measure: body.measure, Modal: true})
}

type draftOverlay struct {
	p      *Plugin
	handle plugin.OverlayHandle
	asked  bool
}

func (p *Plugin) openDraftOverlay() {
	body := &draftOverlay{p: p}
	body.handle = p.h.OpenOverlay(plugin.Overlay{Component: body, Title: "Draft", Width: 40, Height: 2, Modal: true})
}

func (d *draftOverlay) Draw(c draw.Canvas, focused bool) {
	text := c.StyleOn(theme.Text, theme.Dialog)
	c.TextTruncated(1, 0, c.Width()-2, "An unsaved draft lives here.", text)
	if d.asked {
		c.TextTruncated(1, 1, c.Width()-2, "Press Esc again to discard it.", c.Style(theme.DiagWarning).Over(text))
	}
}

func (d *draftOverlay) HandleKey(plugin.KeyEvent) bool     { return false }
func (d *draftOverlay) HandleMouse(plugin.MouseEvent) bool { return false }

func (d *draftOverlay) Cancel() {
	if !d.asked {
		d.asked = true
		return
	}
	d.p.events.add("draft discarded")
	d.handle.Close()
}
