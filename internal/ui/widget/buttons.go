package widget

import (
	"mdoffice/internal/core/theme"
	"mdoffice/internal/plugin"
	"mdoffice/internal/ui/draw"
)

type Buttons struct {
	Items        []plugin.Button
	OnPress      func(index int)
	SpaceIgnored bool
	Gap          int

	focused int
}

const (
	buttonPadding = 2
	buttonGap     = 2
)

func (b *Buttons) gap() int {
	if b.Gap > 0 {
		return b.Gap
	}
	return buttonGap
}

func (b *Buttons) Focused() int { return draw.Clamp(b.focused, 0, len(b.Items)-1) }

func (b *Buttons) SetFocused(i int) { b.focused = draw.Clamp(i, 0, len(b.Items)-1) }

func (b *Buttons) Width() int { return b.widthWith(buttonPadding) }

func (b *Buttons) widthWith(padding int) int {
	total := 0
	gap := b.gap()
	for i, item := range b.Items {
		if i > 0 {
			total += gap
		}
		total += draw.TextWidth(item.Label) + 2*padding
	}
	return total
}

func (b *Buttons) paddingFor(width int) int {
	for padding := buttonPadding; padding > 0; padding-- {
		if b.widthWith(padding) <= width {
			return padding
		}
	}
	return 0
}

func (b *Buttons) startFor(width, padding int) int {
	if total := b.widthWith(padding); total <= width {
		return width - total
	}
	end := 0
	gap := b.gap()
	for i, item := range b.Items[:b.Focused()+1] {
		if i > 0 {
			end += gap
		}
		end += draw.TextWidth(item.Label) + 2*padding
	}
	return min(0, width-end)
}

func (b *Buttons) press(i int) {
	if i < 0 || i >= len(b.Items) {
		return
	}
	b.focused = i
	if b.OnPress != nil {
		b.OnPress(i)
	}
}

func (b *Buttons) cycle(step int) {
	n := len(b.Items)
	b.focused = (b.Focused() + step + n) % n
}

func (b *Buttons) mnemonicTarget(letter rune) (int, bool) {
	target, matches := -1, 0
	for i, item := range b.Items {
		if !item.Danger && hasMnemonic(item.Label, letter) {
			target = i
			matches++
		}
	}
	return target, matches == 1
}

func (b *Buttons) HandleKey(e plugin.KeyEvent) bool {
	if len(b.Items) == 0 {
		return false
	}
	switch e.Key {
	case "left", "shift+tab":
		b.cycle(-1)
	case "right", "tab":
		b.cycle(1)
	case "space":
		if b.SpaceIgnored {
			return false
		}
		b.press(b.Focused())
	case "enter":
		b.press(b.Focused())
	default:
		letter, ok := typedLetter(e)
		if !ok {
			return false
		}
		target, unique := b.mnemonicTarget(letter)
		if !unique {
			return false
		}
		b.press(target)
	}
	return true
}

func (b *Buttons) style(c draw.Canvas, item plugin.Button, focused bool) draw.Style {
	danger := c.Style(theme.ButtonDanger)
	switch {
	case item.Danger && focused && danger.BG.Set:
		return danger
	case item.Danger && focused:
		return danger.With(draw.Reverse)
	case item.Danger && danger.BG.Set:
		return c.Style(theme.Button).WithFG(danger.BG).With(draw.Bold)
	case item.Danger:
		return danger
	case focused:
		return c.Style(theme.ButtonFocused)
	}
	return c.Style(theme.Button)
}

func (b *Buttons) Draw(c draw.Canvas, focused bool) {
	w, h := c.Size()
	if w <= 0 || h <= 0 {
		return
	}
	padding := b.paddingFor(w)
	x := b.startFor(w, padding)
	gap := b.gap()
	for i, item := range b.Items {
		bw := draw.TextWidth(item.Label) + 2*padding
		rect := draw.Rect{X: x, W: bw, H: 1}
		st := b.style(c, item, focused && i == b.Focused())
		c.Fill(rect, st)
		c.TextTruncated(x+padding, 0, w-x-padding, item.Label, st)
		c.OnMouse(rect, b.mouseHandler(i))
		x += bw + gap
	}
}

func (b *Buttons) mouseHandler(i int) draw.MouseHandler {
	return func(e draw.MouseEvent) {
		switch {
		case e.Action == draw.MouseHover && i < len(b.Items):
			b.focused = i
		case e.Action == draw.MousePress && e.Button == draw.ButtonLeft:
			b.press(i)
		}
	}
}
