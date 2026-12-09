package export

import (
	"fmt"
	"strconv"

	"mdoffice/internal/core/theme"
	"mdoffice/internal/icons"
	"mdoffice/internal/plugin"
	"mdoffice/internal/ui/draw"
	"mdoffice/internal/ui/widget"
)

const (
	chooserWidth       = 54
	chooserFooterLines = 4
)

type chooser struct {
	p       *Plugin
	list    *widget.List
	handle  plugin.OverlayHandle
	themed  string
	chrome  string
	start   func(format)
	choices []choice
}

type choice struct {
	format  format
	command string
	label   string
	hint    string
	about   string
	pdf     bool
}

var slideExports = []choice{
	{command: "deck.export-pdf", label: "Slides (PDF)", hint: ".pdf", about: "One landscape page per slide.", pdf: true},
	{command: "deck.export-html", label: "Slides (HTML)", hint: ".html", about: "The presentation in a browser, F for full screen."},
}

func (c *chooser) keyHints() string {
	return "Enter export · 1-" + strconv.Itoa(min(len(c.choices), 9)) + " quick pick · Esc cancel"
}

func (p *Plugin) openChooser() {
	doc := p.h.ActiveDocument()
	if doc == nil {
		return
	}
	p.choose("Export "+doc.Name(), p.start, p.preferredExports()...)
}

func (p *Plugin) preferredExports() []choice {
	preferred := map[string]bool{}
	for _, c := range p.h.Commands() {
		if c.Preferred != nil && c.Preferred() && p.h.CommandEnabled(c.ID) {
			preferred[c.ID] = true
		}
	}
	var out []choice
	for _, e := range slideExports {
		if preferred[e.command] {
			out = append(out, e)
		}
	}
	return out
}

func (p *Plugin) choose(title string, start func(format), first ...choice) {
	c := &chooser{p: p, list: widget.NewList(), themed: p.h.Theme().Name, chrome: p.browser(), start: start}
	c.choices = append(c.choices, first...)
	for _, f := range formats {
		c.choices = append(c.choices, choice{format: f, label: f.label, hint: f.ext})
	}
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
	rows := make([]widget.Row, len(c.choices))
	for i, ch := range c.choices {
		number := "   "
		if i < 9 {
			number = strconv.Itoa(i+1) + "  "
		}
		rows[i] = widget.Row{Label: number + ch.label, Hint: ch.hint, Data: ch}
		f := ch.format
		rows[i].Icon = glyphs.Glyph(f.icon)
		if ch.command != "" {
			rows[i].Icon = glyphs.Glyph(icons.Deck)
		} else if f.copies() {
			rows[i].Hint = "clipboard"
		}
		if c.needsChrome(ch) {
			rows[i].Disabled = true
			rows[i].Hint = "needs Chrome"
		}
	}
	return rows
}

func (c *chooser) measure(maxW, maxH int) (w, h int) {
	return min(maxW, chooserWidth), min(maxH, len(c.choices)+chooserFooterLines)
}

func (c *chooser) accept(index int) {
	ch := c.choices[index]
	c.handle.Close()
	if ch.command != "" {
		c.p.h.RunCommand(ch.command)
		return
	}
	c.start(ch.format)
}

func (c *chooser) needsChrome(ch choice) bool {
	return c.chrome == "" && (ch.pdf || ch.command == "" && ch.format.kind == formatPDF)
}

func (c *chooser) describe(ch choice) (text string, warning bool) {
	if c.needsChrome(ch) {
		return "PDF needs Chrome or Chromium on your PATH.", true
	}
	if ch.command != "" {
		return ch.about, false
	}
	f := ch.format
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
	listH := max(1, min(len(c.choices), h-chooserFooterLines))
	c.list.Draw(cv.Sub(draw.Rect{W: w, H: listH}), focused)
	row, ok := c.list.SelectedRow()
	if !ok || h < listH+2 {
		return
	}
	text, warning := c.describe(row.Data.(choice))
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
		cv.TextTruncated(1, h-1, w-2, cv.Icons().Label(c.keyHints()), muted)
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
	if len(e.Text) == 1 && e.Text[0] >= '1' && int(e.Text[0]-'1') < len(c.choices) {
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
