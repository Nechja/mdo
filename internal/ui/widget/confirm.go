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
	density Density
	closed  bool
}

var _ Body = (*Confirm)(nil)

func NewConfirm(o plugin.ConfirmOptions, close func()) *Confirm {
	d := DefaultDensity()
	c := &Confirm{opts: o, close: close, density: d}
	c.buttons.Items = o.Buttons
	if len(c.buttons.Items) == 0 {
		c.buttons.Items = []plugin.Button{{Label: "OK", Default: true}}
	}
	c.buttons.Gap = d.ButtonGap
	c.buttons.SetFocused(safeDefault(c.buttons.Items))
	c.buttons.OnPress = c.choose
	return c
}

func (c *Confirm) SetDensity(d Density) {
	c.density = d
	c.buttons.Gap = d.ButtonGap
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

func (c *Confirm) padX(width int) int {
	want := max(1, c.density.DialogPadX)
	if width < 2*want+4 {
		return 1
	}
	return want
}

func (c *Confirm) padY(lineCount, height int) int {
	want := max(0, c.density.DialogPadY)
	if want > 0 && height >= lineCount+2+2*want {
		return want
	}
	return 0
}

func (c *Confirm) Measure(maxW, maxH int) (w, h int) {
	padX := c.padX(maxW)
	natural := widestLine(WrapText(c.opts.Message, confirmTextWidth(c.opts.Message, max(1, maxW-2*padX))))
	w = max(confirmMinWidth, natural+2*padX, c.buttons.Width()+2*padX)
	w = max(0, min(maxW, w))
	padX = c.padX(w)
	lines := WrapText(c.opts.Message, max(1, w-2*padX))
	padY := c.padY(len(lines), maxH)
	h = len(lines) + 2 + 2*padY
	return w, max(0, min(maxH, h))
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
	padX := c.padX(w)
	lines := WrapText(c.opts.Message, max(1, w-2*padX))
	padY := c.padY(len(lines), h)
	lines = clampLines(lines, max(0, h-2-2*padY), max(1, w-2*padX), cv.Icon(icons.Ellipsis))
	for y, line := range lines {
		cv.Text(padX, padY+y, line, surface)
	}
	c.buttons.Draw(cv.Sub(draw.Rect{X: padX, Y: h - 1 - padY, W: max(0, w-2*padX), H: 1}), focused)
}
