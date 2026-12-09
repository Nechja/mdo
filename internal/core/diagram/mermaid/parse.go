package mermaid

import (
	"strings"

	"mdoffice/internal/core/diagram/graph"
)

type parser struct {
	lines []string
	d     *graph.Diagram
	src   *Source
	nodes map[string]*graph.Node
	pins  []pin
}

type pin struct {
	id string
	at graph.Point
}

func Parse(lines []string) *graph.Diagram {
	d, _ := Analyze(lines)
	return d
}

func Analyze(lines []string) (d *graph.Diagram, src *Source) {
	p := &parser{
		lines: lines,
		d:     &graph.Diagram{Kind: graph.Flowchart, Classes: map[string]graph.Style{}},
		src:   &Source{Header: -1},
		nodes: map[string]*graph.Node{},
	}
	defer func() {
		if r := recover(); r != nil {
			d = &graph.Diagram{Kind: graph.Unknown, Classes: map[string]graph.Style{},
				Problems: []graph.Problem{{Message: "this diagram could not be read"}}}
			src = &Source{Header: -1, Kind: graph.Unknown}
		}
	}()
	p.run()
	return p.d, p.src
}

var headers = map[string]graph.Kind{
	"flowchart": graph.Flowchart, "graph": graph.Flowchart, "flowchart-elk": graph.Flowchart,
	"sequencediagram": graph.Sequence, "classdiagram": graph.Class, "classdiagram-v2": graph.Class,
	"statediagram": graph.State, "statediagram-v2": graph.State, "erdiagram": graph.ER,
	"mindmap": graph.Mindmap, "pie": graph.Pie, "gantt": graph.Gantt, "timeline": graph.Timeline,
}

var otherTypes = map[string]string{
	"journey": "user journeys", "gitgraph": "git graphs", "quadrantchart": "quadrant charts",
	"requirementdiagram": "requirement diagrams", "c4context": "C4 diagrams", "c4container": "C4 diagrams",
	"c4component": "C4 diagrams", "c4dynamic": "C4 diagrams", "c4deployment": "C4 diagrams",
	"sankey-beta": "sankey diagrams", "sankey": "sankey diagrams", "xychart-beta": "XY charts", "xychart": "XY charts",
	"block-beta": "block diagrams", "block": "block diagrams", "packet-beta": "packet diagrams", "packet": "packet diagrams",
	"kanban": "kanban boards", "architecture-beta": "architecture diagrams", "radar-beta": "radar charts",
	"treemap-beta": "treemaps", "zenuml": "ZenUML diagrams",
}

func (p *parser) run() {
	start := p.frontMatter()
	header := -1
	for i := start; i < len(p.lines); i++ {
		text := strings.TrimSpace(p.lines[i])
		if text == "" || strings.HasPrefix(text, "%%") {
			p.comment(i)
			continue
		}
		header = i
		break
	}
	if header < 0 {
		p.d.Kind = graph.Flowchart
		p.d.Problems = append(p.d.Problems, graph.Problem{Line: 0, Message: "the diagram is empty: start with a type such as flowchart TD"})
		p.src.Kind = p.d.Kind
		return
	}
	p.src.Header = header
	line := p.lines[header]
	word := firstWord(line)
	kind, known := headers[strings.ToLower(word)]
	p.src.add(Statement{Line: header, Kind: StmtHeader, Span: Span{leadingSpace(line), trimRightSpace(line, len(line))}})
	if !known {
		p.d.Kind = graph.Unknown
		p.src.Kind = graph.Unknown
		message, unsupported := `"`+word+`" is not a Mermaid diagram type: start with flowchart, sequenceDiagram, classDiagram, stateDiagram-v2, erDiagram, mindmap or pie`, false
		if name, other := otherTypes[strings.ToLower(word)]; other {
			message, unsupported = name+" are not drawn yet", true
		}
		p.d.Problems = append(p.d.Problems, graph.Problem{Line: header, Column: runeColumn(line, leadingSpace(line)), Message: message, Unsupported: unsupported})
		return
	}
	p.d.Kind = kind
	p.src.Kind = kind
	body := header + 1
	switch kind {
	case graph.Flowchart:
		p.flowchart(header)
	case graph.Sequence:
		p.sequence(body)
	case graph.Class:
		p.class(body)
	case graph.State:
		p.state(body)
	case graph.ER:
		p.er(body)
	case graph.Mindmap:
		p.mindmap(body)
	case graph.Pie:
		p.pie(header)
	case graph.Gantt:
		p.unsupported(header, "gantt charts are not drawn yet")
	case graph.Timeline:
		p.unsupported(header, "timelines are not drawn yet")
	}
	p.applyPins()
}

func (p *parser) unsupported(header int, message string) {
	line := p.lines[header]
	p.d.Problems = append(p.d.Problems, graph.Problem{Line: header, Column: runeColumn(line, leadingSpace(line)), Message: message, Unsupported: true})
	for i := header + 1; i < len(p.lines); i++ {
		text := strings.TrimSpace(p.lines[i])
		if strings.HasPrefix(text, "title") {
			p.d.Title = strings.TrimSpace(strings.TrimPrefix(text, "title"))
		}
		if strings.HasPrefix(text, "%%") {
			p.comment(i)
		}
	}
}

func (p *parser) frontMatter() int {
	first := 0
	for first < len(p.lines) && strings.TrimSpace(p.lines[first]) == "" {
		first++
	}
	if first >= len(p.lines) || strings.TrimSpace(p.lines[first]) != "---" {
		return 0
	}
	for i := first + 1; i < len(p.lines); i++ {
		text := strings.TrimSpace(p.lines[i])
		if text == "---" {
			return i + 1
		}
		if strings.HasPrefix(text, "title:") {
			p.d.Title = cleanLabel(strings.TrimSpace(strings.TrimPrefix(text, "title:")))
		}
	}
	p.problem(first, 0, "the front matter starting here is never closed with ---")
	return len(p.lines)
}

func (p *parser) comment(i int) bool {
	text := strings.TrimSpace(p.lines[i])
	if !strings.HasPrefix(text, "%%") {
		return false
	}
	line := p.lines[i]
	span := Span{leadingSpace(line), trimRightSpace(line, len(line))}
	if id, at, ok := parsePin(text); ok {
		p.pins = append(p.pins, pin{id: id, at: at})
		p.src.add(Statement{Line: i, Kind: StmtPin, Span: span, Targets: []string{id}})
		return true
	}
	p.src.add(Statement{Line: i, Kind: StmtComment, Span: span})
	return true
}

func (p *parser) applyPins() {
	for _, pn := range p.pins {
		if n := p.nodes[pn.id]; n != nil {
			at := pn.at
			n.Pin = &at
		}
	}
}

func (p *parser) problem(line, offset int, message string) {
	column := 0
	if offset >= 0 && line >= 0 && line < len(p.lines) {
		column = runeColumn(p.lines[line], offset)
	}
	p.d.Problems = append(p.d.Problems, graph.Problem{Line: line, Column: column, Message: message})
}

func (p *parser) node(id string, line int) *graph.Node {
	if n := p.nodes[id]; n != nil {
		return n
	}
	n := &graph.Node{ID: id, Label: id, Line: line, Implicit: true}
	p.nodes[id] = n
	p.d.Nodes = append(p.d.Nodes, n)
	return n
}

func (p *parser) dropNode(id string) {
	n := p.nodes[id]
	if n == nil {
		return
	}
	delete(p.nodes, id)
	for i, m := range p.d.Nodes {
		if m == n {
			p.d.Nodes = append(p.d.Nodes[:i], p.d.Nodes[i+1:]...)
			return
		}
	}
}

func (p *parser) addEdge(e *graph.Edge) int {
	p.d.Edges = append(p.d.Edges, e)
	return len(p.d.Edges) - 1
}

func parseDirection(word string) (graph.Direction, bool) {
	switch strings.ToUpper(strings.TrimRight(word, ";")) {
	case "TD", "TB":
		return graph.TopDown, true
	case "LR":
		return graph.LeftRight, true
	case "BT":
		return graph.BottomUp, true
	case "RL":
		return graph.RightLeft, true
	}
	return graph.TopDown, false
}

func parseStyle(props string, base graph.Style) graph.Style {
	s := base
	for _, part := range splitStyle(props) {
		key, value, ok := strings.Cut(part, ":")
		if !ok {
			continue
		}
		key = strings.ToLower(strings.TrimSpace(key))
		value = strings.TrimSpace(strings.TrimSuffix(strings.TrimSpace(value), ";"))
		switch key {
		case "fill", "background", "background-color":
			if c := normalizeColour(value); c != "" {
				s.Fill = c
			}
		case "stroke", "border-color":
			if c := normalizeColour(value); c != "" {
				s.Stroke = c
			}
		case "color":
			if c := normalizeColour(value); c != "" {
				s.Color = c
			}
		case "stroke-dasharray":
			s.Dashed = value != "" && value != "0" && value != "none"
		case "font-weight":
			s.Bold = value == "bold" || value == "bolder" || value >= "600" && len(value) == 3
		}
	}
	return s
}

func splitList(s string) []string {
	var out []string
	for _, part := range strings.Split(s, ",") {
		if part = strings.TrimSpace(part); part != "" {
			out = append(out, part)
		}
	}
	return out
}

func (p *parser) classDef(i int, rest string) {
	rest = strings.TrimSpace(rest)
	names, props, _ := strings.Cut(rest, " ")
	if names == "" {
		p.problem(i, -1, "classDef needs a name and styles, like classDef warn fill:#fdd")
		return
	}
	for _, name := range splitList(names) {
		p.d.Classes[name] = parseStyle(props, p.d.Classes[name])
	}
}

func (p *parser) assignClass(i int, rest string) []string {
	fields := strings.Fields(rest)
	if len(fields) < 2 {
		p.problem(i, -1, "class needs node names and a class, like class A,B warn")
		return nil
	}
	class := fields[len(fields)-1]
	ids := splitList(strings.Join(fields[:len(fields)-1], " "))
	for _, id := range ids {
		n := p.node(id, i)
		n.Classes = appendUnique(n.Classes, class)
	}
	return ids
}

func appendUnique(list []string, s string) []string {
	for _, x := range list {
		if x == s {
			return list
		}
	}
	return append(list, s)
}

func splitStyle(props string) []string {
	var parts []string
	depth, start := 0, 0
	for i := 0; i < len(props); i++ {
		switch props[i] {
		case '(':
			depth++
		case ')':
			depth = max(0, depth-1)
		case ',':
			if depth == 0 {
				parts = append(parts, props[start:i])
				start = i + 1
			}
		}
	}
	return append(parts, props[start:])
}
