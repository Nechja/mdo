package settingsui

import (
	"mdoffice/internal/plugin"
)

const (
	ID          = "settingsui"
	openCommand = "settingsui.open"
)

type Plugin struct {
	h      plugin.Host
	dialog *dialog
	handle plugin.OverlayHandle
}

func New() *Plugin { return &Plugin{} }

func (p *Plugin) Manifest() plugin.Manifest {
	return plugin.Manifest{ID: ID, Name: "Preferences", Description: "A Preferences dialog for every setting, key binding and plugin"}
}

func (p *Plugin) Activate(h plugin.Host) {
	p.h = h
	h.AddCommand(plugin.Command{
		ID: openCommand, Title: "Preferences…", Category: "File",
		Keys: []string{"ctrl+,", "shift+f9"},
		Run:  p.open,
	})
	h.AddMenuItems(plugin.MenuFile, 80, plugin.CommandItem(openCommand))
}

func (p *Plugin) open() {
	if p.handle != nil && p.handle.Open() {
		return
	}
	d := newDialog(p.h)
	p.dialog = d
	p.handle = p.h.OpenOverlay(plugin.Overlay{
		Component: d, Title: "Preferences", Modal: true, DismissOutside: true, Measure: measureDialog,
		OnClose: func() { p.dialog, p.handle = nil, nil },
	})
	d.close = p.handle.Close
}

func measureDialog(maxW, maxH int) (w, h int) {
	return min(maxW, 96), min(maxH, 28)
}
