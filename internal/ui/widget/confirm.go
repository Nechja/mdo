package widget

import (
	"mdoffice/internal/core/theme"
	"mdoffice/internal/icons"
	"mdoffice/internal/plugin"
	"mdoffice/internal/ui/draw"
)

const (
	confirmMinWidth   = 36
	confirmNarrowText = 58
	confirmWideText   = 76
)

type Confirm struct {
	opts    plugin.ConfirmOptions
	close   func()
	buttons Buttons
	closed  bool
}

var _ Body = (*Confirm)(nil)

func NewConfirm(o plugin.ConfirmOptions, close func()) *Confirm {
	c := &Confirm{opts: o, close: close}
	c.buttons.Items = o.Buttons
	if len(c.buttons.Items) == 0 {
		c.buttons.Items = []plugin.Button{{Label: "OK", Default: true}}
	}
	c.buttons.SetFocused(safeDefault(c.buttons.Items))
	c.buttons.OnPress = c.choose
	return c
}

func safeDefault(items []plugin.Button) int {
	safe := -1
	for i, button := range items {
		if button.Default && !button.Danger {
			return i
		}
		if safe < 0 && !button.Danger {
			safe = i
		}
	}
	return max(safe, 0)
}

func (c *Confirm) Buttons() *Buttons { return &c.buttons }

func (c *Confirm) choose(index int) {
	if c.closed {
		return
	}
	c.closed = true
	if c.close != nil {
		c.close()
	}
	if c.opts.OnChoice != nil {
		c.opts.OnChoice(index)
	}
}

func (c *Confirm) HandleKey(e plugin.KeyEvent) bool {
	if e.Key == "esc" {
		c.choose(plugin.ConfirmCancelled)
		return true
	}
	return c.buttons.HandleKey(e)
}

func (c *Confirm) HandleMouse(plugin.MouseEvent) bool { return false }

func (c *Confirm) Measure(maxW, maxH int) (w, h int) {
	natural := widestLine(WrapText(c.opts.Message, confirmTextWidth(c.opts.Message, maxW-2)))
	w = max(confirmMinWidth, natural+2, c.buttons.Width()+2)
	w = max(0, min(maxW, w))
	lines := WrapText(c.opts.Message, max(1, w-2))
	return w, max(0, min(maxH, len(lines)+2))
}

func confirmTextWidth(message string, room int) int {
	best, fewest := confirmNarrowText, len(WrapText(message, confirmNarrowText))
	for width := confirmNarrowText + 1; width <= min(confirmWideText, room) && fewest > 1; width++ {
		if n := len(WrapText(message, width)); n < fewest {
			best, fewest = width, n
		}
	}
	return best
}

func (c *Confirm) Draw(cv draw.Canvas, focused bool) {
	w, h := cv.Size()
	if w <= 0 || h <= 0 {
		return
	}
	surface := cv.Style(theme.Dialog)
	cv.Fill(cv.Bounds(), surface)
	lines := WrapText(c.opts.Message, max(1, w-2))
	lines = clampLines(lines, max(0, h-2), w-2, cv.Icon(icons.Ellipsis))
	for y, line := range lines {
		cv.Text(1, y, line, surface)
	}
	c.buttons.Draw(cv.Sub(draw.Rect{X: 1, Y: h - 1, W: w - 2, H: 1}), focused)
}
