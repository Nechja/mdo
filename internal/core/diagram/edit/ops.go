package edit

import (
	"slices"
	"strconv"
	"strings"

	"mdoffice/internal/core/diagram/graph"
	"mdoffice/internal/core/diagram/mermaid"
)

func NewNodeID(d *graph.Diagram) string {
	for n := 1; ; n++ {
		id := "n" + strconv.Itoa(n)
		if d.Node(id) == nil && d.Group(id) == nil {
			return id
		}
	}
}

func newGroupID(d *graph.Diagram) string {
	for n := 1; ; n++ {
		id := "g" + strconv.Itoa(n)
		if d.Node(id) == nil && d.Group(id) == nil {
			return id
		}
	}
}

var atNames = map[graph.Shape]string{
	graph.ShapeText: "text", graph.ShapeStart: "sm-circ", graph.ShapeEnd: "fr-circ",
	graph.ShapeFork: "fork", graph.ShapeNote: "notch-rect", graph.ShapeActor: "rect",
}

var bracketOf = map[graph.Shape][2]string{
	graph.ShapeRect: {"[", "]"}, graph.ShapeRound: {"(", ")"}, graph.ShapeStadium: {"([", "])"},
	graph.ShapeSubroutine: {"[[", "]]"}, graph.ShapeDatabase: {"[(", ")]"}, graph.ShapeCircle: {"((", "))"},
	graph.ShapeDoubleCircle: {"(((", ")))"}, graph.ShapeDiamond: {"{", "}"}, graph.ShapeHexagon: {"{{", "}}"},
	graph.ShapeParallelogram: {"[/", "/]"}, graph.ShapeParallelogramAlt: {"[\\", "\\]"},
	graph.ShapeTrapezoid: {"[/", "\\]"}, graph.ShapeTrapezoidAlt: {"[\\", "/]"}, graph.ShapeAsymmetric: {">", "]"},
}

func shapeText(shape graph.Shape, label string) string {
	if b, ok := bracketOf[shape]; ok {
		q := mermaid.QuoteLabel(label)
		if label == "" {
			q = `" "`
		}
		if !strings.HasPrefix(q, `"`) && strings.ContainsAny(q, "/\\") {
			q = `"` + q + `"`
		}
		return b[0] + q + b[1]
	}
	name, ok := atNames[shape]
	if !ok {
		name = "rect"
	}
	q := mermaid.QuoteLabel(label)
	if !strings.HasPrefix(q, `"`) {
		q = `"` + q + `"`
	}
	return "@{ shape: " + name + ", label: " + q + " }"
}

func stateLabel(label string) string {
	label = strings.ReplaceAll(label, "\n", " ")
	return strings.ReplaceAll(label, `"`, "'")
}

func AddNode(lines []string, label string, shape graph.Shape) (out []string, id string) {
	c := begin(lines)
	if !c.editable() {
		return c.unchanged(), ""
	}
	id = NewNodeID(c.d)
	if c.d.Kind == graph.State {
		text := id
		if label != "" && label != id {
			text = `state "` + stateLabel(label) + `" as ` + id
		}
		c.insertInto("", text)
		return c.done(), id
	}
	c.insertInto("", id+shapeText(shape, label))
	return c.done(), id
}

func (c *change) refsOf(id string) (first, shaped *mermaid.Ref, line int, shapedLine int) {
	for _, st := range c.src.Statements {
		if st.Kind != mermaid.StmtChain {
			continue
		}
		for _, g := range st.Groups {
			for k := range g {
				r := g[k]
				if r.ID != id {
					continue
				}
				if first == nil {
					first, line = &r, st.Line
				}
				if r.HasShape() {
					shaped, shapedLine = &r, st.Line
				}
			}
		}
	}
	return first, shaped, line, shapedLine
}

func (c *change) setShapeText(id string, shape graph.Shape, label string) {
	first, shaped, line, shapedLine := c.refsOf(id)
	text := shapeText(shape, label)
	switch {
	case shaped != nil:
		c.patch(shapedLine, shaped.Shape.Start, shaped.Shape.End, text)
	case first != nil:
		c.patch(line, first.IDSpan.End, first.IDSpan.End, text)
	default:
		c.insertInto("", id+text)
	}
}

func SetLabel(lines []string, id, label string) []string {
	c := begin(lines)
	n := c.d.Node(id)
	if !c.editable() || n == nil {
		return c.unchanged()
	}
	if c.d.Kind == graph.State {
		c.setStateLabel(id, label)
		return c.done()
	}
	c.setShapeText(id, n.Shape, label)
	return c.done()
}

func (c *change) setStateLabel(id, label string) {
	if mermaid.IsPseudoState(id) {
		return
	}
	var descriptions []mermaid.Statement
	for _, st := range c.src.Statements {
		if len(st.Targets) == 0 || st.Targets[0] != id {
			continue
		}
		switch {
		case st.Kind == mermaid.StmtState && !st.Label.Empty():
			c.patch(st.Line, st.Label.Start, st.Label.End, `"`+stateLabel(label)+`"`)
			return
		case st.Kind == mermaid.StmtDescription:
			descriptions = append(descriptions, st)
		}
	}
	if len(descriptions) > 0 {
		c.patch(descriptions[0].Line, descriptions[0].Span.Start, descriptions[0].Span.End, id+" : "+stateLabel(label))
		for _, st := range descriptions[1:] {
			c.deleteStatement(st)
		}
		return
	}
	for _, st := range c.src.Statements {
		if st.Kind == mermaid.StmtState && st.Targets[0] == id {
			line := c.lines[st.Line]
			if strings.HasPrefix(strings.TrimSpace(line[st.Span.Start:st.Span.End]), "state ") {
				at := st.Span.Start + strings.Index(line[st.Span.Start:], id)
				c.patch(st.Line, at, at, `"`+stateLabel(label)+`" as `)
				return
			}
		}
	}
	c.insertInto(c.d.Node(id).Parent, `state "`+stateLabel(label)+`" as `+id)
}

func SetShape(lines []string, id string, shape graph.Shape) []string {
	c := begin(lines)
	n := c.d.Node(id)
	if c.d.Kind != graph.Flowchart || n == nil || n.Shape == shape {
		return c.unchanged()
	}
	c.setShapeText(id, shape, n.Label)
	return c.done()
}

func AddEdge(lines []string, from, to, label string) []string {
	c := begin(lines)
	a, b := c.d.Node(from), c.d.Node(to)
	if !c.editable() || a == nil && c.d.Group(from) == nil || b == nil && c.d.Group(to) == nil {
		return c.unchanged()
	}
	parent := ""
	if a != nil && b != nil && a.Parent == b.Parent {
		parent = a.Parent
	}
	if c.d.Kind == graph.State {
		text := stateToken(from) + " --> " + stateToken(to)
		if label = stateLabel(label); label != "" {
			text += " : " + label
		}
		c.insertInto(parent, text)
		return c.done()
	}
	c.insertInto(parent, from+" "+formatLink(linkSpec{head: graph.HeadArrow, length: 1, label: label})+" "+to)
	return c.done()
}

func stateToken(id string) string {
	if mermaid.IsPseudoState(id) {
		return mermaid.StartToken
	}
	return id
}

func DeleteEdge(lines []string, edge int) []string {
	c := begin(lines)
	s, st, ok := c.site(edge)
	if !ok || !c.editable() {
		return c.unchanged()
	}
	if c.d.Kind == graph.State {
		c.dropTransition(s.Statement, nil)
		return c.done()
	}
	edges := c.chainEdges(st)
	edges = slices.DeleteFunc(edges, func(e chainEdge) bool { return e.index == edge })
	c.rebuildChain(s.Statement, edges, nil)
	return c.done()
}

func (c *change) dropTransition(si int, dropped map[string]bool) {
	st := c.src.Statements[si]
	var keep []string
	for _, g := range st.Groups {
		r := g[0]
		if dropped[r.ID] || mermaid.IsPseudoState(r.ID) || c.d.Group(r.ID) != nil || slices.Contains(keep, r.Token) || c.mentionedOutside(r.ID, si) {
			continue
		}
		keep = append(keep, r.Token)
	}
	if len(keep) == 0 {
		c.deleteStatement(st)
		return
	}
	c.patch(st.Line, st.Span.Start, st.Span.End, strings.Join(keep, "\n"+c.lineIndent(st.Line)))
}

func SetEdgeLabel(lines []string, edge int, label string) []string {
	c := begin(lines)
	if !c.editable() {
		return c.unchanged()
	}
	c.editLink(edge, func(s *linkSpec) { s.label = label })
	return c.done()
}

func SetEdgeStroke(lines []string, edge int, stroke graph.Stroke) []string {
	c := begin(lines)
	if c.d.Kind != graph.Flowchart {
		return c.unchanged()
	}
	c.editLink(edge, func(s *linkSpec) { s.stroke = stroke })
	return c.done()
}

func ReverseEdge(lines []string, edge int) []string {
	c := begin(lines)
	s, st, ok := c.site(edge)
	if !ok || !c.editable() {
		return c.unchanged()
	}
	if c.d.Kind == graph.State {
		from, to := st.Groups[0][0], st.Groups[1][0]
		if mermaid.IsPseudoState(from.ID) || mermaid.IsPseudoState(to.ID) {
			return c.unchanged()
		}
		c.writeTransition(st, to.Token, from.Token, st.Links[0].Label)
		return c.done()
	}
	link := st.Links[s.Link]
	if len(link.Edges) == 1 && len(st.Groups) == 2 {
		from, to := st.Groups[0][s.From], st.Groups[1][s.To]
		c.patch(st.Line, from.Span.Start, from.Span.End, c.text(st.Line, to.Span))
		c.patch(st.Line, to.Span.Start, to.Span.End, c.text(st.Line, from.Span))
		return c.done()
	}
	edges := c.chainEdges(st)
	for i := range edges {
		if edges[i].index == edge {
			edges[i].from, edges[i].to = edges[i].to, edges[i].from
		}
	}
	c.rebuildChain(s.Statement, edges, nil)
	return c.done()
}

func DeleteNodes(lines []string, ids []string) []string {
	c := begin(lines)
	if !c.editable() || len(ids) == 0 {
		return c.unchanged()
	}
	dropped := map[string]bool{}
	for _, id := range ids {
		dropped[id] = true
	}
	for si, st := range c.src.Statements {
		switch st.Kind {
		case mermaid.StmtChain:
			if !touches(st, dropped) {
				continue
			}
			if c.d.Kind == graph.State {
				c.dropTransition(si, dropped)
				continue
			}
			edges := slices.DeleteFunc(c.chainEdges(st), func(e chainEdge) bool { return dropped[e.from.ID] || dropped[e.to.ID] })
			c.rebuildChain(si, edges, dropped)
		case mermaid.StmtClass:
			c.dropClassTargets(st, dropped)
		case mermaid.StmtStyle, mermaid.StmtClick, mermaid.StmtPin, mermaid.StmtState, mermaid.StmtDescription, mermaid.StmtNote, mermaid.StmtNoteEnd:
			if len(st.Targets) > 0 && dropped[st.Targets[0]] {
				c.deleteStatement(st)
			}
		}
	}
	return c.done()
}

func touches(st mermaid.Statement, ids map[string]bool) bool {
	for _, g := range st.Groups {
		for _, r := range g {
			if ids[r.ID] {
				return true
			}
		}
	}
	return false
}

func (c *change) dropClassTargets(st mermaid.Statement, dropped map[string]bool) {
	kept := slices.DeleteFunc(slices.Clone(st.Targets), func(id string) bool { return dropped[id] })
	if len(kept) == len(st.Targets) {
		return
	}
	if len(kept) == 0 {
		c.deleteStatement(st)
		return
	}
	fields := strings.Fields(c.text(st.Line, st.Span))
	c.patch(st.Line, st.Span.Start, st.Span.End, "class "+strings.Join(kept, ",")+" "+fields[len(fields)-1])
}

func (c *change) pins() map[string]graph.Point {
	out := map[string]graph.Point{}
	for _, n := range c.d.Nodes {
		if n.Pin != nil {
			out[n.ID] = *n.Pin
		}
	}
	for _, st := range c.src.Statements {
		if st.Kind != mermaid.StmtPin {
			continue
		}
		if _, known := out[st.Targets[0]]; !known && c.d.Node(st.Targets[0]) == nil {
			fields := strings.Fields(c.lines[st.Line])
			if len(fields) == 6 {
				x, errX := strconv.Atoi(fields[4])
				y, errY := strconv.Atoi(fields[5])
				if errX == nil && errY == nil {
					out[st.Targets[0]] = graph.Point{X: x, Y: y}
				}
			}
		}
	}
	return out
}

func (c *change) writePins(pins map[string]graph.Point) {
	for _, st := range c.src.Statements {
		if st.Kind == mermaid.StmtPin {
			c.deleteStatement(st)
		}
	}
	ids := make([]string, 0, len(pins))
	for id := range pins {
		ids = append(ids, id)
	}
	slices.Sort(ids)
	indent := c.baseIndent()
	block := make([]string, len(ids))
	for i, id := range ids {
		block[i] = indent + mermaid.PinLine(id, pins[id])
	}
	c.appendLines(block...)
}

func SetPins(lines []string, pins map[string]graph.Point) []string {
	c := begin(lines)
	if len(pins) == 0 || c.d.Kind == graph.Unknown || c.d.Kind == graph.Sequence {
		return c.unchanged()
	}
	all := c.pins()
	for id, at := range pins {
		if strings.ContainsAny(id, " \t") || id == "" {
			continue
		}
		all[id] = at
	}
	c.writePins(all)
	return c.done()
}

func ClearPins(lines []string, ids []string) []string {
	c := begin(lines)
	for _, st := range c.src.Statements {
		if st.Kind == mermaid.StmtPin && (ids == nil || slices.Contains(ids, st.Targets[0])) {
			c.deleteStatement(st)
		}
	}
	return c.done()
}

func SetDirection(lines []string, d graph.Direction) []string {
	c := begin(lines)
	if c.src.Header < 0 || c.d.Kind == graph.Unknown || c.d.Kind == graph.Sequence || c.d.Kind == graph.Pie || c.d.Kind == graph.Mindmap {
		return c.unchanged()
	}
	if c.d.Kind == graph.Flowchart {
		name := d.String()
		span := c.src.Direction
		if span.Empty() {
			line := c.lines[c.src.Header]
			if span.Start > 0 && span.Start <= len(line) && line[span.Start-1] != ' ' && line[span.Start-1] != '\t' {
				name = " " + name
			}
		}
		c.patch(c.src.Header, span.Start, span.End, name)
		return c.done()
	}
	name := d.String()
	if d == graph.TopDown {
		name = "TB"
	}
	for _, st := range c.src.Statements {
		if st.Kind == mermaid.StmtDirection && st.Group == "" {
			c.patch(st.Line, st.Label.Start, st.Label.End, name)
			return c.done()
		}
	}
	if c.d.Kind != graph.State {
		for i := c.src.Header + 1; i < len(c.lines); i++ {
			fields := strings.Fields(c.lines[i])
			if len(fields) == 2 && fields[0] == "direction" {
				at := strings.LastIndex(c.lines[i], fields[1])
				c.patch(i, at, at+len(fields[1]), name)
				return c.done()
			}
		}
	}
	c.insert(c.src.Header+1, c.baseIndent()+"direction "+name)
	return c.done()
}

func Group(lines []string, ids []string, label string) (out []string, groupID string) {
	c := begin(lines)
	if c.d.Kind != graph.Flowchart || len(ids) == 0 {
		return c.unchanged(), ""
	}
	parent := ""
	for i, id := range ids {
		n := c.d.Node(id)
		if n == nil {
			return c.unchanged(), ""
		}
		if i == 0 {
			parent = n.Parent
		} else if n.Parent != parent {
			return c.unchanged(), ""
		}
	}
	groupID = newGroupID(c.d)
	head := "subgraph " + groupID
	if label != "" {
		head += " [" + mermaid.QuoteLabel(label) + "]"
	}
	unit := c.unit()
	block := []string{head}
	for _, id := range ids {
		block = append(block, unit+id)
	}
	block = append(block, "end")
	c.insertInto(parent, block...)
	return c.done(), groupID
}

func Ungroup(lines []string, groupID string) []string {
	c := begin(lines)
	if c.d.Kind != graph.Flowchart || c.d.Group(groupID) == nil {
		return c.unchanged()
	}
	open, close := -1, -1
	var depth int
	for k, st := range c.src.Statements {
		if st.Kind == mermaid.StmtSubgraph && st.Group == groupID && open < 0 {
			open, depth = k, st.Depth
		}
		if st.Kind == mermaid.StmtEnd && st.Group == groupID && open >= 0 {
			close = k
			break
		}
	}
	if open < 0 || close < 0 {
		return c.unchanged()
	}
	first, last := c.src.Statements[open], c.src.Statements[close]
	unit := c.unit()
	for i := first.Line + 1; i < last.Line; i++ {
		if strings.HasPrefix(c.lines[i], unit) {
			c.patch(i, 0, len(unit), "")
		}
	}
	for _, st := range c.src.Statements[open+1 : close] {
		if st.Kind == mermaid.StmtDirection && st.Depth == depth+1 {
			c.deleteStatement(st)
		}
	}
	c.deleteStatement(first)
	c.deleteStatement(last)
	return c.done()
}

func SetGroupLabel(lines []string, groupID, label string) []string {
	c := begin(lines)
	if !c.editable() || c.d.Group(groupID) == nil {
		return c.unchanged()
	}
	for _, st := range c.src.Statements {
		if st.Kind != mermaid.StmtSubgraph || st.Group != groupID {
			continue
		}
		if c.d.Kind == graph.State {
			c.setStateGroupLabel(st, groupID, label)
			return c.done()
		}
		c.setFlowGroupLabel(st, groupID, label)
		return c.done()
	}
	return c.unchanged()
}

func (c *change) setStateGroupLabel(st mermaid.Statement, groupID, label string) {
	if !st.Label.Empty() {
		c.patch(st.Line, st.Label.Start, st.Label.End, `"`+stateLabel(label)+`"`)
		return
	}
	c.patch(st.Line, st.Span.Start, st.Span.End, `state "`+stateLabel(label)+`" as `+groupID+` {`)
}

func (c *change) setFlowGroupLabel(st mermaid.Statement, groupID, label string) {
	if !st.Label.Empty() {
		existing := c.text(st.Line, st.Label)
		switch {
		case strings.HasPrefix(existing, "["):
			if label == "" {
				c.patch(st.Line, st.Span.Start, st.Span.End, "subgraph "+groupID)
				return
			}
			c.patch(st.Line, st.Label.Start, st.Label.End, "["+mermaid.QuoteLabel(label)+"]")
			return
		case strings.HasPrefix(existing, `"`):
			q := mermaid.QuoteLabel(label)
			if !strings.HasPrefix(q, `"`) {
				q = `"` + q + `"`
			}
			c.patch(st.Line, st.Label.Start, st.Label.End, q)
			return
		}
	}
	if label == "" {
		c.patch(st.Line, st.Span.Start, st.Span.End, "subgraph "+groupID)
		return
	}
	c.patch(st.Line, st.Span.Start, st.Span.End, "subgraph "+groupID+" ["+mermaid.QuoteLabel(label)+"]")
}
