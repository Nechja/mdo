package widget

import (
	"mdoffice/internal/core/theme"
	"mdoffice/internal/plugin"
	"mdoffice/internal/ui/draw"
)

type Row struct {
	Label     string
	Detail    string
	Hint      string
	Icon      string
	Positions []int
	Header    bool
	Disabled  bool
	Dimmed    bool
	Data      any
}

type List struct {
	OnSelect      func(index int)
	OnAccept      func(index int)
	AcceptOnClick bool
	EmptyText     string

	rows     []Row
	selected int
	offset   int
	pageSize int
	reveal   bool
	iconW    int
	nav      NavKeys
}

const minLabelWidthBesideHint = 8

func NewList() *List { return &List{selected: -1} }

func (l *List) SetNavKeys(nav NavKeys) { l.nav = nav }

func (l *List) Rows() []Row { return l.rows }

func (l *List) SetRows(rows []Row) {
	before, hadRows := l.selected, len(l.rows) > 0
	l.rows = rows
	l.iconW = 0
	for _, row := range rows {
		if !row.Header {
			l.iconW = max(l.iconW, draw.TextWidth(row.Icon))
		}
	}
	l.selected = l.nearestSelectable(l.selected)
	l.reveal = l.reveal || !hadRows || l.selected != before
}

func (l *List) selectable(i int) bool {
	return i >= 0 && i < len(l.rows) && !l.rows[i].Header
}

func (l *List) nearestSelectable(i int) int {
	i = draw.Clamp(i, 0, len(l.rows)-1)
	for j := i; j < len(l.rows); j++ {
		if l.selectable(j) {
			return j
		}
	}
	for j := i - 1; j >= 0; j-- {
		if l.selectable(j) {
			return j
		}
	}
	return -1
}

func (l *List) Selected() int {
	if !l.selectable(l.selected) {
		return -1
	}
	return l.selected
}

func (l *List) SetSelected(i int) {
	l.selected = l.nearestSelectable(i)
	l.reveal = true
}

func (l *List) SetSelectedAtTop(i int) {
	l.SetSelected(i)
	l.offset = max(0, l.selected)
	for l.offset > 0 && l.rows[l.offset-1].Header {
		l.offset--
	}
}

func (l *List) SelectedRow() (Row, bool) {
	i := l.Selected()
	if i < 0 {
		return Row{}, false
	}
	return l.rows[i], true
}

func (l *List) ScrollOffset() int { return l.offset }

func (l *List) selectByUser(i int, reveal bool) {
	if !l.selectable(i) {
		return
	}
	changed := i != l.selected
	l.selected = i
	l.reveal = l.reveal || reveal
	if changed && l.OnSelect != nil {
		l.OnSelect(i)
	}
}

func (l *List) Move(delta int) {
	n := len(l.rows)
	if n == 0 || delta == 0 || l.nearestSelectable(0) < 0 {
		return
	}
	step, count := 1, delta
	if delta < 0 {
		step, count = -1, -delta
	}
	i := l.Selected()
	if i < 0 && step < 0 {
		i = 0
	}
	for ; count > 0; count-- {
		i = (i + step + n) % n
		for !l.selectable(i) {
			i = (i + step + n) % n
		}
	}
	l.selectByUser(i, true)
}

func (l *List) movePage(direction int) {
	target := draw.Clamp(l.Selected()+direction*max(1, l.pageSize-1), 0, len(l.rows)-1)
	for i := target; i >= 0 && i < len(l.rows); i += direction {
		if l.selectable(i) {
			l.selectByUser(i, true)
			return
		}
	}
	l.selectEdge(-direction)
}

func (l *List) selectEdge(direction int) {
	i := 0
	if direction > 0 {
		i = len(l.rows) - 1
	}
	for ; i >= 0 && i < len(l.rows); i -= direction {
		if l.selectable(i) {
			l.selectByUser(i, true)
			return
		}
	}
}

func (l *List) accept(i int) {
	if l.selectable(i) && !l.rows[i].Disabled && l.OnAccept != nil {
		l.OnAccept(i)
	}
}

func (l *List) HandleKey(e plugin.KeyEvent) bool {
	if len(l.rows) == 0 {
		return false
	}
	switch e.Key {
	case "up":
		l.Move(-1)
		return true
	case "down":
		l.Move(1)
		return true
	case "pgup":
		l.movePage(-1)
		return true
	case "pgdown":
		l.movePage(1)
		return true
	case "home", "ctrl+home":
		l.selectEdge(-1)
		return true
	case "end", "ctrl+end":
		l.selectEdge(1)
		return true
	case "enter":
		if l.Selected() < 0 {
			return false
		}
		l.accept(l.selected)
		return true
	}
	return l.handleNavAction(l.nav.Action(e.Key))
}

func (l *List) handleNavAction(action NavAction) bool {
	switch action {
	case NavUp:
		l.Move(-1)
	case NavDown:
		l.Move(1)
	case NavPageUp:
		l.movePage(-1)
	case NavPageDown:
		l.movePage(1)
	case NavHome:
		l.selectEdge(-1)
	case NavEnd:
		l.selectEdge(1)
	default:
		return false
	}
	return true
}

func (l *List) clampScroll(height int) {
	if l.pageSize != height {
		l.pageSize, l.reveal = height, true
	}
	if selected := l.Selected(); l.reveal && selected >= 0 {
		if selected < l.offset {
			l.offset = selected
			for l.offset > 0 && l.rows[l.offset-1].Header && selected-l.offset+1 < height {
				l.offset--
			}
		}
		if selected >= l.offset+height {
			l.offset = selected - height + 1
		}
	}
	l.reveal = false
	l.offset = draw.Clamp(l.offset, 0, len(l.rows)-height)
}

func (l *List) scrollTo(offset int) {
	l.offset = draw.Clamp(offset, 0, len(l.rows)-l.pageSize)
}

func (l *List) Draw(c draw.Canvas, focused bool) {
	w, h := c.Size()
	if w <= 0 || h <= 0 {
		return
	}
	base := c.Style(theme.PickerItem)
	c.Fill(c.Bounds(), base)
	if len(l.rows) == 0 {
		c.TextTruncated(1, 0, w-2, c.Icons().Label(l.EmptyText), mutedOn(c, base))
		return
	}
	l.clampScroll(h)
	bar := draw.Scrollbar{Total: len(l.rows), Visible: h, Offset: l.offset}
	rowW := w
	if bar.Needed() && w > 1 {
		rowW = w - 1
	}
	rows := c.Sub(draw.Rect{W: rowW, H: h})
	c.OnMouse(draw.Rect{W: rowW, H: h}, l.handleMouse)
	for y := 0; y < h && l.offset+y < len(l.rows); y++ {
		l.drawRow(rows, y, l.offset+y, base)
	}
	if rowW < w {
		bar.Draw(c, draw.Rect{X: rowW, W: 1, H: h}, l.scrollTo)
	}
}

func (l *List) drawRow(c draw.Canvas, y, index int, base draw.Style) {
	row, w := l.rows[index], c.Width()
	row.Label, row.Detail, row.Hint = c.Icons().Label(row.Label), c.Icons().Label(row.Detail), c.Icons().Label(row.Hint)
	if row.Header {
		c.TextTruncated(1, y, w-2, row.Label, mutedOn(c, base).With(draw.Bold))
		return
	}
	st := base
	if index == l.selected {
		st = c.Style(theme.PickerItemSelected)
		c.Fill(draw.Rect{Y: y, W: w, H: 1}, st)
	}
	label, muted := st, mutedOn(c, st)
	if row.Disabled || row.Dimmed {
		label = withFG(c, theme.MenuItemDisabled, st)
	}
	x, right := 1, w-1
	if l.iconW > 0 {
		c.TextMax(x, y, min(l.iconW, right-x), row.Icon, label)
		x += l.iconW + 1
	}
	if hintW := draw.TextWidth(row.Hint); hintW > 0 {
		if right-hintW-2-x >= min(draw.TextWidth(row.Label), minLabelWidthBesideHint) {
			c.Text(right-hintW, y, row.Hint, muted)
			right -= hintW + 2
		}
	}
	match := c.Style(theme.PickerMatch).Over(label)
	x += drawHighlighted(c, x, y, right-x, row.Label, row.Positions, label, match)
	if row.Detail != "" && right-x >= 5 {
		c.TextTruncated(x+2, y, right-x-2, row.Detail, muted)
	}
}

func (l *List) handleMouse(e draw.MouseEvent) {
	switch e.Action {
	case draw.MouseWheel:
		l.scrollTo(l.offset + 3*e.WheelY)
	case draw.MousePress:
		index := l.offset + e.Y
		if e.Button != draw.ButtonLeft || !l.selectable(index) {
			return
		}
		l.selectByUser(index, false)
		if l.AcceptOnClick || e.Clicks >= 2 {
			l.accept(index)
		}
	}
}
