package proofing

import (
	"fmt"

	"mdoffice/internal/core/buffer"
	"mdoffice/internal/plugin"
)

const (
	NextCommand     = "proofing.next"
	PreviousCommand = "proofing.previous"
	QuickFixCommand = "proofing.quick-fix"
	PanelCommand    = "proofing.problems"
	PanelID         = "proofing.problems"

	menuTextInset = 2
)

type member struct {
	plugin string
	host   plugin.Host
	source Source
}

type Hub struct {
	host    plugin.Host
	owner   string
	members []member
	panel   *panel
	visited Kind
}

var shared = &Hub{}

func Attach(h plugin.Host, pluginID string, s Source) *Hub {
	shared.members = append(shared.members, member{plugin: pluginID, host: h, source: s})
	shared.Adopt(h, pluginID)
	return shared
}

func (hub *Hub) Adopt(h plugin.Host, pluginID string) {
	if hub.host != nil && running(hub.host)[hub.owner] {
		return
	}
	hub.host, hub.owner = h, pluginID
	hub.register()
}

func running(h plugin.Host) map[string]bool {
	directory, ok := h.(plugin.PluginDirectory)
	if !ok {
		return nil
	}
	active := map[string]bool{}
	for _, status := range directory.PluginStatuses() {
		active[status.Manifest.ID] = status.Active
	}
	return active
}

func (hub *Hub) sources() []Source {
	active := running(hub.host)
	var out []Source
	for _, m := range hub.members {
		if active == nil || active[m.plugin] {
			out = append(out, m.source)
		}
	}
	return out
}

func (hub *Hub) Problems(d plugin.Document) []Problem {
	var all []Problem
	for _, s := range hub.sources() {
		for _, p := range s.Problems(d) {
			p.source = s
			all = append(all, p)
		}
	}
	sortProblems(all)
	return all
}

func (hub *Hub) revision() uint64 {
	var sum uint64
	for i, s := range hub.sources() {
		sum += s.Revision() + uint64(i+1)
	}
	return sum
}

func (hub *Hub) problemAt(d plugin.Document, pos buffer.Pos) (Problem, bool) {
	for _, p := range hub.Problems(d) {
		if p.Touches(pos) {
			return p, true
		}
	}
	return Problem{}, false
}

func (hub *Hub) register() {
	h := hub.host
	hasDocument := func() bool { return h.ActiveDocument() != nil }
	h.AddCommand(plugin.Command{
		ID: NextCommand, Title: "Next Problem", Category: "Tools", Keys: []string{"f7"},
		Enabled: hasDocument, Run: func() { hub.step(Following, "first") },
	})
	h.AddCommand(plugin.Command{
		ID: PreviousCommand, Title: "Previous Problem", Category: "Tools", Keys: []string{"shift+f7"},
		Enabled: hasDocument, Run: func() { hub.step(Preceding, "last") },
	})
	h.AddCommand(plugin.Command{
		ID: QuickFixCommand, Title: "Quick Fix…", Category: "Tools", Keys: []string{"alt+j", "ctrl+."},
		Enabled: hasDocument, Run: hub.quickFix,
	})
	hub.panel = newPanel(hub)
	h.AddPanel(plugin.Panel{ID: PanelID, Title: "Problems", Icon: panelIcon, Dock: plugin.DockBottom, Order: 20, Component: hub.panel})
	h.AddCommand(plugin.Command{
		ID: PanelCommand, Title: "Problems Panel", Category: "View", Keys: []string{"alt+p"},
		Checked: func() bool { return h.PanelVisible(PanelID) },
		Run:     hub.togglePanel,
	})
	h.AddMenuItems(plugin.MenuTools, 20,
		plugin.CommandItem(NextCommand), plugin.CommandItem(PreviousCommand), plugin.CommandItem(QuickFixCommand))
	h.AddMenuItems(plugin.MenuView, 25, plugin.CommandItem(PanelCommand))
}

func (hub *Hub) togglePanel() {
	h := hub.host
	if h.PanelVisible(PanelID) {
		h.HidePanel(PanelID)
		h.FocusEditor()
		return
	}
	h.FocusPanel(PanelID)
}

func (hub *Hub) ShowPanel() { hub.host.FocusPanel(PanelID) }

func (hub *Hub) step(pick func([]Problem, buffer.Range, Kind) (int, bool), edge string) {
	h := hub.host
	d := h.ActiveDocument()
	if d == nil {
		return
	}
	problems := hub.Problems(d)
	index, wrapped := pick(problems, d.Buffer().Selection().Range(), hub.visited)
	if index < 0 {
		h.SetStatusMessage("No spelling or grammar problems")
		return
	}
	hub.reveal(d, problems[index])
	position := fmt.Sprintf("Problem %d of %d", index+1, len(problems))
	if wrapped {
		position += " (wrapped to the " + edge + ")"
	}
	h.SetStatusMessage(position)
}

func (hub *Hub) reveal(d plugin.Document, p Problem) {
	h := hub.host
	hub.visited = p.Kind
	h.FocusEditor()
	h.RevealRange(d, p.Range)
	hover := hub.Hover(p)
	h.Post(func() {
		if h.ActiveDocument() == d && d.Buffer().Selection().Range() == p.Range {
			h.ShowHover(d, p.Range.Start, hover)
		}
	})
}

func (hub *Hub) Hover(p Problem) plugin.Hover {
	lines := []string{p.Message}
	switch {
	case p.Suggestion != "":
		lines = append(lines, "Suggestion: "+p.Suggestion)
	case p.HasFix:
		lines = append(lines, "Suggestion: remove it")
	}
	if keys := hub.host.CommandKeys(QuickFixCommand); keys != "" {
		lines = append(lines, keys+" for quick fixes")
	}
	return plugin.Hover{Range: p.Range, Title: p.Kind.Label(), Lines: lines}
}

func (hub *Hub) quickFix() {
	h := hub.host
	d := h.ActiveDocument()
	if d == nil {
		return
	}
	cursor := d.Buffer().Cursor()
	p, ok := hub.problemAt(d, cursor)
	if !ok {
		h.SetStatusMessage("No spelling or grammar problem at the cursor")
		return
	}
	x, y, ok := h.CursorScreenPosition()
	if !ok {
		h.FocusEditor()
		h.RevealPosition(d, cursor)
		if x, y, ok = h.CursorScreenPosition(); !ok {
			return
		}
	}
	h.PopupMenu(max(0, x-cellsBack(d, p, cursor)-menuTextInset), y+1, p.source.Actions(d, p))
}

func cellsBack(d plugin.Document, p Problem, cursor buffer.Pos) int {
	if p.Range.Start.Line != cursor.Line {
		return 0
	}
	b := d.Buffer()
	return max(0, b.CellOf(cursor)-b.CellOf(p.Range.Start))
}
