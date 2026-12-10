package pixels

import (
	"strings"
	"unicode/utf8"

	px "mdoffice/internal/core/pixels"
	"mdoffice/internal/core/theme"
	"mdoffice/internal/icons"
	"mdoffice/internal/plugin"
	"mdoffice/internal/ui/draw"
)

const (
	chooserWidth   = 52
	chooserRows    = 10
	chooserStripes = 22
)

type paletteChooser struct {
	choices   []paletteChoice
	highlight func(choice paletteChoice)
	accept    func(choice paletteChoice)
	cancel    func()

	handle   plugin.OverlayHandle
	query    string
	selected int
	top      int
}

func (c *paletteChooser) size() (width, height int) {
	return chooserWidth, min(len(c.choices), chooserRows) + 1
}

func (c *paletteChooser) open(h plugin.Host, o plugin.Overlay) {
	o.Component = c
	o.Width, o.Height = c.size()
	c.handle = h.OpenOverlay(o)
	c.notify()
}

func (c *paletteChooser) matches() []paletteChoice {
	if c.query == "" {
		return c.choices
	}
	var out []paletteChoice
	for _, choice := range c.choices {
		if strings.Contains(strings.ToLower(choice.name), strings.ToLower(c.query)) {
			out = append(out, choice)
		}
	}
	return out
}

func (c *paletteChooser) current() (paletteChoice, bool) {
	matches := c.matches()
	if len(matches) == 0 {
		return paletteChoice{}, false
	}
	c.selected = max(0, min(c.selected, len(matches)-1))
	return matches[c.selected], true
}

func (c *paletteChooser) notify() {
	if c.highlight == nil {
		return
	}
	choice, _ := c.current()
	c.highlight(choice)
}

func (c *paletteChooser) move(delta int) {
	if count := len(c.matches()); count > 0 {
		c.selected = (c.selected + delta + count) % count
		c.notify()
	}
}

func (c *paletteChooser) setQuery(query string) {
	c.query, c.selected, c.top = query, 0, 0
	c.notify()
}

func (c *paletteChooser) choose() {
	choice, ok := c.current()
	if !ok {
		return
	}
	c.handle.Close()
	c.accept(choice)
}

func choiceColours(choice paletteChoice) []px.RGB {
	if choice.colours != nil {
		return choice.colours
	}
	var colours []px.RGB
	for _, entry := range px.DefaultPalette() {
		if !entry.Transparent {
			colours = append(colours, entry.Colour)
		}
	}
	return colours
}

func (c *paletteChooser) Draw(cv draw.Canvas, focused bool) {
	surface := cv.Style(theme.Dialog)
	muted := cv.StyleOn(theme.TextMuted, theme.Dialog)
	w, h := cv.Size()
	cv.Fill(cv.Bounds(), surface)
	x := 1 + cv.Text(1, 0, cv.Icon(icons.Search), muted) + 1
	if c.query == "" {
		cv.TextTruncated(x, 0, w-x-1, "Type to filter, Enter picks", muted)
	} else {
		cv.TextTruncated(x, 0, w-x-1, c.query, cv.StyleOn(theme.Text, theme.Dialog))
	}
	matches := c.matches()
	if len(matches) == 0 {
		cv.TextTruncated(1, 1, w-2, "No palette matches", muted)
		return
	}
	rows := h - 1
	c.selected = max(0, min(c.selected, len(matches)-1))
	c.top = max(min(c.top, c.selected), c.selected-rows+1)
	for row := 0; row < rows && c.top+row < len(matches); row++ {
		c.drawChoice(cv, row+1, matches[c.top+row], c.top+row == c.selected)
	}
}

func (c *paletteChooser) drawChoice(cv draw.Canvas, y int, choice paletteChoice, selected bool) {
	w := cv.Width()
	st := cv.Style(theme.PickerItem)
	if selected {
		st = cv.Style(theme.PickerItemSelected)
	}
	cv.Fill(draw.Rect{Y: y, W: w, H: 1}, st)
	colours := choiceColours(choice)
	cell := max(1, min(2, chooserStripes/max(1, len(colours))))
	shown := min(len(colours), chooserStripes/cell)
	start := w - 1 - chooserStripes
	cv.TextTruncated(1, y, start-2, choice.name, st)
	for i := 0; i < shown; i++ {
		cv.Fill(draw.Rect{X: start + i*cell, Y: y, W: cell, H: 1}, draw.Style{BG: rgb(colours[i])})
	}
}

func (c *paletteChooser) HandleKey(e plugin.KeyEvent) bool {
	switch e.Key {
	case "esc":
		c.handle.Close()
		if c.cancel != nil {
			c.cancel()
		}
	case "enter":
		c.choose()
	case "up":
		c.move(-1)
	case "down", "tab":
		c.move(1)
	case "backspace":
		if c.query != "" {
			_, size := utf8.DecodeLastRuneInString(c.query)
			c.setQuery(c.query[:len(c.query)-size])
		}
	default:
		if e.Text != "" {
			c.setQuery(c.query + e.Text)
		}
	}
	return true
}

func (c *paletteChooser) HandleMouse(e plugin.MouseEvent) bool {
	index := c.top + e.Y - 1
	if e.Y < 1 || index >= len(c.matches()) {
		return true
	}
	switch e.Action {
	case draw.MouseHover:
		if index != c.selected {
			c.selected = index
			c.notify()
		}
	case draw.MousePress:
		c.selected = index
		c.choose()
	case draw.MouseWheel:
		c.move(e.WheelY)
	}
	return true
}

func (c *paletteChooser) HandlePaste(text string) bool {
	c.setQuery(c.query + strings.TrimSpace(text))
	return true
}
