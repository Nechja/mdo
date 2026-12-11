package themestudio

import (
	"mdoffice/internal/core/theme"
	"mdoffice/internal/plugin"
	"mdoffice/internal/ui/draw"
)

type buttonFlow struct {
	items   []plugin.Button
	focused int
	onPress func(i int)
}

const flowGap = 1

func (f *buttonFlow) rows(width int) (rows [][]int, padding int) {
	fewest := len(f.rowsWith(width, 1))
	for padding = 2; padding > 0; padding-- {
		if rows = f.rowsWith(width, padding); len(rows) <= fewest {
			break
		}
	}
	if len(rows) > 2 {
		return f.rowsWith(width, 0), 0
	}
	return rows, padding
}

func (f *buttonFlow) rowsWith(width, padding int) [][]int {
	var rows [][]int
	used := 0
	for i, item := range f.items {
		w := draw.TextWidth(item.Label) + 2*padding
		if len(rows) == 0 || used+flowGap+w > width {
			rows = append(rows, nil)
			used = -flowGap
		}
		rows[len(rows)-1] = append(rows[len(rows)-1], i)
		used += flowGap + w
	}
	return rows
}

func (f *buttonFlow) height(width int) int {
	rows, _ := f.rows(width)
	return len(rows)
}

func (f *buttonFlow) clamp() { f.focused = draw.Clamp(f.focused, 0, len(f.items)-1) }

func (f *buttonFlow) key(e plugin.KeyEvent, width int) bool {
	f.clamp()
	n := len(f.items)
	if n == 0 {
		return false
	}
	switch e.Key {
	case "left":
		f.focused = (f.focused - 1 + n) % n
	case "right":
		f.focused = (f.focused + 1) % n
	case "up", "down":
		return f.vertical(e.Key == "down", width)
	case "enter", "space":
		f.onPress(f.focused)
	default:
		return false
	}
	return true
}

func (f *buttonFlow) vertical(down bool, width int) bool {
	rows, _ := f.rows(width)
	for r, row := range rows {
		for at, index := range row {
			if index != f.focused {
				continue
			}
			target := r - 1
			if down {
				target = r + 1
			}
			if target < 0 || target >= len(rows) {
				return false
			}
			f.focused = rows[target][min(at, len(rows[target])-1)]
			return true
		}
	}
	return false
}

func buttonStyle(c draw.Canvas, item plugin.Button, focused bool) draw.Style {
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

func (f *buttonFlow) draw(c draw.Canvas, focused bool) {
	f.clamp()
	width := c.Width()
	rows, padding := f.rows(width)
	for y, row := range rows {
		total := -flowGap
		for _, index := range row {
			total += flowGap + draw.TextWidth(f.items[index].Label) + 2*padding
		}
		x := max(0, width-total)
		for _, index := range row {
			item := f.items[index]
			w := draw.TextWidth(item.Label) + 2*padding
			rect := draw.Rect{X: x, Y: y, W: w, H: 1}
			st := buttonStyle(c, item, focused && index == f.focused)
			c.Fill(rect, st)
			c.TextTruncated(x+padding, y, width-x-padding, item.Label, st)
			target := index
			c.OnMouse(rect, func(e draw.MouseEvent) {
				if e.Action == draw.MousePress && e.Button == draw.ButtonLeft {
					f.onPress(target)
				}
			})
			x += w + flowGap
		}
	}
}
