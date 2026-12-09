package diagrams

import (
	"strings"

	"mdoffice/internal/core/buffer"
	"mdoffice/internal/core/diagram"
	"mdoffice/internal/icons"
	"mdoffice/internal/plugin"
)

type template struct {
	id, name, detail string
	visual           bool
	body             []string
}

var templates = []template{
	{id: "flowchart", name: "Flowchart", detail: "boxes and arrows, starts with two steps", visual: true, body: []string{
		"flowchart LR",
		"    first[First step] --> next[Next step]",
	}},
	{id: "flowchart-example", name: "Flowchart Example", detail: "a worked example with a decision", visual: true, body: []string{
		"flowchart TD",
		"    start([Start]) --> idea[Have an idea]",
		"    idea --> check{Worth it?}",
		"    check -->|Yes| build[Build it]",
		"    check -->|No| stop([Stop])",
	}},
	{id: "sequence", name: "Sequence Diagram", detail: "who sends what to whom, in order", body: []string{
		"sequenceDiagram",
		"    actor U as User",
		"    participant A as App",
		"    U->>A: Sign in",
		"    A-->>U: Welcome back",
	}},
	{id: "class", name: "Class Diagram", detail: "types, fields, methods and how they relate", body: []string{
		"classDiagram",
		"    class Animal {",
		"        +String name",
		"        +speak()",
		"    }",
		"    class Dog",
		"    Animal <|-- Dog",
	}},
	{id: "state", name: "State Diagram", detail: "states and the events that move between them", visual: true, body: []string{
		"stateDiagram-v2",
		"    [*] --> Idle",
		"    Idle --> Working: start",
		"    Working --> Idle: done",
		"    Working --> [*]",
	}},
	{id: "er", name: "ER Diagram", detail: "entities, their fields and relationships", body: []string{
		"erDiagram",
		"    CUSTOMER ||--o{ ORDER : places",
		"    CUSTOMER {",
		"        string name",
		"    }",
		"    ORDER {",
		"        int id PK",
		"    }",
	}},
	{id: "pie", name: "Pie Chart", detail: "parts of a whole as slices", body: []string{
		"pie title Budget",
		"    \"Rent\" : 50",
		"    \"Food\" : 30",
		"    \"Fun\" : 20",
	}},
	{id: "mindmap", name: "Mind Map", detail: "an idea and its branches", body: []string{
		"mindmap",
		"  root((Project))",
		"    Goals",
		"      Ship it",
		"    Risks",
		"      Time",
	}},
}

func (p *Plugin) templateItems() []plugin.PickItem {
	items := make([]plugin.PickItem, len(templates))
	for i, t := range templates {
		items[i] = plugin.PickItem{Label: t.name, Detail: t.detail, Icon: icons.Diagram, HasIcon: true, Data: t}
	}
	return items
}

func (p *Plugin) pickInsert() {
	p.h.Pick(plugin.PickOptions{
		Title: "Insert Diagram", Placeholder: "What kind of diagram?", Items: p.templateItems(),
		OnAccept: func(item plugin.PickItem) { p.insertTemplate(item.Data.(template)) },
	})
}

func (p *Plugin) pickNewDocument() {
	p.h.Pick(plugin.PickOptions{
		Title: "New Diagram", Placeholder: "What kind of diagram?", Items: p.templateItems(),
		OnAccept: func(item plugin.PickItem) { p.newDocument(item.Data.(template)) },
	})
}

func (p *Plugin) newDocument(t template) {
	block := diagram.Fenced(t.body)
	d := p.h.NewDocument("# " + t.name + "\n\n" + strings.Join(block, "\n") + "\n")
	if t.visual {
		p.report(AppName, p.h.OpenView(d, viewID, 2))
		return
	}
	p.h.RevealPosition(d, buffer.Pos{Line: 3 + len(t.body) - 1, Col: len(t.body[len(t.body)-1])})
}

func (p *Plugin) insertTemplate(t template) {
	d := p.h.ActiveDocument()
	if d == nil {
		p.newDocument(t)
		return
	}
	line := d.Buffer().Cursor().Line
	if v := p.activeView(); v != nil {
		line = v.block.End
		v.backToWrite()
	}
	block := diagram.Fenced(t.body)
	start, err := insertBlock(d, block, line)
	if err != nil {
		p.report("Insert Diagram", err)
		return
	}
	if t.visual {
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
	last := start + len(t.body)
	end := buffer.Pos{Line: last, Col: len(d.Buffer().Line(last))}
	d.Buffer().MoveTo(end, false)
	p.h.RevealPosition(d, end)
}
