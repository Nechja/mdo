package testplugin

import (
	"fmt"
	"strings"

	"mdoffice/internal/core/buffer"
	"mdoffice/internal/core/fuzzy"
	"mdoffice/internal/core/theme"
	"mdoffice/internal/icons"
	"mdoffice/internal/plugin"
	"mdoffice/internal/ui/draw"
	"mdoffice/internal/ui/widget"
)

const (
	outlinePanelID   = ID + ".outline"
	inspectorPanelID = ID + ".inspector"
	eventsPanelID    = ID + ".events"
)

func (p *Plugin) registerPanels() {
	p.outline = newOutlinePanel(p)
	p.inspector = &inspectorPanel{p: p}
	p.h.AddPanel(plugin.Panel{ID: outlinePanelID, Title: "Outline", Icon: icons.Outline, Dock: plugin.DockLeft, Order: 10, Component: p.outline})
	p.h.AddPanel(plugin.Panel{ID: inspectorPanelID, Title: "Inspector", Icon: icons.Info, Dock: plugin.DockRight, Component: p.inspector})
	p.h.AddPanel(plugin.Panel{ID: eventsPanelID, Title: "Events", Icon: icons.Clock, Dock: plugin.DockBottom, Component: p.events})
	p.h.AddDocumentListener(func(plugin.DocumentEvent) { p.outline.refresh() })
	p.panelCommands("outline", "Outline", outlinePanelID)
	p.panelCommands("inspector", "Inspector", inspectorPanelID)
	p.panelCommands("events", "Events", eventsPanelID)
	p.command("toggle-events-key", "Toggle Events Panel", func() { p.h.TogglePanel(eventsPanelID) }, "f2")
	p.command("panel-state", "Log Panel Visibility", func() {
		p.events.add("panels outline=%v inspector=%v events=%v",
			p.h.PanelVisible(outlinePanelID), p.h.PanelVisible(inspectorPanelID), p.h.PanelVisible(eventsPanelID))
	})
	p.command("focus-editor", "Focus the Editor", p.h.FocusEditor)
}

func (p *Plugin) panelCommands(name, title, panelID string) {
	p.command("show-"+name, "Show "+title+" Panel", func() { p.h.ShowPanel(panelID) })
	p.command("hide-"+name, "Hide "+title+" Panel", func() { p.h.HidePanel(panelID) })
	p.command("focus-"+name, "Focus "+title+" Panel", func() { p.h.FocusPanel(panelID) })
	p.h.AddCommand(plugin.Command{
		ID: ID + ".toggle-" + name, Title: title + " Panel", Category: "Test",
		Checked: func() bool { return p.h.PanelVisible(panelID) },
		Run:     func() { p.h.TogglePanel(panelID) },
	})
	p.h.AddMenuItems(plugin.MenuView, 25, plugin.CommandItem(ID+".toggle-"+name))
}

type outlineHeading struct {
	line  int
	level int
	title string
}

type outlinePanel struct {
	p        *Plugin
	filter   *widget.Input
	list     *widget.List
	headings []outlineHeading
}

func newOutlinePanel(p *Plugin) *outlinePanel {
	o := &outlinePanel{p: p, filter: widget.NewInput(), list: widget.NewList()}
	o.filter.Placeholder = "Filter headings"
	o.filter.Prefix = "⌕ "
	o.filter.OnChange = func(string) { o.refresh() }
	o.list.EmptyText = "No headings"
	o.list.AcceptOnClick = true
	o.list.OnAccept = o.jumpTo
	return o
}

func headingsOf(d plugin.Document) []outlineHeading {
	var out []outlineHeading
	b := d.Buffer()
	for i := 0; i < b.LineCount(); i++ {
		if level := d.Markdown().HeadingLevel(i); level > 0 {
			out = append(out, outlineHeading{line: i, level: level, title: strings.TrimSpace(strings.TrimLeft(b.Line(i), "#"))})
		}
	}
	return out
}

func (o *outlinePanel) refresh() {
	o.headings = nil
	d := o.p.h.ActiveDocument()
	if d == nil {
		o.list.SetRows(nil)
		return
	}
	all := headingsOf(d)
	titles := make([]string, len(all))
	for i, h := range all {
		titles[i] = h.title
	}
	var rows []widget.Row
	for _, r := range fuzzy.Rank(o.filter.Value(), titles) {
		h := all[r.Index]
		indent := strings.Repeat("  ", h.level-1)
		positions := make([]int, len(r.Positions))
		for i, pos := range r.Positions {
			positions[i] = pos + len(indent)
		}
		o.headings = append(o.headings, h)
		rows = append(rows, widget.Row{Label: indent + h.title, Hint: fmt.Sprintf("L%d", h.line+1), Positions: positions})
	}
	o.list.SetRows(rows)
}

func (o *outlinePanel) jumpTo(index int) {
	d := o.p.h.ActiveDocument()
	if d == nil || index < 0 || index >= len(o.headings) {
		return
	}
	o.p.h.RevealPosition(d, buffer.Pos{Line: o.headings[index].line})
	o.p.h.FocusEditor()
}

func (o *outlinePanel) Draw(c draw.Canvas, focused bool) {
	if c.Height() < 2 {
		return
	}
	o.filter.Draw(c.Sub(draw.Rect{X: 1, W: c.Width() - 2, H: 1}), focused)
	o.list.Draw(c.Sub(draw.Rect{Y: 1, W: c.Width(), H: c.Height() - 1}), focused)
}

func (o *outlinePanel) HandleKey(e plugin.KeyEvent) bool {
	switch e.Key {
	case "up", "down", "pgup", "pgdown", "enter":
		return o.list.HandleKey(e)
	}
	return o.filter.HandleKey(e)
}

func (o *outlinePanel) HandleMouse(plugin.MouseEvent) bool { return false }

func (o *outlinePanel) HandlePaste(text string) bool { return o.filter.HandlePaste(text) }

func (o *outlinePanel) FocusChanged(focused bool) {
	o.p.events.add("outline focused=%v", focused)
}

type inspectorPanel struct {
	p            *Plugin
	bodyX, bodyY int
	bodyClicked  bool
	zoneX, zoneY int
	presses      int
	wheel        int
}

var inspectorButton = draw.Rect{X: 1, Y: 5, W: 16, H: 1}

func (i *inspectorPanel) Draw(c draw.Canvas, focused bool) {
	text := c.StyleOn(theme.Text, theme.Sidebar)
	muted := c.StyleOn(theme.TextMuted, theme.Sidebar)
	lines := []string{"No document", "", "Body click: none", fmt.Sprintf("Wheel: %d", i.wheel)}
	if d := i.p.h.ActiveDocument(); d != nil {
		cur := d.Buffer().Cursor()
		lines[0] = "Doc: " + d.Name()
		lines[1] = fmt.Sprintf("Cursor: %d:%d", cur.Line+1, cur.Col+1)
	}
	if i.bodyClicked {
		lines[2] = fmt.Sprintf("Body click: %d,%d", i.bodyX, i.bodyY)
	}
	for y, line := range lines {
		c.TextTruncated(1, y, c.Width()-2, line, text)
	}
	button := c.Style(theme.Button)
	if focused {
		button = c.Style(theme.ButtonFocused)
	}
	c.Fill(inspectorButton, button)
	c.TextTruncated(inspectorButton.X+1, inspectorButton.Y, inspectorButton.W-2, fmt.Sprintf("Pressed %d", i.presses), button)
	c.OnMouse(inspectorButton, i.pressButton)
	c.TextTruncated(1, 6, c.Width()-2, fmt.Sprintf("Zone click: %d,%d", i.zoneX, i.zoneY), muted)
	state := "Panel is not focused"
	if focused {
		state = "Focused: + and - count"
	}
	c.TextTruncated(1, 8, c.Width()-2, state, muted)
}

func (i *inspectorPanel) pressButton(e draw.MouseEvent) {
	if e.Action == draw.MousePress && e.Button == draw.ButtonLeft {
		i.presses++
		i.zoneX, i.zoneY = e.X, e.Y
	}
}

func (i *inspectorPanel) HandleKey(e plugin.KeyEvent) bool {
	switch e.Text {
	case "+":
		i.presses++
	case "-":
		i.presses--
	default:
		return false
	}
	return true
}

func (i *inspectorPanel) HandleMouse(e plugin.MouseEvent) bool {
	switch e.Action {
	case draw.MousePress:
		i.bodyX, i.bodyY, i.bodyClicked = e.X, e.Y, true
	case draw.MouseWheel:
		i.wheel += e.WheelY
	default:
		return false
	}
	return true
}
