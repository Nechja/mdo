package export

import (
	"fmt"
	"strconv"

	"mdoffice/internal/core/theme"
	"mdoffice/internal/plugin"
	"mdoffice/internal/ui/draw"
	"mdoffice/internal/ui/widget"
)

const (
	chooserWidth       = 54
	chooserFooterLines = 4
)

type chooser struct {
	p      *Plugin
	list   *widget.List
	handle plugin.OverlayHandle
	themed string
	chrome string
	start  func(format)
}

func chooserKeyHints() string {
	return "Enter export · 1-" + strconv.Itoa(len(formats)) + " quick pick · Esc cancel"
}

func (p *Plugin) openChooser() {
	doc := p.h.ActiveDocument()
	if doc == nil {
		return
	}
	p.choose("Export "+doc.Name(), p.start)
}

func (p *Plugin) choose(title string, start func(format)) {
	c := &chooser{p: p, list: widget.NewList(), themed: p.h.Theme().Name, chrome: p.browser(), start: start}
	c.list.AcceptOnClick = true
	c.list.OnAccept = c.accept
	c.list.SetRows(c.rows())
	c.list.SetSelected(0)
	c.handle = p.h.OpenOverlay(plugin.Overlay{
		Component: c, Title: title, Modal: true, Anchor: plugin.AnchorCenter,
		Measure: c.measure,
	})
}

func (c *chooser) rows() []widget.Row {
	glyphs := c.p.h.Icons()
	rows := make([]widget.Row, len(formats))
	for i, f := range formats {
		rows[i] = widget.Row{Label: strconv.Itoa(i+1) + "  " + f.label, Hint: f.ext, Icon: glyphs.Glyph(f.icon), Data: f}
		if f.copies() {
			rows[i].Hint = "clipboard"
		}
		if f.kind == formatPDF && c.chrome == "" {
			rows[i].Disabled = true
			rows[i].Hint = "needs Chrome"
		}
	}
	return rows
}

func (c *chooser) measure(maxW, maxH int) (w, h int) {
	return min(maxW, chooserWidth), min(maxH, len(formats)+chooserFooterLines)
}

func (c *chooser) accept(index int) {
	f := formats[index]
	c.handle.Close()
	c.start(f)
}

func (c *chooser) describe(f format) (text string, warning bool) {
	switch f.kind {
	case formatHTML:
		return "One file in light colours on white paper.", false
	case formatThemeHTML:
		return "One self-contained file styled with " + c.themed + ".", false
	case formatNeutralHTML:
		return "Plain black text on white, no theme colours.", false
	case formatText:
		return fmt.Sprintf("Markup stripped, wrapped at %d columns.", c.p.wrapWidth()), false
	case formatPDF:
		if c.chrome == "" {
			return "PDF needs Chrome or Chromium on your PATH.", true
		}
		return "Printed to PDF by a headless browser.", false
	case formatCopyHTML:
		return "Puts the HTML markup on the clipboard.", false
	}
	return "Puts the plain text on the clipboard.", false
}

func (c *chooser) Draw(cv draw.Canvas, focused bool) {
	w, h := cv.Size()
	surface := cv.Style(theme.Dialog)
	cv.Fill(cv.Bounds(), surface)
	listH := max(1, min(len(formats), h-chooserFooterLines))
	c.list.Draw(cv.Sub(draw.Rect{W: w, H: listH}), focused)
	row, ok := c.list.SelectedRow()
	if !ok || h < listH+2 {
		return
	}
	text, warning := c.describe(row.Data.(format))
	st := cv.StyleOn(theme.Text, theme.Dialog)
	if warning {
		st = surface.WithFG(cv.Style(theme.GutterWarning).FG)
	}
	cv.TextTruncated(1, listH+1, w-2, text, st)
	muted := cv.StyleOn(theme.TextMuted, theme.Dialog)
	if h >= listH+chooserFooterLines {
		cv.TextTruncated(1, h-2, w-2, "b  Keep line breaks: "+onOff(c.p.keepBreaks()), muted)
	}
	if h >= listH+chooserFooterLines-1 {
		cv.TextTruncated(1, h-1, w-2, cv.Icons().Label(chooserKeyHints()), muted)
	}
}

func onOff(on bool) string {
	if on {
		return "on"
	}
	return "off"
}

func (c *chooser) HandleKey(e plugin.KeyEvent) bool {
	if e.Text == "b" {
		if err := c.p.h.SetOption("line_breaks", !c.p.keepBreaks()); err != nil {
			c.p.h.Toast(plugin.ToastError, "Could not save the line break choice: "+err.Error())
		}
		return true
	}
	if len(e.Text) == 1 && e.Text[0] >= '1' && int(e.Text[0]-'1') < len(formats) {
		index := int(e.Text[0] - '1')
		c.list.SetSelected(index)
		if !c.list.Rows()[index].Disabled {
			c.accept(index)
		}
		return true
	}
	return c.list.HandleKey(e)
}

func (c *chooser) HandleMouse(plugin.MouseEvent) bool { return false }
