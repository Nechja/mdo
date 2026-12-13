package ui

import (
	"slices"
	"strings"
	"unicode"

	tea "charm.land/bubbletea/v2"

	"mdoffice/internal/plugin"
	"mdoffice/internal/ui/draw"
	"mdoffice/internal/ui/widget"
)

type contextMenu struct {
	menu *widget.Menu
	x, y int
}

type viewMenu struct {
	title string
	items []plugin.MenuItem
}

func (m *Model) activeViewMenu() *viewMenu {
	t := m.currentTab()
	if t == nil || t.view == nil {
		return nil
	}
	provider, ok := t.view.(plugin.MenuProvider)
	if !ok {
		return nil
	}
	var out *viewMenu
	owner := t.viewOwner
	m.registry.Guard(owner, func() {
		title, items := provider.Menu()
		if title != "" && len(items) > 0 {
			out = &viewMenu{title: title, items: m.hostFor(owner).guardItems(items)}
		}
	})
	return out
}

func (m *Model) menuEntriesFor(title string) []widget.MenuEntry {
	if view := m.activeViewMenu(); view != nil && view.title == title {
		return m.menuEntries(view.items)
	}
	return m.menuEntries(m.registry.MenuItems(title))
}

func (m *Model) menuEntries(items []plugin.MenuItem) []widget.MenuEntry {
	entries := make([]widget.MenuEntry, 0, len(items))
	for _, item := range items {
		if entry, ok := m.menuEntry(item); ok {
			entries = append(entries, entry)
		}
	}
	return trimSeparators(entries)
}

func trimSeparators(entries []widget.MenuEntry) []widget.MenuEntry {
	out := entries[:0]
	for _, e := range entries {
		if e.Separator && (len(out) == 0 || out[len(out)-1].Separator) {
			continue
		}
		out = append(out, e)
	}
	for len(out) > 0 && out[len(out)-1].Separator {
		out = out[:len(out)-1]
	}
	return out
}

func (m *Model) menuEntry(item plugin.MenuItem) (widget.MenuEntry, bool) {
	if item.Visible != nil && !item.Visible() {
		return widget.MenuEntry{}, false
	}
	if item.Separator {
		return widget.MenuEntry{Separator: true}, true
	}
	entry := widget.MenuEntry{Title: item.Title, Shortcut: item.Shortcut, Enabled: true, Radio: item.Radio, Primary: item.Primary}
	if item.Command != "" {
		cmd, ok := m.registry.Command(item.Command)
		if !ok {
			return widget.MenuEntry{}, false
		}
		id := item.Command
		if entry.Title == "" {
			entry.Title = cmd.Title
		}
		if routed, ok := m.viewCounterpart(cmd); ok {
			if viewEntry, ok := m.menuEntry(routed); ok {
				viewEntry.Title = m.icons.Label(entry.Title)
				return viewEntry, true
			}
		}
		reachable := m.commandReachable(cmd)
		if !reachable && cmd.Scope == plugin.ScopeEditor && m.viewTabActive() {
			return widget.MenuEntry{}, false
		}
		if reachable && item.Shortcut == "" {
			entry.Shortcut = m.shownKeys(id)
		}
		entry.Enabled = reachable && m.registry.CommandEnabled(id)
		entry.Checkable = cmd.Checked != nil
		entry.Checked = m.registry.CommandChecked(id)
		entry.Run = func() { m.runCommand(id) }
	}
	if item.Enabled != nil {
		entry.Enabled = item.Enabled()
	}
	if item.Checked != nil {
		entry.Checkable = true
		entry.Checked = item.Checked()
	}
	if item.Run != nil {
		entry.Run = item.Run
	}
	switch {
	case item.Dynamic != nil:
		dynamic := item.Dynamic
		entry.Submenu = func() []widget.MenuEntry { return m.menuEntries(dynamic()) }
	case len(item.Submenu) > 0:
		sub := item.Submenu
		if m.viewTabActive() && len(m.menuEntries(sub)) == 0 {
			return widget.MenuEntry{}, false
		}
		entry.Submenu = func() []widget.MenuEntry { return m.menuEntries(sub) }
	}
	if entry.Title == "" {
		return widget.MenuEntry{}, false
	}
	entry.Title = m.icons.Label(entry.Title)
	return entry, true
}

var viewRoutedActions = []string{"undo", "redo", "cut", "copy", "paste", "select-all"}

func (m *Model) viewCounterpart(cmd plugin.Command) (plugin.MenuItem, bool) {
	t := m.currentTab()
	action, editing := strings.CutPrefix(cmd.ID, "editor.")
	if t == nil || t.view == nil || !editing || cmd.Scope != plugin.ScopeEditor || !slices.Contains(viewRoutedActions, action) {
		return plugin.MenuItem{}, false
	}
	view := m.activeViewMenu()
	if view == nil {
		return plugin.MenuItem{}, false
	}
	return findMenuItem(view.items, func(item plugin.MenuItem) bool {
		return item.Command == t.viewOwner+"."+action || (item.Command == "" && item.Title == cmd.Title)
	})
}

func findMenuItem(items []plugin.MenuItem, match func(item plugin.MenuItem) bool) (plugin.MenuItem, bool) {
	for _, item := range items {
		if item.Separator {
			continue
		}
		if len(item.Submenu) == 0 && item.Dynamic == nil && match(item) {
			return item, true
		}
		if found, ok := findMenuItem(item.Submenu, match); ok {
			return found, true
		}
	}
	return plugin.MenuItem{}, false
}

func (m *Model) commandReachable(cmd plugin.Command) bool {
	switch cmd.Scope {
	case plugin.ScopeEditor:
		return m.activeEditor() != nil
	case plugin.ScopeView:
		return m.viewOpen(cmd.View)
	}
	return true
}

func (m *Model) openContextMenu(info plugin.ContextInfo, x, y int) {
	items := m.registry.ContextMenu(info)
	m.popupMenu(x, y, items)
}

func (m *Model) popupMenu(x, y int, items []plugin.MenuItem) {
	entries := m.menuEntries(items)
	if len(entries) == 0 {
		return
	}
	m.menuBar.Close()
	m.hover = nil
	m.hideCompletion(true)
	ctx := &contextMenu{x: x, y: y}
	ctx.menu = widget.NewMenu(entries, func(run func()) {
		if m.context == ctx {
			m.context = nil
		}
		if run != nil {
			run()
		}
	})
	ctx.menu.SetDensity(m.density().widget)
	ctx.menu.SetNavKeys(m.widgetNavKeys())
	m.context = ctx
}

func (m *Model) closeMenus() {
	m.menuBar.Close()
	m.context = nil
}

func (m *Model) menusOpen() bool { return m.menuBar.IsOpen() || m.context != nil }

func (m *Model) drawMenus(c draw.Canvas) {
	if !m.menusOpen() {
		return
	}
	menuBar := m.layout.menuBar
	c.OnMouse(c.Bounds(), func(e draw.MouseEvent) {
		if e.Action != draw.MousePress {
			return
		}
		m.closeMenus()
		m.replayPress = e.Button == draw.ButtonRight
	})
	if m.menuBar.IsOpen() {
		m.drawMenuBar(c.Sub(menuBar))
		m.menuBar.DrawDropdown(c)
	}
	if m.context != nil {
		m.context.menu.DrawAt(c, m.context.x, m.context.y)
	}
}

func (m *Model) currentMenuTitles() []string {
	titles := m.registry.MenuTitles()
	if view := m.activeViewMenu(); view != nil && len(titles) > 0 && !slices.Contains(titles, view.title) {
		titles = slices.Insert(titles, len(titles)-1, view.title)
	}
	return titles
}

func (m *Model) mnemonicShadowed(title string, letter rune) bool {
	resolved := m.keymap.Resolve(nil, "alt+"+string(letter), m.commandActive)
	switch {
	case resolved.Pending:
		return true
	case resolved.Command == "":
		return false
	case title != m.menuSync.viewTitle || title == "":
		return true
	}
	cmd, _ := m.registry.Command(resolved.Command)
	return cmd.Scope == plugin.ScopeView
}

func (m *Model) syncMenuBar() {
	viewTitle := ""
	if view := m.activeViewMenu(); view != nil {
		viewTitle = view.title
	}
	titles := m.currentMenuTitles()
	editorFocused := m.textEditorFocused()
	if m.menuSync.synced && m.menuSync.syncGen == m.menuSync.keymapGen && m.menuSync.editorFocused == editorFocused &&
		viewTitle == m.menuSync.viewTitle && slices.Equal(titles, m.menuBar.Titles()) {
		return
	}
	m.menuSync.synced, m.menuSync.syncGen, m.menuSync.editorFocused, m.menuSync.viewTitle = true, m.menuSync.keymapGen, editorFocused, viewTitle
	m.menuBar.MnemonicBlocked = m.mnemonicShadowed
	m.menuBar.StableMnemonics = plugin.StandardMenus
	m.menuBar.SetDensity(m.density().widget)
	m.menuBar.SetMenus(titles, m.menuEntriesFor)
}

func (m *Model) viewMenuMnemonic(e plugin.KeyEvent) bool {
	if m.chromeHidden() || m.focus.kind != focusEditor || !e.Press.Mod.Contains(tea.ModAlt) || e.Press.Mod.Contains(tea.ModCtrl) || e.Press.Mod.Contains(tea.ModShift) {
		return false
	}
	letter := unicode.ToLower(e.Press.Code)
	if !unicode.IsLetter(letter) || m.activeViewMenu() == nil {
		return false
	}
	m.syncMenuBar()
	if title, ok := m.menuBar.MnemonicTitle(letter); !ok || title != m.menuSync.viewTitle {
		return false
	}
	m.context = nil
	return m.menuBar.OpenByMnemonic(letter)
}

func (m *Model) openMenu(title string) {
	m.context = nil
	m.syncMenuBar()
	titles := m.menuBar.Titles()
	if len(titles) > 0 {
		m.menuBar.Open(max(0, slices.Index(titles, title)))
	}
}

func (m *Model) viewTabActive() bool {
	t := m.currentTab()
	return t != nil && t.view != nil
}
