package edit

import (
	"slices"
	"strings"

	"mdoffice/internal/core/diagram/graph"
	"mdoffice/internal/core/diagram/mermaid"
)

type patch struct {
	start, end int
	text       string
}

type change struct {
	lines   []string
	d       *graph.Diagram
	src     *mermaid.Source
	patches map[int][]patch
	inserts map[int][]string
}

func begin(lines []string) *change {
	d, src := mermaid.Analyze(lines)
	return &change{lines: lines, d: d, src: src, patches: map[int][]patch{}, inserts: map[int][]string{}}
}

func (c *change) patch(line, start, end int, text string) {
	c.patches[line] = append(c.patches[line], patch{start, end, text})
}

func (c *change) insert(before int, lines ...string) {
	c.inserts[before] = append(c.inserts[before], lines...)
}

func (c *change) appendLines(lines ...string) { c.insert(c.appendAt(), lines...) }

func (c *change) appendAt() int {
	pins := map[int]bool{}
	for _, st := range c.src.Statements {
		if st.Kind == mermaid.StmtPin {
			pins[st.Line] = true
		}
	}
	for i := len(c.lines) - 1; i >= 0; i-- {
		if strings.TrimSpace(c.lines[i]) != "" && !pins[i] {
			return i + 1
		}
	}
	return len(c.lines)
}

func onlySeparators(s string) bool {
	return strings.Trim(s, " \t;\r") == ""
}

func (c *change) done() []string {
	out := make([]string, 0, len(c.lines)+4)
	for i, line := range c.lines {
		out = append(out, c.inserts[i]...)
		ps := c.patches[i]
		if len(ps) == 0 {
			out = append(out, line)
			continue
		}
		slices.SortFunc(ps, func(a, b patch) int { return b.start - a.start })
		edited := line
		for _, p := range ps {
			if p.start < 0 || p.end > len(edited) || p.start > p.end {
				continue
			}
			edited = edited[:p.start] + p.text + edited[p.end:]
		}
		if onlySeparators(edited) && !onlySeparators(line) {
			continue
		}
		out = append(out, strings.Split(edited, "\n")...)
	}
	return append(out, c.inserts[len(c.lines)]...)
}

func (c *change) unchanged() []string { return slices.Clone(c.lines) }

func (c *change) text(line int, s mermaid.Span) string { return c.lines[line][s.Start:s.End] }

func (c *change) lineIndent(line int) string {
	l := c.lines[line]
	return l[:len(l)-len(strings.TrimLeft(l, " \t"))]
}

func (c *change) baseIndent() string {
	for _, st := range c.src.Statements {
		switch st.Kind {
		case mermaid.StmtHeader, mermaid.StmtComment, mermaid.StmtPin:
			continue
		}
		if st.Depth == 0 && st.Line != c.src.Header {
			return c.lineIndent(st.Line)
		}
	}
	return "    "
}

func (c *change) unit() string {
	for k, st := range c.src.Statements {
		if st.Kind != mermaid.StmtSubgraph {
			continue
		}
		outer := c.lineIndent(st.Line)
		for _, inner := range c.src.Statements[k+1:] {
			if inner.Depth == st.Depth+1 && inner.Line != st.Line {
				if in := c.lineIndent(inner.Line); len(in) > len(outer) && strings.HasPrefix(in, outer) {
					return in[len(outer):]
				}
				break
			}
		}
	}
	if base := c.baseIndent(); base != "" {
		return base
	}
	return "    "
}

func (c *change) deleteStatement(st mermaid.Statement) {
	line := c.lines[st.Line]
	end := st.Span.End
	if j := skipSpace(line, end); j < len(line) && line[j] == ';' {
		end = j + 1
	}
	c.patch(st.Line, st.Span.Start, end, "")
}

func skipSpace(s string, i int) int {
	for i < len(s) && (s[i] == ' ' || s[i] == '\t') {
		i++
	}
	return i
}

func (c *change) groupEnd(id string) (mermaid.Statement, bool) {
	for _, st := range c.src.Statements {
		if st.Kind == mermaid.StmtEnd && st.Group == id {
			return st, true
		}
	}
	return mermaid.Statement{}, false
}

func (c *change) insertInto(parent string, lines ...string) {
	if parent != "" {
		if end, ok := c.groupEnd(parent); ok {
			indent := c.lineIndent(end.Line) + c.unit()
			for i := range lines {
				lines[i] = indent + lines[i]
			}
			c.insert(end.Line, lines...)
			return
		}
	}
	indent := c.baseIndent()
	for i := range lines {
		lines[i] = indent + lines[i]
	}
	c.appendLines(lines...)
}

func (c *change) editable() bool {
	return c.d.Kind == graph.Flowchart || c.d.Kind == graph.State
}

func (c *change) mentionedOutside(id string, skip int) bool {
	for k, st := range c.src.Statements {
		if k == skip {
			continue
		}
		switch st.Kind {
		case mermaid.StmtChain:
			for _, g := range st.Groups {
				for _, r := range g {
					if r.ID == id {
						return true
					}
				}
			}
		case mermaid.StmtState, mermaid.StmtDescription:
			if len(st.Targets) > 0 && st.Targets[0] == id {
				return true
			}
		}
	}
	return false
}
