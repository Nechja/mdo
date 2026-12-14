package diagrams

import (
	"strings"

	"mdoffice/internal/core/buffer"
	"mdoffice/internal/core/diagram"
	"mdoffice/internal/core/diagram/graph"
	"mdoffice/internal/core/diagram/mermaid"
	"mdoffice/internal/core/templates"
	"mdoffice/internal/icons"
	"mdoffice/internal/plugin"
)

func builtinDiagrams() []templates.Template {
	return templates.OfKind(templates.Builtins(), templates.Diagram)
}

func (p *Plugin) templateItems() []plugin.PickItem {
	var items []plugin.PickItem
	for _, t := range builtinDiagrams() {
		items = append(items, plugin.PickItem{Label: t.Name, Detail: t.Description, Icon: icons.Diagram, HasIcon: true, Data: t})
	}
	return items
}

func (p *Plugin) pickInsert() {
	p.pickInsertWith(false)
}

func (p *Plugin) pickInsertAndOpen() {
	p.pickInsertWith(true)
}

func (p *Plugin) pickInsertWith(openAfter bool) {
	p.h.Pick(plugin.PickOptions{
		Title: "Insert Diagram", Placeholder: "What kind of diagram?", Items: p.templateItems(),
		OnAccept: func(item plugin.PickItem) { p.insertTemplate(item.Data.(templates.Template), openAfter) },
	})
}

func (p *Plugin) pickNewDocument() {
	p.h.Pick(plugin.PickOptions{
		Title: "New Diagram", Placeholder: "What kind of diagram?", Items: p.templateItems(),
		OnAccept: func(item plugin.PickItem) { p.newDocument(item.Data.(templates.Template)) },
	})
}

func firstDiagram(lines []string) (diagram.Block, bool) {
	for _, b := range diagram.FindBlocks(lines) {
		if b.Closed {
			return b, true
		}
	}
	return diagram.Block{}, false
}

func visual(body []string) bool {
	d := mermaid.Parse(body)
	return (d.Kind == graph.Flowchart || d.Kind == graph.State) && !d.TooLarge()
}

func (p *Plugin) newDocument(t templates.Template) {
	p.openCreated(p.h.NewDocument(t.Body))
}

func (p *Plugin) openCreated(d plugin.Document) {
	lines := d.Buffer().Lines()
	b, ok := firstDiagram(lines)
	if !ok {
		p.h.RevealPosition(d, buffer.Pos{})
		return
	}
	if visual(lines[b.Start+1 : b.End]) {
		p.report(AppName, p.h.OpenView(d, viewID, b.Start))
		return
	}
	last := max(b.Start, b.End-1)
	p.h.RevealPosition(d, buffer.Pos{Line: last, Col: len(lines[last])})
}

func (p *Plugin) insertTemplate(t templates.Template, openAfter bool) {
	d := p.h.ActiveDocument()
	if d == nil {
		p.newDocument(t)
		return
	}
	source := strings.Split(t.Body, "\n")
	found, ok := firstDiagram(source)
	if !ok {
		return
	}
	body := source[found.Start+1 : found.End]
	line := d.Buffer().Cursor().Line
	if v := p.activeView(); v != nil {
		line = v.block.End
		v.backToWrite()
	}
	block := diagram.Fenced(body)
	start, err := insertBlock(d, block, line)
	if err != nil {
		p.report("Insert Diagram", err)
		return
	}
	if visual(body) {
		if openAfter {
			p.report(AppName, p.h.OpenView(d, viewID, start))
			return
		}
		below, err := lineBelow(d, start+len(block)-1)
		if err != nil {
			p.report("Insert Diagram", err)
			return
		}
		d.Buffer().MoveTo(below, false)
		p.h.RevealPosition(d, below)
		p.h.Toast(plugin.ToastInfo, p.h.CommandKeys(editCommand)+" edits the diagram visually")
		return
	}
	last := start + len(body)
	end := buffer.Pos{Line: last, Col: len(d.Buffer().Line(last))}
	d.Buffer().MoveTo(end, false)
	p.h.RevealPosition(d, end)
}
