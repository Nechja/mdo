package outline

import (
	"strings"

	"mdoffice/internal/core/buffer"
	"mdoffice/internal/core/theme"
	"mdoffice/internal/icons"
	"mdoffice/internal/plugin"
	"mdoffice/internal/ui/draw"
	"mdoffice/internal/ui/widget"
)

type panel struct {
	p         *Plugin
	filter    *widget.Input
	collapsed map[int]bool
	rows      []row
	selected  int
	current   int
	top       int
	height    int
	reveal    bool
	focused   bool
}

func newPanel(p *Plugin) *panel {
	o := &panel{p: p, filter: widget.NewInput(), collapsed: map[int]bool{}, selected: -1, current: -1}
	o.filter.Placeholder = "Filter headings"
	o.filter.OnChange = func(string) {
		o.refresh()
		o.selectFirstMatch()
	}
	return o
}

func (o *panel) reset() {
	o.collapsed = map[int]bool{}
	o.filter.Clear()
	o.rows, o.selected, o.current, o.top = nil, -1, -1, 0
}

func (o *panel) carry(moved map[int]int) {
	collapsed := make(map[int]bool, len(o.collapsed))
	for old := range o.collapsed {
		if fresh, ok := moved[old]; ok {
			collapsed[fresh] = true
		}
	}
	o.collapsed = collapsed
	if o.selected >= 0 && o.selected < len(o.rows) {
		if fresh, ok := moved[o.rows[o.selected].index]; ok {
			o.rows[o.selected].index = fresh
		} else {
			o.rows[o.selected].index = -1
		}
	}
}

func (o *panel) refresh() {
	keep := -1
	if o.selected >= 0 && o.selected < len(o.rows) {
		keep = o.rows[o.selected].index
	}
	o.rows = visibleRows(o.p.headings, o.collapsed, o.filter.Value())
	o.selected = o.rowOf(keep)
	if o.selected < 0 && len(o.rows) > 0 {
		o.selected = max(0, o.rowOf(o.current))
	}
	o.reveal = true
}

func (o *panel) selectFirstMatch() {
	for i, r := range o.rows {
		if !r.context {
			o.selected, o.reveal = i, true
			return
		}
	}
}

func (o *panel) rowOf(index int) int {
	for index >= 0 && index < len(o.p.headings) {
		for i, r := range o.rows {
			if r.index == index {
				return i
			}
		}
		index = o.p.headings[index].parent
	}
	return -1
}

func (o *panel) followCursor(d plugin.Document) {
	current := o.p.current(d)
	if current == o.current {
		return
	}
	o.current = current
	if !o.focused {
		if at := o.rowOf(current); at >= 0 {
			o.selected, o.reveal = at, true
		}
	}
}

func (o *panel) FocusChanged(focused bool) {
	o.focused = focused
	if focused && o.selected < 0 && len(o.rows) > 0 {
		o.selected = max(0, o.rowOf(o.current))
	}
	o.reveal = true
}

func (o *panel) heading(rowIndex int) (heading, bool) {
	if rowIndex < 0 || rowIndex >= len(o.rows) {
		return heading{}, false
	}
	return o.p.headings[o.rows[rowIndex].index], true
}

func (o *panel) filtering() bool { return strings.TrimSpace(o.filter.Value()) != "" }

func (o *panel) setCollapsed(rowIndex int, collapsed bool) bool {
	h, ok := o.heading(rowIndex)
	if !ok || !h.children || o.filtering() || o.collapsed[o.rows[rowIndex].index] == collapsed {
		return false
	}
	if collapsed {
		o.collapsed[o.rows[rowIndex].index] = true
	} else {
		delete(o.collapsed, o.rows[rowIndex].index)
	}
	o.refresh()
	return true
}

func (o *panel) toggle(rowIndex int) {
	if _, ok := o.heading(rowIndex); ok {
		o.setCollapsed(rowIndex, !o.collapsed[o.rows[rowIndex].index])
	}
}

func (o *panel) collapseAll() {
	for i, h := range o.p.headings {
		if h.children {
			o.collapsed[i] = true
		}
	}
	o.refresh()
}

func (o *panel) expandAll() {
	o.collapsed = map[int]bool{}
	o.refresh()
}

func (o *panel) move(delta int) {
	if len(o.rows) == 0 {
		return
	}
	o.selected = min(max(0, o.selected+delta), len(o.rows)-1)
	o.reveal = true
}

func (o *panel) accept(rowIndex int) {
	if rowIndex < 0 || rowIndex >= len(o.rows) {
		return
	}
	o.selected = rowIndex
	o.p.jump(o.rows[rowIndex].index)
	o.p.h.FocusEditor()
}

func (o *panel) selectParent() {
	h, ok := o.heading(o.selected)
	if !ok || h.parent < 0 {
		return
	}
	if at := o.rowOf(h.parent); at >= 0 {
		o.selected, o.reveal = at, true
	}
}

func (o *panel) HandleKey(e plugin.KeyEvent) bool {
	page := max(1, o.height-1)
	switch e.Key {
	case "up":
		o.move(-1)
	case "down":
		o.move(1)
	case "pgup":
		o.move(-page)
	case "pgdown":
		o.move(page)
	case "ctrl+home":
		o.move(-len(o.rows))
	case "ctrl+end":
		o.move(len(o.rows))
	case "enter":
		o.accept(o.selected)
	case "right":
		if !o.setCollapsed(o.selected, false) {
			o.move(1)
		}
	case "left":
		if !o.setCollapsed(o.selected, true) {
			o.selectParent()
		}
	case "esc":
		if o.filter.Value() == "" {
			return false
		}
		o.filter.Clear()
		o.refresh()
	default:
		return o.filter.HandleKey(e)
	}
	return true
}

func (o *panel) HandlePaste(text string) bool { return o.filter.HandlePaste(text) }

func (o *panel) HandleMouse(plugin.MouseEvent) bool { return false }

func (o *panel) clampScroll() {
	if o.reveal && o.selected >= 0 {
		if o.selected < o.top {
			o.top = o.selected
		}
		if o.selected >= o.top+o.height {
			o.top = o.selected - o.height + 1
		}
	}
	o.reveal = false
	o.top = min(max(0, o.top), max(0, len(o.rows)-o.height))
}

func (o *panel) Draw(c draw.Canvas, focused bool) {
	surface := c.Style(theme.Sidebar)
	c.Clear(surface)
	w, h := c.Size()
	if w < 4 || h < 1 {
		return
	}
	muted := c.StyleOn(theme.TextMuted, theme.Sidebar)
	if message := o.emptyMessage(); message != nil && !o.filtering() {
		for y, line := range message {
			c.TextTruncated(1, y, w-2, line, muted)
		}
		return
	}
	glyph := c.Icon(icons.Search)
	gw := c.TextMax(1, 0, w-2, glyph, muted)
	o.filter.Draw(c.Sub(draw.Rect{X: 2 + gw, W: max(0, w-3-gw), H: 1}), focused)
	list := c.Sub(draw.Rect{Y: 1, W: w, H: h - 1})
	if o.height != h-1 {
		o.height, o.reveal = h-1, true
	}
	if len(o.rows) == 0 {
		list.TextTruncated(1, 0, w-2, "No headings match", muted)
		return
	}
	o.clampScroll()
	bar := draw.Scrollbar{Total: len(o.rows), Visible: o.height, Offset: o.top}
	width := w
	if bar.Needed() {
		width--
		bar.Draw(list, draw.Rect{X: width, W: 1, H: o.height}, func(offset int) { o.top = offset })
	}
	for y := 0; y < o.height && o.top+y < len(o.rows); y++ {
		o.drawRow(list, y, width, o.top+y, focused)
	}
	list.OnMouse(draw.Rect{W: width, H: o.height}, o.mouse)
}

func (o *panel) emptyMessage() []string {
	switch {
	case !o.p.hasDoc:
		return []string{"No document open"}
	case len(o.p.headings) == 0 && o.p.scanned:
		return []string{"No headings yet", "", "Start a line with # to", "add one."}
	case len(o.p.headings) == 0:
		return []string{o.p.h.Icons().Label("Reading headings…")}
	}
	return nil
}

const chevronWidth = 2

func (o *panel) rowIndent(r row) int { return 1 + o.p.headings[r.index].depth*2 }

func (o *panel) drawRow(c draw.Canvas, y, width, index int, focused bool) {
	r := o.rows[index]
	h := o.p.headings[r.index]
	st := c.StyleOn(theme.HeadingRole(h.level), theme.Sidebar)
	if r.context {
		st = c.StyleOn(theme.TextMuted, theme.Sidebar)
	}
	chevron := c.StyleOn(theme.TextMuted, theme.Sidebar)
	switch {
	case index == o.selected && focused:
		st = c.Style(theme.SidebarItemSelected)
		chevron = st
	case r.index == o.current:
		st = st.WithBG(c.Style(theme.CurrentLine).BG).With(draw.Bold)
		chevron = chevron.WithBG(st.BG)
	}
	c.Fill(draw.Rect{Y: y, W: width, H: 1}, st)
	x := o.rowIndent(r)
	if h.children {
		glyph := c.Icon(icons.ChevronDown)
		if o.collapsed[r.index] && !o.filtering() {
			glyph = c.Icon(icons.ChevronRight)
		}
		c.TextMax(x, y, max(0, min(chevronWidth, width-x)), glyph, chevron)
	}
	x += chevronWidth
	match := c.Style(theme.PickerMatch).Over(st)
	match.Underline = draw.UnderlineSingle
	drawTitle(c, x, y, max(0, width-x-1), h.title, r.positions, st, match)
}

func drawTitle(c draw.Canvas, x, y, maxWidth int, title string, positions []int, base, match draw.Style) {
	if maxWidth <= 0 {
		return
	}
	ellipsis := ""
	budget := maxWidth
	if draw.TextWidth(title) > maxWidth {
		ellipsis = c.Icon(icons.Ellipsis)
		budget = maxWidth - draw.TextWidth(ellipsis)
	}
	used, next := 0, 0
	buffer.EachCluster(title, func(start, end, cw int) bool {
		if used+cw > budget {
			return false
		}
		for next < len(positions) && positions[next] < start {
			next++
		}
		st := base
		if next < len(positions) && positions[next] < end {
			st = match
		}
		c.TextMax(x+used, y, cw, title[start:end], st)
		used += cw
		return true
	})
	if ellipsis != "" {
		c.TextMax(x+used, y, maxWidth-used, ellipsis, base)
	}
}

func (o *panel) mouse(e draw.MouseEvent) {
	index := o.top + e.Y
	switch e.Action {
	case draw.MouseWheel:
		o.top = min(max(0, o.top+3*e.WheelY), max(0, len(o.rows)-o.height))
	case draw.MousePress:
		if index < 0 || index >= len(o.rows) {
			return
		}
		o.selected = index
		switch e.Button {
		case draw.ButtonLeft:
			x := o.rowIndent(o.rows[index])
			if h, _ := o.heading(index); h.children && e.X >= x-1 && e.X < x+chevronWidth {
				o.toggle(index)
				return
			}
			o.accept(index)
		case draw.ButtonRight:
			o.p.h.PopupMenu(e.ScreenX, e.ScreenY, o.rowMenu(index))
		}
	}
}

func (o *panel) rowMenu(index int) []plugin.MenuItem {
	return []plugin.MenuItem{
		plugin.ActionItem("Go to Heading", func() { o.accept(index) }),
		plugin.Separator(),
		plugin.CommandItem("outline.collapse-all"),
		plugin.CommandItem("outline.expand-all"),
	}
}

func (o *panel) KeyMenu() (x, y int, items []plugin.MenuItem) {
	if o.selected < 0 || o.selected >= len(o.rows) {
		return 0, 0, nil
	}
	return o.rowIndent(o.rows[o.selected]), 1 + o.selected - o.top, o.rowMenu(o.selected)
}
