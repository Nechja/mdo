package outline

import (
	"strconv"
	"strings"
	"time"

	"mdoffice/internal/core/buffer"
	"mdoffice/internal/icons"
	"mdoffice/internal/plugin"
)

const (
	ID      = "outline"
	panelID = "outline.panel"

	rescanDelay     = 150 * time.Millisecond
	synchronousScan = 4000
	panelOrder      = 20
)

type Plugin struct {
	h          plugin.Host
	panel      *panel
	docID      int
	hasDoc     bool
	version    uint64
	scanned    bool
	generation int
	headings   []heading
	rescan     func()
}

func New() *Plugin { return &Plugin{} }

func (p *Plugin) Manifest() plugin.Manifest {
	return plugin.Manifest{ID: ID, Name: "Outline", Description: "Heading tree of the active document and Go to Heading"}
}

func (p *Plugin) Activate(h plugin.Host) {
	p.h = h
	p.panel = newPanel(p)
	p.rescan = h.Debounce(rescanDelay, p.scan)
	h.AddPanel(plugin.Panel{ID: panelID, Title: "Outline", Icon: icons.Outline, Dock: plugin.DockLeft, Order: panelOrder, Component: p.panel})
	h.AddDocumentListener(p.documentEvent)
	h.AddCursorListener(func(d plugin.Document) { p.panel.followCursor(d) })
	h.AddCommand(plugin.Command{
		ID: "outline.toggle", Title: "Outline", Category: "View",
		Checked: func() bool { return h.PanelVisible(panelID) },
		Run:     func() { h.TogglePanel(panelID) },
	})
	h.AddCommand(plugin.Command{ID: "outline.focus", Title: "Focus Outline", Category: "View", Run: func() { h.FocusPanel(panelID) }})
	h.AddCommand(plugin.Command{
		ID: "outline.go-to-heading", Title: "Go to Heading…", Category: "Go", Keys: []string{"ctrl+shift+o", "alt+m"},
		Enabled: func() bool { return p.document() != nil },
		Run:     p.goToHeading,
	})
	h.AddCommand(plugin.Command{ID: "outline.collapse-all", Title: "Outline: Collapse All", Category: "View", Enabled: p.hasHeadings, Run: p.panel.collapseAll})
	h.AddCommand(plugin.Command{ID: "outline.expand-all", Title: "Outline: Expand All", Category: "View", Enabled: p.hasHeadings, Run: p.panel.expandAll})
	h.AddMenuItems(plugin.MenuView, 25, plugin.CommandItem("outline.toggle"))
	h.AddMenuItems(plugin.MenuGo, 10, plugin.CommandItem("outline.go-to-heading"))
	h.AddMenuItems(plugin.MenuGo, 20, plugin.CommandItem("outline.focus"))
}

func (p *Plugin) document() plugin.Document { return p.h.ActiveDocument() }

func (p *Plugin) hasHeadings() bool { return p.document() != nil && len(p.headings) > 0 }

func (p *Plugin) documentEvent(e plugin.DocumentEvent) {
	switch e.Kind {
	case plugin.DocumentActivated, plugin.DocumentOpened:
		p.scan()
	case plugin.DocumentChanged:
		if active := p.document(); active != nil && active.ID() == e.Doc.ID() {
			p.rescan()
		}
	case plugin.DocumentClosed:
		p.h.Post(p.scan)
	}
}

func snapshot(b *buffer.Buffer) []string {
	lines := make([]string, b.LineCount())
	for i := range lines {
		lines[i] = b.Line(i)
	}
	return lines
}

func (p *Plugin) scan() {
	d := p.document()
	p.generation++
	if d == nil {
		p.hasDoc, p.scanned, p.headings = false, false, nil
		p.panel.refresh()
		return
	}
	b := d.Buffer()
	if p.hasDoc && p.docID == d.ID() && p.scanned && p.version == b.Version() {
		return
	}
	if !p.hasDoc || p.docID != d.ID() {
		p.headings, p.scanned = nil, false
		p.panel.reset()
	}
	p.hasDoc, p.docID = true, d.ID()
	lines, version, generation := snapshot(b), b.Version(), p.generation
	if len(lines) <= synchronousScan {
		p.accept(d, scanHeadings(lines), version)
		return
	}
	plugin.Async(p.h, func() ([]heading, error) { return scanHeadings(lines), nil }, func(found []heading, _ error) {
		if generation == p.generation {
			p.accept(d, found, version)
		}
	})
}

func (p *Plugin) accept(d plugin.Document, found []heading, version uint64) {
	p.panel.carry(carried(p.headings, found))
	p.headings, p.version, p.scanned = found, version, true
	p.panel.refresh()
	p.panel.followCursor(d)
}

func (p *Plugin) current(d plugin.Document) int {
	if d == nil || !p.hasDoc || d.ID() != p.docID {
		return -1
	}
	return headingAt(p.headings, d.Buffer().Cursor().Line)
}

func (p *Plugin) jump(index int) {
	d := p.document()
	if d == nil || index < 0 || index >= len(p.headings) {
		return
	}
	shown := len(p.headings)
	if len(p.freshHeadings(d)) != shown {
		return
	}
	if p.h.ActiveViewID(d) != "" {
		p.h.CloseView(d)
	}
	p.h.RevealPosition(d, buffer.Pos{Line: p.headings[index].line})
}

func (p *Plugin) freshHeadings(d plugin.Document) []heading {
	if p.hasDoc && p.docID == d.ID() && p.scanned && p.version == d.Buffer().Version() {
		return p.headings
	}
	p.generation++
	p.hasDoc, p.docID = true, d.ID()
	p.accept(d, scanHeadings(snapshot(d.Buffer())), d.Buffer().Version())
	return p.headings
}

func (p *Plugin) goToHeading() {
	d := p.document()
	if d == nil {
		return
	}
	b := d.Buffer()
	headings := p.freshHeadings(d)
	if len(headings) == 0 {
		p.h.Toast(plugin.ToastInfo, "This document has no headings yet")
		return
	}
	origin := b.Selection()
	_, originRow, originVisible := p.h.CursorScreenPosition()
	current := headingAt(headings, origin.Head.Line)
	items := make([]plugin.PickItem, len(headings))
	for i, h := range headings {
		items[i] = plugin.PickItem{
			Label: strings.Repeat("  ", h.depth) + h.title, FilterText: h.title,
			Detail: "H" + strconv.Itoa(h.level), Hint: "Ln " + strconv.Itoa(h.line+1),
			Current: i == current, Data: h.line,
		}
	}
	reveal := func(item plugin.PickItem) { p.h.RevealPosition(d, buffer.Pos{Line: item.Data.(int)}) }
	p.h.Pick(plugin.PickOptions{
		Title: "Go to Heading", Placeholder: "Type to filter headings", Items: items,
		EmptyText:   "No headings match",
		OnHighlight: reveal,
		OnAccept: func(item plugin.PickItem) {
			reveal(item)
			p.h.FocusEditor()
		},
		OnCancel: func() {
			p.h.RevealRange(d, origin.Range())
			b.SetSelection(origin)
			if originVisible {
				p.scrollCursorToRow(originRow)
			}
		},
	})
}

func (p *Plugin) scrollCursorToRow(want int) {
	_, height := p.h.ScreenSize()
	for range height {
		_, row, visible := p.h.CursorScreenPosition()
		if !visible || row == want {
			return
		}
		action := "scroll-line-down"
		if row < want {
			action = "scroll-line-up"
		}
		if !p.h.EditorAction(action) {
			return
		}
		if _, moved, still := p.h.CursorScreenPosition(); !still || moved == row {
			if !still {
				p.h.EditorAction(opposite(action))
			}
			return
		}
	}
}

func opposite(action string) string {
	if action == "scroll-line-up" {
		return "scroll-line-down"
	}
	return "scroll-line-up"
}
