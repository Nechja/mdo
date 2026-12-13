package ui

import (
	"mdoffice/internal/core/settings"
	"mdoffice/internal/core/theme"
	"mdoffice/internal/icons"
	"mdoffice/internal/plugin"
	"mdoffice/internal/ui/draw"
)

type dockState struct {
	visible bool
	size    int
	active  string
	drawer  bool
}

const (
	drawerOutsideColumns = 8
	drawerOutsideRows    = 1
)

func (m *Model) dockPanel(dock plugin.Dock) (plugin.Panel, bool) {
	panels := m.registry.Panels(dock)
	if len(panels) == 0 {
		return plugin.Panel{}, false
	}
	for _, p := range panels {
		if p.ID == m.docks[dock].active {
			return p, true
		}
	}
	return panels[0], true
}

func (m *Model) dockShown(dock plugin.Dock) bool {
	if !m.docks[dock].visible && !m.docks[dock].drawer {
		return false
	}
	_, ok := m.dockPanel(dock)
	return ok
}

func (m *Model) dockPinned(dock plugin.Dock) bool {
	return m.docks[dock].visible && m.dockShown(dock)
}

func (m *Model) sideDockWidth(dock plugin.Dock, available int) int {
	if !m.dockPinned(dock) || available < sideDockMinScreen {
		return 0
	}
	return min(m.docks[dock].size, available-minEditorWidth)
}

func (m *Model) bottomDockHeight(available int) int {
	if !m.dockPinned(plugin.DockBottom) || available < minEditorHeight+4 {
		return 0
	}
	return min(m.docks[plugin.DockBottom].size, tallestBottomDock(available))
}

func tallestBottomDock(body int) int {
	return max(3, min(body-minEditorHeight, body/2))
}

func (m *Model) pinRoomyDrawers() {
	for dock := range m.docks {
		if m.docks[dock].drawer && m.dockHasRoom(plugin.Dock(dock)) {
			m.docks[dock].drawer, m.docks[dock].visible = false, true
		}
	}
}

func (m *Model) dockHasRoom(dock plugin.Dock) bool {
	body := m.layout.body
	if body.Empty() {
		return true
	}
	switch dock {
	case plugin.DockBottom:
		return body.H >= minEditorHeight+4
	case plugin.DockLeft:
		return body.W >= sideDockMinScreen
	}
	return body.W-m.sideDockWidth(plugin.DockLeft, body.W) >= sideDockMinScreen
}

func (m *Model) dockOnScreen(dock plugin.Dock) bool {
	return m.dockShown(dock) && (m.dockHasRoom(dock) || m.docks[dock].drawer)
}

func (m *Model) drawerDock() (plugin.Dock, bool) {
	for dock := range m.docks {
		if m.docks[dock].drawer && m.dockShown(plugin.Dock(dock)) && !m.dockHasRoom(plugin.Dock(dock)) {
			return plugin.Dock(dock), true
		}
	}
	return 0, false
}

func (m *Model) closeDrawers() {
	for dock := range m.docks {
		m.docks[dock].drawer = false
	}
}

func (m *Model) layoutDrawer(l *frameLayout) {
	dock, open := m.drawerDock()
	if !open {
		return
	}
	size := m.docks[dock].size
	side := min(size, max(0, l.editor.W-drawerOutsideColumns), max(l.editor.W/2, l.editor.W-minEditorWidth))
	switch dock {
	case plugin.DockLeft:
		l.left, l.editor = l.editor.SplitLeft(side)
		l.document = l.editor
	case plugin.DockRight:
		l.editor, l.right = l.editor.SplitRight(side)
		l.document = l.editor
	case plugin.DockBottom:
		l.editor, l.bottom = l.editor.SplitBottom(min(size, max(0, l.editor.H-drawerOutsideRows)))
	}
}

func (m *Model) showPanel(id string) {
	p, ok := m.registry.Panel(id)
	if !ok {
		return
	}
	m.docks[p.Dock].active = id
	m.makeRoomBeside(p.Dock)
	if m.dockHasRoom(p.Dock) {
		m.docks[p.Dock].visible = true
	} else {
		m.openDrawer(p.Dock, id)
	}
	m.persistDocks()
}

const roomForBothSideDocks = 100

func (m *Model) makeRoomBeside(dock plugin.Dock) {
	switch {
	case dock == plugin.DockLeft:
		m.sidebarMadeRoom = false
	case dock == plugin.DockRight && m.width < roomForBothSideDocks && m.docks[plugin.DockLeft].visible && !m.docks[plugin.DockRight].visible && m.dockHasRoom(dock):
		m.docks[plugin.DockLeft].visible, m.sidebarMadeRoom = false, true
		m.layout = m.computeLayout()
	}
}

func (m *Model) openDrawer(dock plugin.Dock, id string) {
	m.setFocus(focusTarget{kind: focusPanel, panel: id})
	m.docks[dock].drawer = true
}

func (m *Model) hidePanel(id string) {
	p, ok := m.registry.Panel(id)
	if !ok {
		return
	}
	active, shown := m.dockPanel(p.Dock)
	if !shown || active.ID != id {
		return
	}
	if m.docks[p.Dock].drawer {
		m.setFocus(focusTarget{})
	}
	m.docks[p.Dock].drawer = false
	m.docks[p.Dock].visible = false
	if m.focus.kind == focusPanel && m.focus.panel == id {
		m.focus = focusTarget{}
	}
	if p.Dock == plugin.DockRight && m.sidebarMadeRoom {
		m.docks[plugin.DockLeft].visible, m.sidebarMadeRoom = true, false
	}
	m.persistDocks()
}

func (m *Model) panelVisible(id string) bool {
	p, ok := m.registry.Panel(id)
	if !ok || !m.dockOnScreen(p.Dock) {
		return false
	}
	active, _ := m.dockPanel(p.Dock)
	return active.ID == id
}

func (m *Model) stepPanel(delta int) {
	dock := m.steppedDock()
	panels := m.registry.Panels(dock)
	if len(panels) == 0 {
		return
	}
	active, _ := m.dockPanel(dock)
	next := 0
	for i, p := range panels {
		if p.ID == active.ID {
			next = i
		}
	}
	if m.dockOnScreen(dock) {
		next = (next + delta + len(panels)) % len(panels)
	}
	if m.dockFocused(dock) || !m.dockHasRoom(dock) {
		m.focusPanel(panels[next].ID)
		return
	}
	m.showPanel(panels[next].ID)
}

func (m *Model) steppedDock() plugin.Dock {
	if p, ok := m.focusedPanel(); ok {
		return p.Dock
	}
	for _, dock := range []plugin.Dock{plugin.DockLeft, plugin.DockRight, plugin.DockBottom} {
		if m.dockOnScreen(dock) && len(m.registry.Panels(dock)) > 1 {
			return dock
		}
	}
	return plugin.DockLeft
}

const (
	nextPanelCommand     = "view.next-panel"
	previousPanelCommand = "view.previous-panel"
)

func (m *Model) registerDockCommands() {
	h := m.hostFor(shellOwner)
	h.AddCommand(plugin.Command{
		ID: nextPanelCommand, Title: "Next Panel in Dock", Category: "View", Keys: []string{"alt+pgdown"},
		Run: func() { m.stepPanel(1) },
	})
	h.AddCommand(plugin.Command{
		ID: "file.reopen-closed-tab", Title: "Reopen Closed Tab", Category: "File", Keys: []string{"ctrl+shift+t", "alt+shift+r"},
		Enabled: func() bool { _, ok := m.reopenable(); return ok },
		Run:     m.reopenClosedTab,
	})
	h.AddCommand(plugin.Command{
		ID: previousPanelCommand, Title: "Previous Panel in Dock", Category: "View", Keys: []string{"alt+pgup"},
		Run: func() { m.stepPanel(-1) },
	})
}

var dockTabSteps = map[string]int{"tab": 1, "ctrl+pgdown": 1, "shift+tab": -1, "ctrl+pgup": -1}

func (m *Model) stepDockTab(dock plugin.Dock, key string) bool {
	delta, ok := dockTabSteps[key]
	if !ok || len(m.registry.Panels(dock)) < 2 {
		return false
	}
	m.stepPanel(delta)
	return true
}

func (m *Model) shownPanels() (shown [3]string) {
	for dock := range m.docks {
		if p, ok := m.dockPanel(plugin.Dock(dock)); ok && m.dockOnScreen(plugin.Dock(dock)) {
			shown[dock] = p.ID
		}
	}
	return shown
}

func (m *Model) runFocusingShownPanel(id string) bool {
	before, focus := m.shownPanels(), m.focus
	ran := m.runCommand(id)
	if !ran || m.focus != focus {
		return ran
	}
	for dock, panel := range m.shownPanels() {
		if panel != "" && panel != before[dock] {
			m.focusPanel(panel)
			break
		}
	}
	return ran
}

func (m *Model) togglePanel(id string) {
	if m.panelVisible(id) {
		m.hidePanel(id)
		return
	}
	m.showPanel(id)
}

func (m *Model) focusPanel(id string) {
	m.showPanel(id)
	if m.panelVisible(id) {
		m.setFocus(focusTarget{kind: focusPanel, panel: id})
	}
}

func (m *Model) setFocus(target focusTarget) {
	if target == m.focus {
		return
	}
	m.notifyPanelFocus(m.focus, false)
	m.focus = target
	m.closeDrawers()
	m.notifyPanelFocus(m.focus, true)
	m.hideCompletion(true)
	if target.kind == focusPanel {
		m.blurDockedOverlays()
	}
}

func (m *Model) blurDockedOverlays() {
	for _, o := range m.overlays {
		if aware, ok := o.spec.Component.(plugin.FocusAware); ok && o.docked() {
			aware.FocusChanged(false)
		}
	}
}

func (m *Model) notifyPanelFocus(target focusTarget, focused bool) {
	if target.kind != focusPanel {
		return
	}
	if p, ok := m.registry.Panel(target.panel); ok {
		if aware, ok := p.Component.(plugin.FocusAware); ok {
			aware.FocusChanged(focused)
		}
	}
}

func (m *Model) focusedPanel() (plugin.Panel, bool) {
	if m.focus.kind != focusPanel || !m.panelVisible(m.focus.panel) {
		return plugin.Panel{}, false
	}
	return m.registry.Panel(m.focus.panel)
}

var dockOptionNames = [...]string{plugin.DockLeft: "left", plugin.DockRight: "right", plugin.DockBottom: "bottom"}

func (m *Model) dockOptions() map[string]any {
	options := map[string]any{}
	for dock, name := range dockOptionNames {
		state := m.docks[dock]
		if state.active != "" {
			options[name+"_panel"] = state.active
		}
		if plugin.Dock(dock) != plugin.DockLeft && state.visible {
			options[name+"_visible"] = true
		}
	}
	return options
}

func (m *Model) restoreDocks() {
	stored := m.settings.Plugins[shellOwner].Options
	for dock, name := range dockOptionNames {
		if id, ok := stored[name+"_panel"].(string); ok {
			m.docks[dock].active = id
		}
		if visible, ok := stored[name+"_visible"].(bool); ok && plugin.Dock(dock) != plugin.DockLeft {
			m.docks[dock].visible = visible
		}
	}
}

func (m *Model) dockOptionsStored(options map[string]any) bool {
	stored := m.settings.Plugins[shellOwner].Options
	for _, name := range dockOptionNames {
		for _, key := range []string{name + "_panel", name + "_visible"} {
			if stored[key] != options[key] {
				return false
			}
		}
	}
	return true
}

func (m *Model) persistDocks() {
	left := m.docks[plugin.DockLeft]
	left.visible = left.visible || m.sidebarMadeRoom
	right, bottom := m.docks[plugin.DockRight], m.docks[plugin.DockBottom]
	s := m.settings
	options := m.dockOptions()
	if s.Sidebar.Visible == left.visible && s.Sidebar.Width == left.size &&
		s.UI.RightPanelWidth == right.size && s.UI.BottomPanelHeight == bottom.size && m.dockOptionsStored(options) {
		return
	}
	m.storeLayout(func(s *settings.Settings) {
		s.Sidebar.Visible, s.Sidebar.Width = left.visible, left.size
		s.UI.RightPanelWidth, s.UI.BottomPanelHeight = right.size, bottom.size
		shell := s.Plugins[shellOwner]
		merged := map[string]any{}
		for key, value := range shell.Options {
			merged[key] = value
		}
		for _, name := range dockOptionNames {
			delete(merged, name+"_panel")
			delete(merged, name+"_visible")
		}
		for key, value := range options {
			merged[key] = value
		}
		shell.Enabled, shell.Options = true, merged
		s.Plugins[shellOwner] = shell
	})
}

func (m *Model) storeLayout(change func(s *settings.Settings)) {
	next := m.settings
	next.Plugins = clonePlugins(m.settings.Plugins)
	change(&next)
	next.Validate()
	if m.settingsSaved(next) {
		return
	}
	m.settings = next
	if err := m.saveSettings(next); err != nil {
		m.opts.Logf("save layout: %v", err)
	}
}

func (m *Model) drawDock(c draw.Canvas, dock plugin.Dock, r draw.Rect) {
	if r.Empty() {
		return
	}
	panel, ok := m.dockPanel(dock)
	if !ok {
		return
	}
	area := c.Sub(r)
	surface := c.Style(theme.Sidebar)
	area.Clear(surface)
	content := area.Bounds()
	switch dock {
	case plugin.DockLeft:
		content, _ = content.SplitRight(1)
		m.drawSplitter(area, dock, draw.Rect{X: r.W - 1, W: 1, H: r.H}, r)
	case plugin.DockRight:
		_, content = content.SplitLeft(1)
		m.drawSplitter(area, dock, draw.Rect{W: 1, H: r.H}, r)
	}
	header, body := content.SplitTop(1)
	m.drawDockHeader(area.Sub(header), dock, panel, r)
	focused := m.focus.kind == focusPanel && m.focus.panel == panel.ID && !m.modalOpen() && !m.menuBar.IsOpen()
	bodyCanvas := area.Sub(body)
	component := panel.Component
	bodyCanvas.OnMouse(bodyCanvas.Bounds(), func(e draw.MouseEvent) { component.HandleMouse(e) })
	component.Draw(bodyCanvas, focused)
	m.panelRects[dock] = bodyCanvas.ScreenRect()
}

func (m *Model) dockFocused(dock plugin.Dock) bool {
	if m.focus.kind != focusPanel || m.modalOpen() || m.menusOpen() {
		return false
	}
	active, ok := m.dockPanel(dock)
	return ok && active.ID == m.focus.panel
}

func (m *Model) dockBorder(c draw.Canvas, dock plugin.Dock) draw.Style {
	if m.dockFocused(dock) {
		st := c.StyleOn(theme.BorderFocused, theme.Sidebar)
		if th, phase, ok := m.themeAnimFrame(); ok {
			st.FG = draw.FromThemeColor(th.GlowColor(st.FG.Color, st.BG.Color, phase, 3.0))
		}
		return st
	}
	st := c.StyleOn(theme.Border, theme.Sidebar)
	if th, phase, ok := m.themeAnimFrame(); ok {
		st.FG = draw.FromThemeColor(th.GlowColor(st.FG.Color, st.BG.Color, phase, 2.0))
	}
	return st
}

func (m *Model) dockBorderAt(c draw.Canvas, dock plugin.Dock, offset int) draw.Style {
	st := m.dockBorder(c, dock)
	th, phase, ok := m.themeAnimFrame()
	if !ok {
		return st
	}
	accent := draw.FromThemeColor(th.AnimatedAccent(phase, offset, st.BG.Color, 3.0))
	if m.dockFocused(dock) || th.Animation.Kind == theme.AnimRGB {
		st.FG = accent
		return st
	}
	st.FG = st.FG.Mix(accent, 0.55)
	return st
}

func (m *Model) drawSplitter(c draw.Canvas, dock plugin.Dock, bar, dockRect draw.Rect) {
	glyph := m.icons.Glyph(icons.Splitter)
	for y := 0; y < bar.H; y++ {
		c.Set(bar.X, bar.Y+y, glyph, 1, m.dockBorderAt(c, dock, y))
	}
	c.OnMouse(bar, func(e draw.MouseEvent) { m.resizeDock(dock, dockRect, e) })
}

func (m *Model) resizeDock(dock plugin.Dock, r draw.Rect, e draw.MouseEvent) {
	switch e.Action {
	case draw.MouseDrag:
		switch dock {
		case plugin.DockLeft:
			m.docks[dock].size = min(max(12, e.ScreenX-r.X+1), max(12, m.width-minEditorWidth))
		case plugin.DockRight:
			m.docks[dock].size = min(max(12, r.Right()-e.ScreenX), max(12, m.width-minEditorWidth))
		case plugin.DockBottom:
			m.docks[dock].size = min(max(3, r.Bottom()-e.ScreenY), tallestBottomDock(m.layout.body.H))
		}
	case draw.MouseRelease:
		m.persistDocks()
	}
}

const (
	sideBarStep      = 8
	narrowestSideBar = 12
)

func (m *Model) sideBarShown() bool { return m.dockPinned(plugin.DockLeft) }

func (m *Model) resizeSideBar(delta int) {
	d := &m.docks[plugin.DockLeft]
	d.size = min(max(narrowestSideBar, d.size+delta), max(narrowestSideBar, m.width-minEditorWidth))
	m.persistDocks()
}

type dockTabMode int

const (
	dockTabHidden dockTabMode = iota
	dockTabCompact
	dockTabFull
)

func fitDockTabs(available int, full, compact []int, active, overflowMark int) (modes []dockTabMode, overflow bool) {
	modes = make([]dockTabMode, len(full))
	if len(full) == 0 {
		return modes, false
	}
	active = min(max(active, 0), len(full)-1)
	used := 0
	for i := range full {
		modes[i] = dockTabCompact
		used += compact[i]
	}
	modes[active] = dockTabFull
	used += full[active] - compact[active]
	if used <= available {
		for i := range full {
			if i != active && used-compact[i]+full[i] <= available {
				modes[i] = dockTabFull
				used += full[i] - compact[i]
			}
		}
		return modes, false
	}
	for i := len(full) - 1; i >= 0 && used+overflowMark > available; i-- {
		if i != active {
			modes[i] = dockTabHidden
			used -= compact[i]
		}
	}
	return modes, true
}

func (m *Model) dockTabLabels(p plugin.Panel) (full, compact string) {
	icon := m.icons.Glyph(p.Icon)
	if icon == "" {
		return " " + p.Title + " ", " " + draw.Truncate(p.Title, 1, "") + " "
	}
	return " " + icon + " " + p.Title + " ", " " + icon + " "
}

func (m *Model) drawDockHeader(c draw.Canvas, dock plugin.Dock, active plugin.Panel, dockRect draw.Rect) {
	surface := c.Style(theme.Sidebar)
	muted := c.StyleOn(theme.TextMuted, theme.Sidebar)
	c.Clear(surface)
	if dock == plugin.DockBottom {
		glyph := m.icons.Glyph(icons.BorderHorizontal)
		for x := 0; x < c.Width(); x++ {
			c.Set(x, 0, glyph, 1, m.dockBorderAt(c, dock, x))
		}
		c.OnMouse(c.Bounds(), func(e draw.MouseEvent) { m.resizeDock(dock, dockRect, e) })
	}
	panels := m.registry.Panels(dock)
	full, compact := make([]int, len(panels)), make([]int, len(panels))
	activeIndex := 0
	for i, p := range panels {
		wide, narrow := m.dockTabLabels(p)
		full[i], compact[i] = draw.TextWidth(wide), draw.TextWidth(narrow)
		if p.ID == active.ID {
			activeIndex = i
		}
	}
	more := " " + m.icons.Glyph(icons.More) + " "
	modes, overflow := fitDockTabs(c.Width()-1, full, compact, activeIndex, draw.TextWidth(more))
	x, limit := 1, c.Width()
	if overflow {
		limit -= draw.TextWidth(more)
	}
	shownCount, shownWidth := measureDockTabs(modes, full, compact)
	gap := fitGap(m.density().dockTabGap, shownWidth, shownCount-1, limit-1)
	drawn := 0
	for i, p := range panels {
		if modes[i] == dockTabHidden {
			continue
		}
		if drawn > 0 {
			x += gap
		}
		x += m.drawDockTab(c, dock, p, p.ID == active.ID, modes[i], x, limit, muted)
		drawn++
	}
	if !overflow {
		return
	}
	m.drawDockOverflow(c, dock, x, more, muted)
}

func measureDockTabs(modes []dockTabMode, full, compact []int) (count, width int) {
	for i, mode := range modes {
		switch mode {
		case dockTabFull:
			count++
			width += full[i]
		case dockTabCompact:
			count++
			width += compact[i]
		}
	}
	return count, width
}

func (m *Model) drawDockTab(c draw.Canvas, dock plugin.Dock, p plugin.Panel, isActive bool, mode dockTabMode, x, limit int, muted draw.Style) int {
	st := muted
	if isActive {
		st = c.StyleOn(theme.SidebarDirectory, theme.Sidebar).With(draw.Bold)
		if th, phase, ok := m.themeAnimFrame(); ok {
			st.FG = draw.FromThemeColor(th.AnimatedAccent(phase, 0, st.BG.Color, 4.5))
		}
		if m.dockFocused(dock) {
			st.Underline = draw.UnderlineSingle
		}
	}
	label, short := m.dockTabLabels(p)
	if mode == dockTabCompact {
		label = short
	}
	w := c.TextTruncated(x, 0, limit-x, label, st)
	id := p.ID
	c.OnMouse(draw.Rect{X: x, W: w, H: 1}, func(e draw.MouseEvent) {
		if e.Action == draw.MousePress && e.Button == draw.ButtonLeft {
			m.focusPanel(id)
		}
	})
	return w
}

func (m *Model) drawDockOverflow(c draw.Canvas, dock plugin.Dock, x int, more string, muted draw.Style) {
	w := c.TextMax(x, 0, c.Width()-x, more, muted)
	c.OnMouse(draw.Rect{X: x, W: w, H: 1}, func(e draw.MouseEvent) {
		if e.Action == draw.MousePress && e.Button == draw.ButtonLeft {
			m.popupMenu(e.ScreenX, e.ScreenY+1, m.dockPanelMenu(dock))
		}
	})
}

func (m *Model) dockPanelMenu(dock plugin.Dock) []plugin.MenuItem {
	var items []plugin.MenuItem
	for _, p := range m.registry.Panels(dock) {
		id := p.ID
		items = append(items, plugin.MenuItem{
			Title: p.Title, Radio: true,
			Checked: func() bool { return m.panelVisible(id) },
			Run:     func() { m.focusPanel(id) },
		})
	}
	return items
}
