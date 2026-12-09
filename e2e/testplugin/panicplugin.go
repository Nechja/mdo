package testplugin

import (
	"strings"
	"time"

	"mdoffice/internal/core/theme"
	"mdoffice/internal/icons"
	"mdoffice/internal/plugin"
	"mdoffice/internal/ui/draw"
)

const (
	PanicID          = "testpanic"
	MenuPanic        = "Panic"
	panicMagicWord   = "KABOOM"
	panicPanelID     = PanicID + ".panel"
	panicMarkedWord  = "fragile"
	panicSegmentText = "panic plugin alive"
)

type PanicPlugin struct {
	h          plugin.Host
	panelArmed bool
}

func NewPanicPlugin() *PanicPlugin { return &PanicPlugin{} }

func (p *PanicPlugin) Manifest() plugin.Manifest {
	return plugin.Manifest{ID: PanicID, Name: "Test Panic", Description: "Panics on demand to prove plugin isolation"}
}

func (p *PanicPlugin) Activate(h plugin.Host) {
	p.h = h
	p.command("crash-command", "Crash in a Command", func() { panic("command exploded") })
	p.command("crash-async-work", "Crash in Background Work", func() {
		h.Go(func() any { panic("background work exploded") }, func(any) {})
	})
	p.command("crash-async-done", "Crash When Background Work Completes", func() {
		h.Go(func() any { return nil }, func(any) { panic("completion exploded") })
	})
	p.command("crash-timer", "Crash in a Timer", func() {
		h.After(50*time.Millisecond, func() { panic("timer exploded") })
	})
	p.command("crash-overlay", "Crash While Drawing an Overlay", func() {
		h.OpenOverlay(plugin.Overlay{Component: explodingComponent{}, Title: "Doomed", Modal: true})
	})
	p.command("arm-panel", "Crash the Panel on Its Next Draw", func() { p.panelArmed = true })
	p.command("show-panel", "Show the Fragile Panel", func() { h.ShowPanel(panicPanelID) })
	h.AddMenuItems(MenuPanic, 10,
		plugin.CommandItem(PanicID+".crash-command"),
		plugin.CommandItem(PanicID+".crash-async-work"),
		plugin.ActionItem("Crash in a Menu Action", func() { panic("menu action exploded") }),
	)
	h.AddDecorator(p.decorate)
	h.AddPanel(plugin.Panel{ID: panicPanelID, Title: "Fragile", Icon: icons.Warning, Dock: plugin.DockRight, Order: 20, Component: fragilePanel{p}})
	h.AddStatusSegment(plugin.StatusSegment{ID: PanicID + ".alive", Side: plugin.SideLeft, Priority: 30, Text: func() string { return panicSegmentText }})
}

func (p *PanicPlugin) command(id, title string, run func(), keys ...string) {
	p.h.AddCommand(plugin.Command{ID: PanicID + "." + id, Title: title, Category: "Panic", Keys: keys, Run: run})
}

func (p *PanicPlugin) decorate(d plugin.Document, line int) plugin.LineDecorations {
	text := d.Buffer().Line(line)
	if strings.Contains(text, panicMagicWord) {
		panic("decorator exploded on " + panicMagicWord)
	}
	var out plugin.LineDecorations
	for _, start := range wordStarts(text, panicMarkedWord) {
		out.Spans = append(out.Spans, plugin.SpanDecoration{Start: start, End: start + len(panicMarkedWord), Role: theme.DiagError})
	}
	return out
}

type fragilePanel struct{ p *PanicPlugin }

func (f fragilePanel) Draw(c draw.Canvas, focused bool) {
	if f.p.panelArmed {
		panic("panel exploded while drawing")
	}
	c.TextTruncated(1, 0, c.Width()-2, "Fragile panel is intact", c.StyleOn(theme.Text, theme.Sidebar))
}

func (fragilePanel) HandleKey(plugin.KeyEvent) bool     { return false }
func (fragilePanel) HandleMouse(plugin.MouseEvent) bool { return false }

type explodingComponent struct{}

func (explodingComponent) Draw(draw.Canvas, bool)             { panic("overlay exploded while drawing") }
func (explodingComponent) HandleKey(plugin.KeyEvent) bool     { return false }
func (explodingComponent) HandleMouse(plugin.MouseEvent) bool { return false }
