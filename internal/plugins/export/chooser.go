package export

import (
	"fmt"
	"slices"
	"strconv"
	"strings"

	"mdoffice/internal/core/theme"
	"mdoffice/internal/icons"
	"mdoffice/internal/plugin"
	"mdoffice/internal/ui/draw"
	"mdoffice/internal/ui/widget"
)

const (
	chooserWidth       = 54
	chooserFooterLines = 5
	optionSlidesStyle  = "slides_pdf_style"
	slidesLight        = "light"
	slidesTheme        = "theme"
)

type chooser struct {
	p       *Plugin
	list    *widget.List
	handle  plugin.OverlayHandle
	title   string
	themed  string
	chrome  string
	start   func(format)
	choices []choice
	query   string
	refused bool
}

type choice struct {
	format  format
	command string
	label   string
	hint    string
	about   string
	pdf     bool
	key     int
}

const optionLastFormat = "last_format"

var slideExports = []choice{
	{command: "deck.export-pdf", label: "Slides (PDF)", hint: ".pdf", about: "One landscape page per slide.", pdf: true},
	{command: "deck.export-html", label: "Slides (HTML)", hint: ".html", about: "The presentation in a browser, F for full screen."},
}

func (ch choice) id() string {
	if ch.command != "" {
		return ch.command
	}
	return ch.format.command
}

func (c *chooser) keyHints() string {
	if c.refused {
		return "Pick another format · Esc cancel"
	}
	if c.query != "" {
		return "Find: " + c.query + " · Enter export · Esc clear"
	}
	if c.onSlidesPDF() {
		return "Enter export · Space style · Esc cancel"
	}
	if c.onPDF() {
		return "Enter export · ← → paper · Space style · Esc cancel"
	}
	return "Enter export · 1-" + strconv.Itoa(c.lastKey()) + " pick · type to find · Esc cancel"
}

func (c *chooser) lastKey() int {
	last := 0
	for _, ch := range c.choices {
		last = max(last, ch.key)
	}
	return last
}

const noFormat formatKind = -1

func (p *Plugin) openChooser(at formatKind) {
	doc := p.h.ActiveDocument()
	if doc == nil {
		return
	}
	p.choose("Export "+doc.Name(), p.start, at, p.preferredExports()...)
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

func (p *Plugin) choose(title string, start func(format), at formatKind, first ...choice) {
	c := &chooser{p: p, list: widget.NewList(), title: title, themed: p.h.Theme().Name, chrome: p.browser(), start: start}
	c.choices = append(c.choices, first...)
	for _, f := range formats {
		c.choices = append(c.choices, choice{format: f, label: f.label, hint: f.ext})
	}
	for i := range c.choices {
		c.choices[i].key = i + 1
	}
	c.list.AcceptOnClick = true
	c.list.OnAccept = c.accept
	c.list.SetRows(c.rows())
	c.list.SetSelected(c.remembered())
	if at == formatPDF {
		c.list.SetSelected(c.firstPDF())
	}
	c.open()
}

func (c *chooser) open() {
	c.handle = c.p.h.OpenOverlay(plugin.Overlay{
		Component: c, Title: c.title, Modal: true, Anchor: plugin.AnchorCenter,
		Measure: c.measure,
	})
}

func (c *chooser) rows() []widget.Row {
	glyphs := c.p.h.Icons()
	rows := make([]widget.Row, len(c.choices))
	for i, ch := range c.choices {
		number := "   "
		if ch.key > 0 && ch.key <= 9 {
			number = strconv.Itoa(ch.key) + "  "
		}
		rows[i] = widget.Row{Label: number + ch.label, Hint: ch.hint, Data: ch}
		f := ch.format
		rows[i].Icon = glyphs.Glyph(f.icon)
		if ch.command != "" {
			rows[i].Icon = glyphs.Glyph(icons.Deck)
		} else if f.copies() {
			rows[i].Hint = "clipboard"
		} else if f.kind == formatPDF {
			rows[i].Hint = c.p.pdfSettings()
		}
		if ch.pdf {
			rows[i].Hint = c.p.slidesPDFSettings()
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

func (c *chooser) remembered() int {
	last := c.p.stringOption(optionLastFormat, "")
	for i, ch := range c.choices {
		if last != "" && ch.id() == last && !c.needsChrome(ch) {
			return i
		}
	}
	return 0
}

func (c *chooser) firstPDF() int {
	for i, ch := range c.choices {
		if (ch.pdf || ch.command == "" && ch.format.kind == formatPDF) && !c.needsChrome(ch) {
			return i
		}
	}
	return c.list.Selected()
}

func (c *chooser) accept(index int) {
	c.handle.Close()
	c.run(c.choices[index])
}

func (c *chooser) refuseDisabled() bool {
	row, ok := c.list.SelectedRow()
	if !ok || !row.Disabled {
		return false
	}
	c.refused = true
	return true
}

func (c *chooser) changeFolder() {
	row, ok := c.list.SelectedRow()
	if !ok || row.Disabled {
		return
	}
	c.handle.Close()
	ch := row.Data.(choice)
	c.p.changeFolder(func() { c.run(ch) }, c.open)
}

func (c *chooser) run(ch choice) {
	if ch.id() != c.p.stringOption(optionLastFormat, "") {
		if err := c.p.h.SetOption(optionLastFormat, ch.id()); err != nil {
			c.p.h.Logf("export: saving %s: %v", optionLastFormat, err)
		}
	}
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
		return "Printed to PDF by Chrome, ready to share.", false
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
		cv.TextTruncated(1, h-3, w-2, cv.Icons().Label("f  Change folder · saving to "+c.p.folderShown()), muted)
	}
	if h >= listH+chooserFooterLines-1 {
		cv.TextTruncated(1, h-2, w-2, "b  Keep line breaks: "+onOff(c.p.keepBreaks()), muted)
	}
	if h >= listH+chooserFooterLines-2 {
		cv.TextTruncated(1, h-1, w-2, cv.Icons().Label(c.keyHints()), muted)
	}
}

func onOff(on bool) string {
	if on {
		return "on"
	}
	return "off"
}

func (c *chooser) onSlidesPDF() bool {
	row, ok := c.list.SelectedRow()
	return ok && row.Data.(choice).pdf
}

func (c *chooser) onPDF() bool {
	row, ok := c.list.SelectedRow()
	if !ok {
		return false
	}
	ch := row.Data.(choice)
	return ch.command == "" && ch.format.kind == formatPDF
}

func (c *chooser) changePDF(key, value string) {
	if err := c.p.h.SetOption(key, value); err != nil {
		c.p.h.Toast(plugin.ToastError, "Could not save the PDF choice: "+err.Error())
	}
	c.list.SetRows(c.rows())
}

func (c *chooser) HandleKey(e plugin.KeyEvent) bool {
	c.refused = false
	switch {
	case (e.Key == "space" || e.Text == " ") && c.query == "" && c.onSlidesPDF():
		c.changePDF(optionSlidesStyle, c.p.otherSlidesStyle())
		return true
	case e.Text == "f" && c.query == "":
		c.changeFolder()
		return true
	case (e.Key == "left" || e.Key == "right") && c.query == "" && c.onPDF():
		c.changePDF(optionPaper, c.p.otherPaper())
		return true
	case (e.Key == "space" || e.Text == " ") && c.query == "" && c.onPDF():
		c.changePDF(optionPDFStyle, c.p.otherPDFStyle())
		return true
	case e.Text == "b" && c.query == "":
		if err := c.p.h.SetOption("line_breaks", !c.p.keepBreaks()); err != nil {
			c.p.h.Toast(plugin.ToastError, "Could not save the line break choice: "+err.Error())
		}
		return true
	case len(e.Text) == 1 && e.Text[0] >= '1' && e.Text[0] <= '9':
		c.quickPick(int(e.Text[0] - '0'))
		return true
	case e.Key == "enter" && c.refuseDisabled():
		return true
	case e.Key == "esc" && c.query != "":
		c.query = ""
		return true
	case e.Key == "backspace" && c.query != "":
		c.find(c.query[:len(c.query)-1])
		return true
	case (e.Key == "space" || e.Text == " ") && c.query != "":
		c.find(c.query + " ")
		return true
	case len(e.Text) == 1 && e.Text[0] > ' ' && e.Text[0] < 0x7f:
		c.find(c.query + strings.ToLower(e.Text))
		return true
	}
	return c.list.HandleKey(e)
}

func (c *chooser) quickPick(key int) {
	for i, ch := range c.choices {
		if ch.key != key {
			continue
		}
		c.list.SetSelected(i)
		if !c.refuseDisabled() {
			c.accept(i)
		}
		return
	}
}

func (c *chooser) find(query string) {
	c.query = query
	if query == "" {
		return
	}
	for pass := range 3 {
		for i, ch := range c.choices {
			text := ch.label
			switch pass {
			case 0:
				text = strings.Join(ch.format.keywords, " ")
			case 2:
				about, _ := c.describe(ch)
				text += " " + ch.hint + " " + ch.format.title + " " + about
			}
			if c.selectIf(i, text, query, pass == 0) {
				return
			}
		}
	}
}

func (c *chooser) selectIf(index int, text, query string, asWord bool) bool {
	text = strings.ToLower(text)
	if asWord {
		if !slices.ContainsFunc(strings.Fields(text), func(w string) bool { return strings.HasPrefix(w, query) }) {
			return false
		}
	} else if !strings.Contains(text, query) {
		return false
	}
	c.list.SetSelected(index)
	return true
}

func (c *chooser) HandleMouse(plugin.MouseEvent) bool { return false }
