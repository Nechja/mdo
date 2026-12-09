package mermaid

import (
	"strconv"
	"strings"

	"mdoffice/internal/core/diagram/graph"
)

type mindBracket struct {
	open, close string
	shape       graph.Shape
}

var mindBrackets = []mindBracket{
	{"((", "))", graph.ShapeCircle},
	{"))", "((", graph.ShapeHexagon},
	{"{{", "}}", graph.ShapeHexagon},
	{"(-", "-)", graph.ShapeRound},
	{"[", "]", graph.ShapeRect},
	{"(", ")", graph.ShapeRound},
	{")", "(", graph.ShapeRound},
}

type mindLevel struct {
	indent int
	id     string
}

func indentWidth(line string) int {
	width := 0
	for _, c := range line {
		switch c {
		case ' ':
			width++
		case '\t':
			width += 4
		default:
			return width
		}
	}
	return width
}

func (p *parser) mindmap(body int) {
	p.d.Direction = graph.LeftRight
	var stack []mindLevel
	count := 0
	root := ""
	for i := body; i < len(p.lines); i++ {
		if p.comment(i) {
			continue
		}
		line := p.lines[i]
		text := strings.TrimSpace(line)
		if text == "" {
			continue
		}
		p.src.add(Statement{Line: i, Kind: StmtOther, Span: Span{leadingSpace(line), trimRightSpace(line, len(line))}})
		if strings.HasPrefix(text, "::icon(") || strings.HasPrefix(text, ":::") {
			continue
		}
		id, label, shape := mindNode(text)
		if id == "" {
			count++
			id = "m" + strconv.Itoa(count)
			for p.nodes[id] != nil {
				count++
				id = "m" + strconv.Itoa(count)
			}
		}
		if p.nodes[id] != nil {
			p.problem(i, leadingSpace(line), "the name "+id+" is already used in this mindmap")
			continue
		}
		indent := indentWidth(line)
		for len(stack) > 0 && stack[len(stack)-1].indent >= indent {
			stack = stack[:len(stack)-1]
		}
		if len(stack) == 0 && root != "" {
			p.problem(i, leadingSpace(line), "a mindmap has one root: indent this line under it")
			stack = append(stack, mindLevel{indent: -1, id: root})
		}
		n := p.node(id, i)
		n.Implicit, n.Label, n.Shape = false, label, shape
		if len(stack) > 0 {
			p.addEdge(&graph.Edge{From: stack[len(stack)-1].id, To: id, Line: i})
		} else {
			root = id
		}
		stack = append(stack, mindLevel{indent: indent, id: id})
	}
}

func mindNode(text string) (id, label string, shape graph.Shape) {
	if at := strings.Index(text, ":::"); at >= 0 {
		text = strings.TrimSpace(text[:at])
	}
	stop := idEnd(text, 0, len(text))
	for _, b := range mindBrackets {
		rest := text[stop:]
		if strings.HasPrefix(rest, b.open) && strings.HasSuffix(rest, b.close) && len(rest) >= len(b.open)+len(b.close) {
			return text[:stop], cleanLabel(rest[len(b.open) : len(rest)-len(b.close)]), b.shape
		}
	}
	return "", cleanLabel(text), graph.ShapeRound
}
