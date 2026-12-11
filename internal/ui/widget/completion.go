package widget

import (
	"mdoffice/internal/core/theme"
	"mdoffice/internal/plugin"
	"mdoffice/internal/ui/draw"
)

const (
	completionMaxRows   = 10
	completionMaxWidth  = 60
	completionMinWidth  = 16
	completionIconWidth = 2
	completionDetailGap = 2
	completionWheelStep = 3
)

type CompletionList struct {
	OnAccept func(item plugin.CompletionItem)

	items    []plugin.CompletionItem
	selected int
	offset   int
	rows     int
	reveal   bool
}

func NewCompletionList() *CompletionList { return &CompletionList{} }

func (l *CompletionList) SetItems(items []plugin.CompletionItem) {
	l.items = items
	l.selected, l.offset, l.reveal = 0, 0, true
}

func (l *CompletionList) Items() []plugin.CompletionItem { return l.items }

func (l *CompletionList) Selected() (plugin.CompletionItem, bool) {
	if l.selected < 0 || l.selected >= len(l.items) {
		return plugin.CompletionItem{}, false
	}
	return l.items[l.selected], true
}

func (l *CompletionList) SelectedIndex() int {
	if _, ok := l.Selected(); !ok {
		return -1
	}
	return l.selected
}

func (l *CompletionList) Move(delta int) {
	n := len(l.items)
	if n == 0 {
		return
	}
	l.selected = ((l.selected+delta)%n + n) % n
	l.reveal = true
}

func (l *CompletionList) hasIcons() bool {
	for _, item := range l.items {
		if item.HasIcon {
			return true
		}
	}
	return false
}

func (l *CompletionList) Measure(maxW, maxH int) (w, h int) {
	label, detail := 0, 0
	for _, item := range l.items {
		label = max(label, draw.TextWidth(item.Label))
		detail = max(detail, draw.TextWidth(item.Detail))
	}
	w = 2 + 1 + label + 1
	if l.hasIcons() {
		w += completionIconWidth
	}
	if detail > 0 {
		w += completionDetailGap + detail
	}
	if len(l.items) > completionMaxRows {
		w++
	}
	w = draw.Clamp(w, completionMinWidth, completionMaxWidth)
	h = 2 + draw.Clamp(len(l.items), 1, completionMaxRows)
	return max(0, min(maxW, w)), max(0, min(maxH, h))
}

func (l *CompletionList) scrollTo(offset int) {
	l.offset = draw.Clamp(offset, 0, len(l.items)-l.rows)
}

func (l *CompletionList) clampScroll(rows int) {
	l.rows = rows
	if l.reveal {
		if l.selected < l.offset {
			l.offset = l.selected
		}
		if l.selected >= l.offset+rows {
			l.offset = l.selected - rows + 1
		}
	}
	l.reveal = false
	l.scrollTo(l.offset)
}

func (l *CompletionList) Draw(c draw.Canvas) {
	bounds := c.Bounds()
	if bounds.Empty() {
		return
	}
	base := c.Style(theme.PickerItem)
	c.Fill(bounds, base)
	c.Box(bounds, c.Style(theme.DialogBorder))
	c.BlockMouse(bounds)
	area := bounds.Inset(1, 1)
	if area.Empty() {
		return
	}
	l.clampScroll(area.H)
	bar := draw.Scrollbar{Total: len(l.items), Visible: area.H, Offset: l.offset}
	rowArea := area
	if bar.Needed() && area.W > 1 {
		rowArea.W--
		bar.Draw(c, draw.Rect{X: rowArea.Right(), Y: area.Y, W: 1, H: area.H}, l.scrollTo)
	}
	rows := c.Sub(rowArea)
	showIcons := l.hasIcons()
	for y := 0; y < rowArea.H && l.offset+y < len(l.items); y++ {
		l.drawRow(rows, y, l.offset+y, showIcons, base)
	}
	c.OnMouse(rowArea, l.handleMouse)
}

func (l *CompletionList) drawRow(c draw.Canvas, y, index int, showIcons bool, base draw.Style) {
	item, w := l.items[index], c.Width()
	st := base
	if index == l.selected {
		st = c.Style(theme.PickerItemSelected)
		c.Fill(draw.Rect{Y: y, W: w, H: 1}, st)
	}
	x, right := 1, w-1
	if showIcons {
		if item.HasIcon {
			c.TextMax(x, y, completionIconWidth, c.Icon(item.Icon), mutedOn(c, st))
		}
		x += completionIconWidth
	}
	match := c.Style(theme.PickerMatch).Over(st)
	x += drawHighlighted(c, x, y, right-x, item.Label, item.Positions, st, match)
	if item.Detail != "" && right-x >= completionDetailGap+3 {
		detailW := min(draw.TextWidth(item.Detail), right-x-completionDetailGap)
		c.TextTruncated(right-detailW, y, detailW, item.Detail, mutedOn(c, st))
	}
}

func (l *CompletionList) handleMouse(e draw.MouseEvent) {
	switch e.Action {
	case draw.MouseWheel:
		l.scrollTo(l.offset + completionWheelStep*e.WheelY)
	case draw.MousePress:
		index := l.offset + e.Y
		if e.Button != draw.ButtonLeft || index < 0 || index >= len(l.items) {
			return
		}
		l.selected = index
		if l.OnAccept != nil {
			l.OnAccept(l.items[index])
		}
	}
}
