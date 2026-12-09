package themestudio

import (
	"mdoffice/internal/plugin"
	"mdoffice/internal/ui/draw"
)

type listBox struct {
	count      func() int
	selectable func(i int) bool
	onSelect   func(i int)
	onAccept   func(i int)
	onMove     func(from, to int) bool
	onFocus    func()
	oneClick   bool

	acceptOnClick func(i int) bool

	selected int
	offset   int
	page     int
	reveal   bool
	pinTop   bool
	dragging bool
}

func clampInt(v, lo, hi int) int {
	if hi < lo {
		return lo
	}
	return min(hi, max(lo, v))
}

func (l *listBox) size() int { return l.count() }

func (l *listBox) canSelect(i int) bool {
	return i >= 0 && i < l.size() && (l.selectable == nil || l.selectable(i))
}

func (l *listBox) nearest(i int) int {
	n := l.size()
	i = clampInt(i, 0, n-1)
	for j := i; j < n; j++ {
		if l.canSelect(j) {
			return j
		}
	}
	for j := i - 1; j >= 0; j-- {
		if l.canSelect(j) {
			return j
		}
	}
	return -1
}

func (l *listBox) lastSelectable() int {
	for i := l.size() - 1; i >= 0; i-- {
		if l.canSelect(i) {
			return i
		}
	}
	return -1
}

func (l *listBox) current() int {
	if !l.canSelect(l.selected) {
		l.selected = l.nearest(l.selected)
	}
	return l.selected
}

func (l *listBox) setSelected(i int) {
	l.selected = l.nearest(i)
	l.reveal = true
}

func (l *listBox) choose(i int, reveal bool) {
	if !l.canSelect(i) {
		return
	}
	changed := i != l.selected
	l.selected = i
	l.reveal = l.reveal || reveal
	if changed && l.onSelect != nil {
		l.onSelect(i)
	}
}

func (l *listBox) step(direction, count int) {
	i := l.current()
	if i < 0 {
		return
	}
	target := i
	for j := i + direction; j >= 0 && j < l.size() && count > 0; j += direction {
		if l.canSelect(j) {
			target = j
			count--
		}
	}
	l.choose(target, true)
}

func (l *listBox) key(e plugin.KeyEvent) bool {
	if l.size() == 0 {
		return false
	}
	switch e.Key {
	case "up":
		l.step(-1, 1)
	case "down":
		l.step(1, 1)
	case "pgup":
		l.step(-1, max(1, l.page-1))
	case "pgdown":
		l.step(1, max(1, l.page-1))
	case "home":
		l.step(-1, l.size())
	case "end":
		l.step(1, l.size())
	case "enter":
		if l.current() < 0 || l.onAccept == nil {
			return false
		}
		l.onAccept(l.selected)
	default:
		return false
	}
	return true
}

func (l *listBox) clampScroll(height int) {
	l.page = height
	if selected := l.current(); l.pinTop && selected >= 0 {
		l.offset = selected
		if l.offset > 0 && !l.canSelect(l.offset-1) {
			l.offset--
		}
	}
	l.pinTop = false
	if selected := l.current(); l.reveal && selected >= 0 {
		if selected < l.offset {
			l.offset = selected
			if l.offset > 0 && !l.canSelect(l.offset-1) {
				l.offset--
			}
		}
		if selected >= l.offset+height {
			l.offset = selected - height + 1
		}
		if l.lastSelectable() == selected {
			l.offset = max(l.offset, l.size()-height)
		}
	}
	l.reveal = false
	l.offset = clampInt(l.offset, 0, l.size()-height)
}

func (l *listBox) draw(c draw.Canvas, row func(c draw.Canvas, y, index int, selected bool)) {
	w, h := c.Size()
	if w <= 0 || h <= 0 {
		return
	}
	l.clampScroll(h)
	bar := draw.Scrollbar{Total: l.size(), Visible: h, Offset: l.offset}
	rowW := w
	if bar.Needed() && w > 1 {
		rowW = w - 1
	}
	area := draw.Rect{W: rowW, H: h}
	c.OnMouse(area, l.mouse)
	rows := c.Sub(area)
	selected := l.current()
	for y := 0; y < h && l.offset+y < l.size(); y++ {
		row(rows, y, l.offset+y, l.offset+y == selected)
	}
	if rowW < w {
		bar.Draw(c, draw.Rect{X: rowW, W: 1, H: h}, func(offset int) { l.offset = clampInt(offset, 0, l.size()-l.page) })
	}
}

func (l *listBox) mouse(e draw.MouseEvent) {
	switch e.Action {
	case draw.MouseWheel:
		l.offset = clampInt(l.offset+3*e.WheelY, 0, l.size()-l.page)
	case draw.MousePress:
		if e.Button != draw.ButtonLeft {
			return
		}
		if l.onFocus != nil {
			l.onFocus()
		}
		index := l.offset + e.Y
		if !l.canSelect(index) {
			return
		}
		l.choose(index, false)
		l.dragging = l.onMove != nil
		if (e.Clicks >= 2 || l.oneClick || (l.acceptOnClick != nil && l.acceptOnClick(index))) && l.onAccept != nil {
			l.dragging = false
			l.onAccept(index)
		}
	case draw.MouseDrag:
		if !l.dragging {
			return
		}
		to := clampInt(l.offset+e.Y, 0, l.size()-1)
		if to != l.selected && l.onMove(l.selected, to) {
			l.selected = to
			l.reveal = true
		}
	case draw.MouseRelease:
		l.dragging = false
	}
}
