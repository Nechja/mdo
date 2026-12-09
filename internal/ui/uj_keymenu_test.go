package ui

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"mdoffice/internal/plugin"
	"mdoffice/internal/ui/draw"
)

type menuPanel struct{ chosen string }

func (p *menuPanel) Draw(c draw.Canvas, focused bool)     { c.Text(0, 0, "rows", draw.Style{}) }
func (p *menuPanel) HandleKey(e plugin.KeyEvent) bool     { return false }
func (p *menuPanel) HandleMouse(e plugin.MouseEvent) bool { return false }
func (p *menuPanel) KeyMenu() (x, y int, items []plugin.MenuItem) {
	return 2, 3, []plugin.MenuItem{plugin.ActionItem("Row Action", func() { p.chosen = "row" })}
}

type menuPanelPlugin struct{ panel *menuPanel }

func (p *menuPanelPlugin) Manifest() plugin.Manifest { return plugin.Manifest{ID: "menu-panel"} }

func (p *menuPanelPlugin) Activate(h plugin.Host) {
	h.AddPanel(plugin.Panel{ID: "menu-panel.list", Title: "Listy", Dock: plugin.DockRight, Component: p.panel})
	h.AddCommand(plugin.Command{ID: "menu-panel.focus", Title: "Focus Listy", Run: func() { h.FocusPanel("menu-panel.list") }})
}

func TestUJShiftF10OpensTheFocusedPanelsMenu(t *testing.T) {
	p := &menuPanelPlugin{panel: &menuPanel{}}
	h := newHarness(t, map[string]string{"a.md": "alpha\n"}, p)
	h.m.runCommand("menu-panel.focus")
	h.send(tea.KeyPressMsg{})
	h.key(tea.KeyF10, tea.ModShift, "")
	if !strings.Contains(h.screen(), "Row Action") {
		t.Fatalf("no menu:\n%s", h.screen())
	}
	h.key(tea.KeyEnter, 0, "")
	if p.panel.chosen != "row" {
		t.Fatalf("menu item did not run")
	}
}
