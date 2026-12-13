package widget

import (
	"mdoffice/internal/core/theme"
	"mdoffice/internal/icons"
	"mdoffice/internal/plugin"
	"mdoffice/internal/ui/draw"
)

type MenuEntry struct {
	Title     string
	Shortcut  string
	Enabled   bool
	Checked   bool
	Checkable bool
	Radio     bool
	Primary   bool
	Separator bool
	Submenu   func() []MenuEntry
	Run       func()
}

const (
	menuMinInnerWidth = 14
	menuPadX          = 2
	menuGlyphColumn   = 2
	menuShortcutGap   = 3
	menuWheelStep     = 3
	noSelection       = -1
)

type menuLevel struct {
	entries  []MenuEntry
	selected int
	offset   int
	reveal   bool
	rect     draw.Rect
	padY     int
}

type Menu struct {
	levels  []*menuLevel
	done    func(run func())
	density Density
	nav     NavKeys
}

func NewMenu(entries []MenuEntry, done func(run func())) *Menu {
	return &Menu{levels: []*menuLevel{newMenuLevel(entries, true)}, done: done, density: DefaultDensity()}
}

func (m *Menu) SetDensity(d Density) { m.density = d }

func (m *Menu) SetNavKeys(nav NavKeys) { m.nav = nav }

func newMenuLevel(entries []MenuEntry, selectFirst bool) *menuLevel {
	lv := &menuLevel{entries: entries, selected: noSelection, reveal: true}
	if selectFirst {
		lv.step(1)
	}
	return lv
}

func (lv *menuLevel) navigable(i int) bool {
	return i >= 0 && i < len(lv.entries) && !lv.entries[i].Separator
}

func (lv *menuLevel) selectable(i int) bool {
	return lv.navigable(i) && lv.entries[i].Enabled
}

func (lv *menuLevel) selectRow(i int) {
	lv.selected, lv.reveal = i, true
}

func (lv *menuLevel) step(direction int) {
	n := len(lv.entries)
	i := lv.selected
	if !lv.navigable(i) {
		i = -1
		if direction < 0 {
			i = n
		}
	}
	for range n {
		i = (i + direction + n) % n
		if lv.selectable(i) {
			lv.selectRow(i)
			return
		}
	}
}

func (lv *menuLevel) selectEdge(direction int) {
	lv.selected = noSelection
	lv.step(-direction)
}

func (lv *menuLevel) selectedEntry() (MenuEntry, bool) {
	if !lv.navigable(lv.selected) {
		return MenuEntry{}, false
	}
	return lv.entries[lv.selected], true
}

func (lv *menuLevel) visibleRows() int { return max(0, lv.rect.H-2-2*lv.padY) }

func (lv *menuLevel) scrollTo(offset int) {
	lv.offset = draw.Clamp(offset, 0, len(lv.entries)-lv.visibleRows())
}

func (lv *menuLevel) clampScroll() {
	visible := lv.visibleRows()
	if lv.reveal && lv.navigable(lv.selected) {
		if lv.selected < lv.offset {
			lv.offset = lv.selected
		}
		if lv.selected >= lv.offset+visible {
			lv.offset = lv.selected - visible + 1
		}
	}
	lv.reveal = false
	lv.scrollTo(lv.offset)
}

func (lv *menuLevel) rowAt(x, y int) (int, bool) {
	if x < 1 || x >= lv.rect.W-1 || y < 1+lv.padY || y >= lv.rect.H-1-lv.padY {
		return 0, false
	}
	index := lv.offset + y - 1 - lv.padY
	return index, lv.navigable(index)
}

func (m *Menu) top() *menuLevel { return m.levels[len(m.levels)-1] }

func (m *Menu) Depth() int { return len(m.levels) }

func (m *Menu) SelectedPath() []int {
	path := make([]int, len(m.levels))
	for i, lv := range m.levels {
		path[i] = lv.selected
	}
	return path
}

func (m *Menu) finish(run func()) {
	if m.done != nil {
		m.done(run)
	}
}

func (m *Menu) openSubmenu(selectFirst bool) bool {
	entry, ok := m.top().selectedEntry()
	if !ok || entry.Submenu == nil || !entry.Enabled {
		return false
	}
	entries := entry.Submenu()
	if len(entries) == 0 {
		entries = []MenuEntry{{Title: "(empty)"}}
	}
	m.levels = append(m.levels, newMenuLevel(entries, selectFirst))
	return true
}

func (m *Menu) closeSubmenu() bool {
	if len(m.levels) <= 1 {
		return false
	}
	m.levels = m.levels[:len(m.levels)-1]
	return true
}

func (m *Menu) activateSelected() {
	entry, ok := m.top().selectedEntry()
	if !ok || !entry.Enabled {
		return
	}
	if entry.Submenu != nil {
		m.openSubmenu(true)
		return
	}
	run := entry.Run
	if run == nil {
		run = func() {}
	}
	m.finish(run)
}

func (m *Menu) jumpToMnemonic(letter rune) bool {
	lv := m.top()
	var matches []int
	for i, entry := range lv.entries {
		if !entry.Separator && entry.Enabled && hasMnemonic(entry.Title, letter) {
			matches = append(matches, i)
		}
	}
	if len(matches) == 0 {
		return false
	}
	target := matches[0]
	for _, i := range matches {
		if i > lv.selected {
			target = i
			break
		}
	}
	lv.selectRow(target)
	if len(matches) == 1 && lv.entries[target].Submenu != nil {
		m.openSubmenu(true)
	}
	return true
}

func (m *Menu) HandleKey(e plugin.KeyEvent) bool {
	lv := m.top()
	switch e.Key {
	case "down":
		lv.step(1)
		return true
	case "up":
		lv.step(-1)
		return true
	case "home":
		lv.selectEdge(-1)
		return true
	case "end":
		lv.selectEdge(1)
		return true
	case "right":
		return m.openSubmenu(true)
	case "left":
		return m.closeSubmenu()
	case "enter", "space":
		m.activateSelected()
		return true
	case "esc":
		if !m.closeSubmenu() {
			m.finish(nil)
		}
		return true
	}
	if handled, matched := m.handleNavKey(lv, e.Key); matched {
		return handled
	}
	letter, ok := typedLetter(e)
	return ok && m.jumpToMnemonic(letter)
}

func (m *Menu) handleNavKey(lv *menuLevel, key string) (handled, matched bool) {
	switch m.nav.Action(key) {
	case NavDown:
		lv.step(1)
		return true, true
	case NavUp:
		lv.step(-1)
		return true, true
	case NavHome:
		lv.selectEdge(-1)
		return true, true
	case NavEnd:
		lv.selectEdge(1)
		return true, true
	case NavRight:
		return m.openSubmenu(true), true
	case NavLeft:
		return m.closeSubmenu(), true
	}
	return false, false
}

type menuColumns struct {
	check    bool
	arrow    bool
	title    int
	shortcut int
}

func measureColumns(entries []MenuEntry) menuColumns {
	var cols menuColumns
	for _, entry := range entries {
		if entry.Separator {
			continue
		}
		cols.check = cols.check || entry.Checkable || entry.Checked
		cols.arrow = cols.arrow || entry.Submenu != nil
		cols.title = max(cols.title, draw.TextWidth(entry.Title))
		cols.shortcut = max(cols.shortcut, draw.TextWidth(entry.Shortcut))
	}
	return cols
}

func (cols menuColumns) innerWidth(d Density) int {
	padX := max(1, d.MenuPadX)
	shortcutGap := max(1, d.MenuShortcutGap)
	w := padX + cols.title + padX
	if cols.check {
		w += menuGlyphColumn
	}
	if cols.shortcut > 0 {
		w += shortcutGap + cols.shortcut
	}
	if cols.arrow {
		w += menuGlyphColumn
	}
	minW := 10 + 2*padX
	return max(minW, w)
}

func menuBoxSize(entries []MenuEntry, maxW, maxH int, d Density) (w, h int) {
	w = measureColumns(entries).innerWidth(d) + 2
	h = len(entries) + 2
	if padY := max(0, d.MenuPadY); padY > 0 && maxH >= len(entries)+2+2*padY {
		h = len(entries) + 2 + 2*padY
	}
	return max(0, min(maxW, w)), max(0, min(maxH, h))
}

func (m *Menu) Measure(maxW, maxH int) (w, h int) {
	return menuBoxSize(m.levels[0].entries, maxW, maxH, m.density)
}

func (m *Menu) placeSubmenu(parent *menuLevel, w, h, subPadY int, bounds draw.Rect) draw.Rect {
	x := parent.rect.Right()
	if x+w > bounds.Right() && parent.rect.X-w >= bounds.X {
		x = parent.rect.X - w
	}
	y := parent.rect.Y + parent.padY - subPadY + parent.selected - parent.offset
	return draw.Rect{X: x, Y: y, W: w, H: h}.ClampInto(bounds)
}

func (m *Menu) DrawAt(c draw.Canvas, x, y int) {
	bounds := c.Bounds()
	if bounds.Empty() {
		return
	}
	wantPadY := max(0, m.density.MenuPadY)
	for i, lv := range m.levels {
		w, h := menuBoxSize(lv.entries, bounds.W, bounds.H, m.density)
		lv.padY = 0
		if wantPadY > 0 && h >= len(lv.entries)+2+2*wantPadY {
			lv.padY = wantPadY
		}
		if i == 0 {
			lv.rect = draw.Rect{X: x, Y: y, W: w, H: h}.ClampInto(bounds)
		} else {
			lv.rect = m.placeSubmenu(m.levels[i-1], w, h, lv.padY, bounds)
		}
		lv.clampScroll()
		c.Shadow(lv.rect, c.Style(theme.DialogShadow))
	}
	for i := range m.levels {
		m.drawLevel(c, i)
	}
}

func (m *Menu) drawLevel(c draw.Canvas, index int) {
	lv := m.levels[index]
	base, border := c.Style(theme.MenuItem), c.Style(theme.DialogBorder)
	c.Fill(lv.rect, base)
	c.Box(lv.rect, border)
	inner := c.Sub(lv.rect.Inset(1, 1+lv.padY))
	cols := measureColumns(lv.entries)
	for y := 0; y < inner.Height() && lv.offset+y < len(lv.entries); y++ {
		row := lv.offset + y
		drawMenuEntry(inner, y, lv.entries[row], cols, row == lv.selected, m.density)
	}
	m.drawScrollHints(c, lv, border)
	c.OnMouse(lv.rect, m.levelMouse(index))
}

func (m *Menu) drawScrollHints(c draw.Canvas, lv *menuLevel, st draw.Style) {
	if lv.rect.W < 5 || lv.rect.H < 3 {
		return
	}
	up, down := c.Icon(icons.ScrollUp), c.Icon(icons.ScrollDown)
	x := lv.rect.Right() - 3
	if lv.offset > 0 {
		c.Text(x, lv.rect.Y, up, st)
	}
	if lv.offset+lv.visibleRows() < len(lv.entries) {
		c.Text(x, lv.rect.Bottom()-1, down, st)
	}
}

func menuEntryStyle(c draw.Canvas, entry MenuEntry, selected bool) draw.Style {
	st := menuEntryColours(c, entry, selected)
	if !entry.Enabled && c.Monochrome() {
		st = st.With(draw.Faint)
	}
	return st
}

func menuEntryColours(c draw.Canvas, entry MenuEntry, selected bool) draw.Style {
	switch {
	case selected && !entry.Enabled:
		return withFG(c, theme.MenuItemDisabled, c.Style(theme.MenuItemSelected))
	case selected:
		return c.Style(theme.MenuItemSelected)
	case !entry.Enabled:
		return c.Style(theme.MenuItemDisabled)
	}
	return c.Style(theme.MenuItem)
}

func drawMenuEntry(c draw.Canvas, y int, entry MenuEntry, cols menuColumns, selected bool, d Density) {
	w := c.Width()
	if entry.Separator {
		c.FillWith(draw.Rect{X: 1, Y: y, W: w - 2, H: 1}, c.Icon(icons.BorderHorizontal), withFG(c, theme.Border, c.Style(theme.MenuItem)))
		return
	}
	st := menuEntryStyle(c, entry, selected)
	c.Fill(draw.Rect{Y: y, W: w, H: 1}, st)
	padX := max(1, d.MenuPadX)
	if w < 2*padX+4 {
		padX = 1
	}
	shortcutGap := max(1, d.MenuShortcutGap)
	x, right := padX, w-padX
	if cols.check {
		if entry.Checked {
			c.TextMax(x, y, menuGlyphColumn, checkGlyph(c, entry), st)
		}
		x += menuGlyphColumn
	}
	if cols.arrow {
		right -= menuGlyphColumn
		if entry.Submenu != nil {
			glyph := c.Icon(icons.Submenu)
			c.TextMax(w-padX-draw.TextWidth(glyph), y, menuGlyphColumn, glyph, st)
		}
	}
	if shortcutW := draw.TextWidth(entry.Shortcut); shortcutW > 0 && right-shortcutW-shortcutGap > x {
		shortcut := st
		if entry.Enabled {
			shortcut = withFG(c, theme.MenuShortcut, st)
		}
		c.Text(right-shortcutW, y, entry.Shortcut, shortcut)
		right -= shortcutW + shortcutGap
	}
	if entry.Primary {
		st = st.With(draw.Bold)
	}
	c.TextTruncated(x, y, right-x, entry.Title, st)
}

func checkGlyph(c draw.Canvas, entry MenuEntry) string {
	if entry.Radio {
		return c.Icon(icons.Radio)
	}
	return c.Icon(icons.Check)
}

func (m *Menu) hover(index, row int) {
	lv := m.levels[index]
	if lv.selected == row && len(m.levels) == index+2 {
		return
	}
	m.levels = m.levels[:index+1]
	lv.selected = row
	m.openSubmenu(false)
}

func (m *Menu) click(index, row int) {
	m.hover(index, row)
	entry := m.levels[index].entries[row]
	if entry.Submenu == nil {
		m.activateSelected()
	}
}

func (m *Menu) levelMouse(index int) draw.MouseHandler {
	return func(e draw.MouseEvent) {
		if index >= len(m.levels) {
			return
		}
		lv := m.levels[index]
		switch e.Action {
		case draw.MouseWheel:
			lv.scrollTo(lv.offset + menuWheelStep*e.WheelY)
		case draw.MouseHover:
			switch row, ok := lv.rowAt(e.X, e.Y); {
			case ok && lv.selectable(row):
				m.hover(index, row)
			case ok:
				m.levels = m.levels[:index+1]
				lv.selected = noSelection
			}
		case draw.MousePress:
			switch row, ok := lv.rowAt(e.X, e.Y); {
			case !ok || e.Button != draw.ButtonLeft:
			case lv.selectable(row):
				m.click(index, row)
			default:
				m.levels = m.levels[:index+1]
				lv.selected = noSelection
			}
		}
	}
}
