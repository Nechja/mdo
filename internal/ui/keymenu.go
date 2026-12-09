package ui

import (
	"mdoffice/internal/plugin"
	"mdoffice/internal/ui/draw"
)

func (m *Model) keyMenuOwner() (provider plugin.KeyMenu, owner string, at draw.Rect, ok bool) {
	if panel, focused := m.focusedPanel(); focused {
		component := panel.Component
		if g, guarded := component.(guardedComponent); guarded {
			component = g.inner
		}
		provider, ok = component.(plugin.KeyMenu)
		return provider, m.registry.PanelOwner(panel.ID), m.panelRects[panel.Dock], ok
	}
	if t := m.currentTab(); t != nil && t.view != nil && m.focus.kind == focusEditor {
		provider, ok = t.view.(plugin.KeyMenu)
		return provider, t.viewOwner, m.viewRect, ok
	}
	return nil, "", draw.Rect{}, false
}

func (m *Model) keyMenuAvailable() bool {
	if _, _, _, ok := m.keyMenuOwner(); ok {
		return true
	}
	return m.textEditorFocused()
}

func (m *Model) openKeyMenu() {
	provider, owner, at, ok := m.keyMenuOwner()
	if !ok {
		if m.textEditorFocused() {
			m.openContextMenuAtCursor()
		}
		return
	}
	var (
		x, y  int
		items []plugin.MenuItem
	)
	m.registry.Guard(owner, func() { x, y, items = provider.KeyMenu() })
	if len(items) == 0 {
		return
	}
	x = min(max(0, x), max(0, at.W-1))
	y = min(max(0, y), max(0, at.H-1))
	m.popupMenu(at.X+x, at.Y+y+1, m.hostFor(owner).guardItems(items))
}
