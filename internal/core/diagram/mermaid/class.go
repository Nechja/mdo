package mermaid

import (
	"regexp"
	"strconv"
	"strings"

	"mdoffice/internal/core/diagram/graph"
)

var classRelation = regexp.MustCompile(`^([\p{L}\p{N}_~]+(?:-[\p{L}\p{N}_~]+)*|` + "`[^`]*`" + `)\s*(?:"([^"]*)"\s*)?(<\||\*|o|<)?(--|\.\.)(\|>|\*|o|>)?\s*(?:"([^"]*)"\s*)?([\p{L}\p{N}_~]+(?:-[\p{L}\p{N}_~]+)*|` + "`[^`]*`" + `)\s*(?::\s*(.*))?$`)

type classParser struct {
	*parser
	body    string
	bodyAt  int
	notes   int
	members map[string]*members
	order   []string
	spaces  []string
}

type members struct {
	attributes, methods []string
	annotation          string
}

func genericLabel(s string) string {
	s = strings.Trim(s, "`")
	if strings.Count(s, "~") >= 2 {
		first := strings.IndexByte(s, '~')
		last := strings.LastIndexByte(s, '~')
		s = s[:first] + "<" + strings.ReplaceAll(s[first+1:last], "~", "<") + ">" + s[last+1:]
		s = strings.ReplaceAll(s, "<<", "<")
	}
	return s
}

func classID(s string) string {
	s = strings.Trim(s, "`")
	if at := strings.IndexByte(s, '~'); at > 0 {
		return s[:at]
	}
	if s == "" {
		return "_"
	}
	return s
}

func (p *parser) class(body int) {
	c := &classParser{parser: p, members: map[string]*members{}}
	for i := body; i < len(p.lines); i++ {
		if p.comment(i) {
			continue
		}
		line := p.lines[i]
		text := strings.TrimSpace(strings.TrimSuffix(strings.TrimSpace(stripInlineComment(line)), ";"))
		if text == "" {
			continue
		}
		p.src.add(Statement{Line: i, Kind: StmtOther, Span: Span{leadingSpace(line), trimRightSpace(line, len(line))}})
		c.line(i, text)
	}
	if c.body != "" {
		p.problem(c.bodyAt, leadingSpace(p.lines[c.bodyAt]), "class "+c.body+" is never closed: add }")
	}
	if len(c.spaces) > 0 {
		p.problem(c.bodyAt, -1, "namespace "+c.spaces[len(c.spaces)-1]+" is never closed: add }")
	}
	for _, id := range c.order {
		n := p.nodes[id]
		m := c.members[id]
		if n == nil || m == nil {
			continue
		}
		if m.annotation != "" {
			n.Label = "<<" + m.annotation + ">>\n" + n.Label
		}
		if len(m.attributes) > 0 || len(m.methods) > 0 {
			n.Sections = [][]string{m.attributes, m.methods}
		}
	}
}

func (c *classParser) classNode(raw string, i int) *graph.Node {
	id := classID(raw)
	n := c.node(id, i)
	if strings.Contains(raw, "~") && n.Label == id {
		n.Label = genericLabel(raw)
	}
	if len(c.spaces) > 0 && n.Parent == "" {
		n.Parent = c.spaces[len(c.spaces)-1]
	}
	return n
}

func (c *classParser) memberSet(id string) *members {
	m := c.members[id]
	if m == nil {
		m = &members{}
		c.members[id] = m
		c.order = append(c.order, id)
	}
	return m
}

func (c *classParser) addMember(id, member string) {
	member = genericLabel(strings.TrimSpace(member))
	if member == "" {
		return
	}
	m := c.memberSet(id)
	if strings.HasPrefix(member, "<<") && strings.HasSuffix(member, ">>") {
		m.annotation = strings.TrimSpace(member[2 : len(member)-2])
		return
	}
	if strings.Contains(member, "(") {
		m.methods = append(m.methods, member)
		return
	}
	m.attributes = append(m.attributes, member)
}

func (c *classParser) line(i int, text string) {
	if c.body != "" {
		if text == "}" {
			c.body = ""
			return
		}
		c.addMember(c.body, text)
		return
	}
	if text == "}" {
		if len(c.spaces) > 0 {
			c.spaces = c.spaces[:len(c.spaces)-1]
			return
		}
		c.problem(i, leadingSpace(c.lines[i]), "} without a class or namespace to close")
		return
	}
	word := firstWord(text)
	rest := strings.TrimSpace(text[len(word):])
	switch word {
	case "class":
		c.declare(i, rest)
		return
	case "namespace":
		name := strings.TrimSpace(strings.TrimSuffix(rest, "{"))
		g := &graph.Group{ID: name, Label: name, Line: i}
		if len(c.spaces) > 0 {
			g.Parent = c.spaces[len(c.spaces)-1]
		}
		c.d.Groups = append(c.d.Groups, g)
		c.spaces = append(c.spaces, name)
		c.bodyAt = i
		return
	case "direction":
		if dir, ok := parseDirection(rest); ok {
			c.d.Direction = dir
			return
		}
		c.problem(i, -1, "direction must be TB, LR, BT or RL")
		return
	case "classDef":
		c.classDef(i, rest)
		return
	case "cssClass":
		c.cssClass(i, rest)
		return
	case "style":
		id, props, _ := strings.Cut(rest, " ")
		n := c.classNode(id, i)
		n.Style = parseStyle(props, n.Style)
		return
	case "click", "link", "callback", "title", "accTitle:", "accDescr:":
		return
	case "note":
		c.note(i, rest)
		return
	}
	if strings.HasPrefix(text, "<<") {
		if close := strings.Index(text, ">>"); close > 0 {
			id := strings.TrimSpace(text[close+2:])
			c.classNode(id, i)
			c.memberSet(classID(id)).annotation = strings.TrimSpace(text[2:close])
			return
		}
	}
	if m := classRelation.FindStringSubmatch(text); m != nil {
		c.relation(i, m)
		return
	}
	if id, member, ok := strings.Cut(text, ":"); ok && !strings.ContainsAny(strings.TrimSpace(id), " \t") && strings.TrimSpace(id) != "" {
		n := c.classNode(strings.TrimSpace(id), i)
		n.Implicit = false
		c.addMember(n.ID, member)
		return
	}
	c.problem(i, leadingSpace(c.lines[i]), "expected a class, a member or a relation like A <|-- B")
}

func stripEmptyBraces(s string) (string, bool) {
	trimmed := strings.TrimSpace(s)
	if !strings.HasSuffix(trimmed, "}") {
		return s, false
	}
	before := strings.TrimSpace(trimmed[:len(trimmed)-1])
	if !strings.HasSuffix(before, "{") {
		return s, false
	}
	return strings.TrimSpace(before[:len(before)-1]), true
}

func (c *classParser) declare(i int, rest string) {
	rest, emptyBlock := stripEmptyBraces(rest)
	open := !emptyBlock && strings.HasSuffix(rest, "{")
	rest = strings.TrimSpace(strings.TrimSuffix(rest, "{"))
	if rest == "" {
		c.problem(i, -1, "class needs a name")
		return
	}
	name, label := rest, ""
	classes := ""
	if at := strings.Index(name, ":::"); at >= 0 {
		name, classes = name[:at], name[at+3:]
	}
	if at := strings.Index(name, "["); at >= 0 && strings.HasSuffix(name, "]") {
		name, label = strings.TrimSpace(name[:at]), cleanLabel(name[at+1:len(name)-1])
	}
	if strings.ContainsAny(name, " \t") {
		c.problem(i, -1, "a class name cannot contain spaces")
		name = strings.Fields(name)[0]
	}
	n := c.classNode(name, i)
	n.Implicit = false
	if label != "" {
		n.Label = label
	}
	if classes != "" {
		n.Classes = appendUnique(n.Classes, strings.TrimSpace(classes))
	}
	c.memberSet(n.ID)
	if open {
		c.body = n.ID
		c.bodyAt = i
	}
}

func (c *classParser) cssClass(i int, rest string) {
	fields := strings.Fields(rest)
	if len(fields) < 2 {
		c.problem(i, -1, `cssClass needs class names and a style, like cssClass "A,B" warn`)
		return
	}
	class := fields[len(fields)-1]
	for _, id := range splitList(strings.Trim(strings.Join(fields[:len(fields)-1], " "), `"`)) {
		n := c.classNode(id, i)
		n.Classes = appendUnique(n.Classes, class)
	}
}

func (c *classParser) note(i int, rest string) {
	target := ""
	if strings.HasPrefix(rest, "for ") {
		rest = strings.TrimSpace(rest[4:])
		target = firstWord(rest)
		rest = strings.TrimSpace(rest[len(target):])
	}
	c.notes++
	id := "note" + strconv.Itoa(c.notes)
	for c.nodes[id] != nil {
		c.notes++
		id = "note" + strconv.Itoa(c.notes)
	}
	n := c.node(id, i)
	n.Implicit = false
	n.Shape = graph.ShapeNote
	n.Label = cleanLabel(rest)
	if target != "" {
		c.classNode(target, i)
		c.addEdge(&graph.Edge{From: id, To: classID(target), Stroke: graph.StrokeDotted, Line: i})
	}
}

func classHead(token string) graph.Head {
	switch token {
	case "<|", "|>":
		return graph.HeadTriangle
	case "*":
		return graph.HeadDiamond
	case "o":
		return graph.HeadDiamondOpen
	case "<", ">":
		return graph.HeadArrow
	}
	return graph.HeadNone
}

func (c *classParser) relation(i int, m []string) {
	from := c.classNode(m[1], i)
	to := c.classNode(m[7], i)
	e := &graph.Edge{From: from.ID, To: to.ID, Tail: classHead(m[3]), Head: classHead(m[5]), TailLabel: m[2], HeadLabel: m[6], Line: i}
	if m[4] == ".." {
		e.Stroke = graph.StrokeDotted
	}
	e.Label = cleanLabel(m[8])
	c.addEdge(e)
}
