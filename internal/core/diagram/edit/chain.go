package edit

import (
	"strings"

	"mdoffice/internal/core/diagram/graph"
	"mdoffice/internal/core/diagram/mermaid"
)

type linkSpec struct {
	stroke     graph.Stroke
	head, tail graph.Head
	length     int
	label      string
}

func specOf(l mermaid.Link) linkSpec {
	return linkSpec{stroke: l.Stroke, head: l.Head, tail: l.Tail, length: max(1, l.Length), label: l.Label}
}

func headGlyph(h graph.Head, tail bool) string {
	switch h {
	case graph.HeadArrow:
		if tail {
			return "<"
		}
		return ">"
	case graph.HeadCircle:
		return "o"
	case graph.HeadCross:
		return "x"
	}
	return ""
}

func formatLink(s linkSpec) string {
	var b strings.Builder
	if s.stroke == graph.StrokeInvisible {
		b.WriteString(strings.Repeat("~", 2+s.length))
	} else {
		head, tail := headGlyph(s.head, false), headGlyph(s.tail, true)
		if head == "" {
			tail = ""
		}
		b.WriteString(tail)
		switch s.stroke {
		case graph.StrokeDotted:
			b.WriteString("-" + strings.Repeat(".", s.length) + "-")
		case graph.StrokeThick:
			b.WriteString(strings.Repeat("=", s.length+1+boolInt(head == "")))
		default:
			b.WriteString(strings.Repeat("-", s.length+1+boolInt(head == "")))
		}
		b.WriteString(head)
	}
	if s.label != "" {
		b.WriteString("|" + pipeLabel(s.label) + "|")
	}
	return b.String()
}

func pipeLabel(label string) string {
	q := mermaid.QuoteLabel(label)
	if strings.Contains(q, "|") && !strings.HasPrefix(q, `"`) {
		return `"` + q + `"`
	}
	return q
}

func boolInt(b bool) int {
	if b {
		return 1
	}
	return 0
}

type chainEdge struct {
	index    int
	from, to mermaid.Ref
	link     string
}

func (c *change) chainEdges(st mermaid.Statement) []chainEdge {
	var out []chainEdge
	for k, l := range st.Links {
		text := c.text(st.Line, l.Span)
		n := 0
		for _, from := range st.Groups[k] {
			for _, to := range st.Groups[k+1] {
				index := -1
				if n < len(l.Edges) {
					index = l.Edges[n]
				}
				n++
				out = append(out, chainEdge{index: index, from: from, to: to, link: text})
			}
		}
	}
	return out
}

func (c *change) rebuildChain(si int, edges []chainEdge, dropped map[string]bool) {
	st := c.src.Statements[si]
	emittedRef := map[int]bool{}
	emittedID := map[string]bool{}
	refText := func(r mermaid.Ref) string {
		emittedID[r.ID] = true
		if emittedRef[r.Span.Start] {
			return r.ID
		}
		emittedRef[r.Span.Start] = true
		return c.text(st.Line, r.Span)
	}
	var parts []string
	for _, e := range edges {
		from := refText(e.from)
		parts = append(parts, from+" "+e.link+" "+refText(e.to))
	}
	for _, g := range st.Groups {
		for _, r := range g {
			if dropped[r.ID] || emittedRef[r.Span.Start] || c.d.Group(r.ID) != nil && c.d.Node(r.ID) == nil {
				continue
			}
			decorated := r.Span.End > r.IDSpan.End
			if decorated || !emittedID[r.ID] && !c.mentionedOutside(r.ID, si) {
				parts = append(parts, refText(r))
			}
		}
	}
	text := strings.Join(parts, "\n"+c.lineIndent(st.Line))
	if text == "" {
		c.deleteStatement(st)
		return
	}
	c.patch(st.Line, st.Span.Start, st.Span.End, text)
}

func (c *change) site(edge int) (mermaid.EdgeSite, mermaid.Statement, bool) {
	if edge < 0 || edge >= len(c.src.Edges) {
		return mermaid.EdgeSite{}, mermaid.Statement{}, false
	}
	s := c.src.Edges[edge]
	return s, c.src.Statements[s.Statement], true
}

func (c *change) editLink(edge int, modify func(*linkSpec)) {
	s, st, ok := c.site(edge)
	if !ok {
		return
	}
	link := st.Links[s.Link]
	if c.d.Kind == graph.State {
		spec := specOf(link)
		modify(&spec)
		c.writeTransition(st, st.Groups[0][0].Token, st.Groups[1][0].Token, spec.label)
		return
	}
	spec := specOf(link)
	modify(&spec)
	if len(link.Edges) == 1 {
		c.patch(st.Line, link.Span.Start, link.Span.End, formatLink(spec))
		return
	}
	edges := c.chainEdges(st)
	for i := range edges {
		if edges[i].index == edge {
			edges[i].link = formatLink(spec)
		}
	}
	c.rebuildChain(s.Statement, edges, nil)
}

func (c *change) writeTransition(st mermaid.Statement, from, to, label string) {
	text := from + " --> " + to
	if label = strings.TrimSpace(strings.ReplaceAll(label, "\n", " ")); label != "" {
		text += " : " + label
	}
	c.patch(st.Line, st.Span.Start, st.Span.End, text)
}
