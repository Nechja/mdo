package mermaid

import (
	"strconv"
	"strings"

	"mdoffice/internal/core/diagram/graph"
)

const (
	StartToken = "[*]"
	startID    = "[*]start"
	endID      = "[*]end"
)

func ScopedStart(scope string) string {
	if scope == "" {
		return startID
	}
	return scope + "/" + startID
}

func ScopedEnd(scope string) string {
	if scope == "" {
		return endID
	}
	return scope + "/" + endID
}

func IsPseudoState(id string) bool {
	return strings.HasSuffix(id, startID) || strings.HasSuffix(id, endID)
}

type stateScope struct {
	id   string
	line int
}

type stateParser struct {
	*parser
	scopes  []stateScope
	notes   int
	note    *graph.Node
	noteAt  int
	noteFor string
	later   []func()
}

func (p *parser) state(body int) {
	s := &stateParser{parser: p}
	for i := body; i < len(p.lines); i++ {
		if s.note == nil && p.comment(i) {
			continue
		}
		line := p.lines[i]
		raw := line
		if s.note == nil {
			raw = stripInlineComment(line)
		}
		text := strings.TrimSpace(strings.TrimSuffix(strings.TrimSpace(raw), ";"))
		if text == "" {
			continue
		}
		st := Statement{Line: i, Kind: StmtOther, Span: Span{leadingSpace(line), trimRightSpace(line, len(line))}, Parent: s.scope(), Depth: len(s.scopes)}
		s.line(i, text, st)
	}
	if s.note != nil {
		p.problem(s.noteAt, leadingSpace(p.lines[s.noteAt]), "the note is never closed: add end note")
	}
	for len(s.scopes) > 0 {
		top := s.scopes[len(s.scopes)-1]
		p.problem(top.line, leadingSpace(p.lines[top.line]), "state "+top.id+" is never closed: add }")
		s.scopes = s.scopes[:len(s.scopes)-1]
	}
	for _, g := range p.d.Groups {
		if n := p.nodes[g.ID]; n != nil {
			if n.Label != n.ID && n.Label != "" && g.Label == g.ID {
				g.Label = n.Label
			}
			p.dropNode(g.ID)
		}
	}
	for _, fn := range s.later {
		fn()
	}
}

func (s *stateParser) scope() string {
	if len(s.scopes) == 0 {
		return ""
	}
	return s.scopes[len(s.scopes)-1].id
}

func (s *stateParser) stateNode(token string, i int, from bool) *graph.Node {
	token, classes, _ := strings.Cut(token, ":::")
	id := token
	if token == StartToken {
		if from {
			id = ScopedStart(s.scope())
		} else {
			id = ScopedEnd(s.scope())
		}
	}
	created := s.nodes[id] == nil
	n := s.node(id, i)
	if created {
		n.Shape = graph.ShapeRound
		n.Parent = s.scope()
		if token == StartToken {
			n.Label = ""
			n.Implicit = false
			n.Shape = graph.ShapeStart
			if !from {
				n.Shape = graph.ShapeEnd
			}
		}
	}
	if classes != "" {
		n.Classes = appendUnique(n.Classes, strings.TrimSpace(classes))
	}
	return n
}

func (s *stateParser) line(i int, text string, st Statement) {
	if s.note != nil {
		st.Kind, st.Targets = StmtNote, []string{s.noteFor}
		if strings.EqualFold(text, "end note") {
			st.Kind = StmtNoteEnd
			s.note = nil
			s.src.add(st)
			return
		}
		if s.note.Label != "" {
			s.note.Label += "\n"
		}
		s.note.Label += cleanLabel(text)
		s.src.add(st)
		return
	}
	switch {
	case text == "}":
		if len(s.scopes) == 0 {
			s.problem(i, st.Span.Start, "} without a state to close")
			return
		}
		st.Kind, st.Group = StmtEnd, s.scope()
		st.Depth--
		s.src.add(st)
		s.scopes = s.scopes[:len(s.scopes)-1]
		return
	case text == "--":
		s.src.add(st)
		return
	}
	word := firstWord(text)
	rest := strings.TrimSpace(text[len(word):])
	switch word {
	case "direction":
		dir, ok := parseDirection(rest)
		if !ok {
			s.problem(i, -1, "direction must be TB, LR, BT or RL")
			return
		}
		line := s.lines[i]
		at := strings.LastIndex(line, rest)
		st.Kind, st.Group, st.Label = StmtDirection, s.scope(), Span{at, at + len(rest)}
		if g := s.d.Group(s.scope()); g != nil {
			g.Direction = &dir
		} else {
			s.d.Direction = dir
		}
		s.src.add(st)
		return
	case "state":
		s.declare(i, rest, st)
		return
	case "note":
		s.noteLine(i, rest, st)
		return
	case "classDef":
		st.Kind = StmtClassDef
		s.src.add(st)
		s.classDef(i, rest)
		return
	case "class":
		fields := strings.Fields(rest)
		if len(fields) < 2 {
			s.problem(i, -1, "class needs state names and a class, like class A,B warn")
			return
		}
		class := fields[len(fields)-1]
		st.Kind, st.Targets = StmtClass, splitList(strings.Join(fields[:len(fields)-1], " "))
		s.src.add(st)
		for _, id := range st.Targets {
			s.later = append(s.later, func() {
				if n := s.nodes[id]; n != nil {
					n.Classes = appendUnique(n.Classes, class)
				}
			})
		}
		return
	case "style":
		id, props, _ := strings.Cut(rest, " ")
		st.Kind, st.Targets = StmtStyle, []string{id}
		s.src.add(st)
		s.later = append(s.later, func() {
			if n := s.nodes[id]; n != nil {
				n.Style = parseStyle(props, n.Style)
			}
		})
		return
	case "hide", "scale", "accTitle:", "accDescr:", "title":
		s.src.add(st)
		return
	}
	if at := strings.Index(text, "-->"); at >= 0 {
		s.transition(i, text, at, st)
		return
	}
	if id, desc, ok := strings.Cut(text, ":"); ok && !strings.ContainsAny(strings.TrimSpace(id), " \t") && strings.TrimSpace(id) != "" {
		n := s.stateNode(strings.TrimSpace(id), i, true)
		n.Implicit = false
		desc = cleanLabel(desc)
		if n.Label == n.ID {
			n.Label = desc
		} else {
			n.Label += "\n" + desc
		}
		st.Kind, st.Targets = StmtDescription, []string{n.ID}
		s.src.add(st)
		return
	}
	if !strings.ContainsAny(text, " \t") {
		n := s.stateNode(text, i, true)
		n.Implicit = false
		st.Kind, st.Targets = StmtState, []string{n.ID}
		s.src.add(st)
		return
	}
	s.problem(i, st.Span.Start, "expected a state or a transition like A --> B")
}

func (s *stateParser) transition(i int, text string, at int, st Statement) {
	line := s.lines[i]
	from := strings.TrimSpace(text[:at])
	rest := text[at+3:]
	to, label, _ := strings.Cut(rest, ":")
	to = strings.TrimSpace(to)
	if from == "" || to == "" || strings.ContainsAny(from, " \t") || strings.ContainsAny(to, " \t") {
		s.problem(i, st.Span.Start, "a transition needs one state on each side, like A --> B")
		return
	}
	a := s.stateNode(from, i, true)
	b := s.stateNode(to, i, false)
	e := &graph.Edge{From: a.ID, To: b.ID, Head: graph.HeadArrow, Label: cleanLabel(label), Line: i}
	base := st.Span.Start
	fromAt := base + strings.Index(line[base:], from)
	toAt := fromAt + len(from) + strings.Index(line[fromAt+len(from):], to)
	st.Kind = StmtChain
	st.Groups = [][]Ref{
		{{ID: a.ID, Token: from, Span: Span{fromAt, fromAt + len(from)}, IDSpan: Span{fromAt, fromAt + len(from)}}},
		{{ID: b.ID, Token: to, Span: Span{toAt, toAt + len(to)}, IDSpan: Span{toAt, toAt + len(to)}}},
	}
	index := len(s.src.Statements)
	edge := s.addEdge(e)
	st.Links = []Link{{Span: Span{fromAt + len(from), toAt}, Head: graph.HeadArrow, Label: e.Label, Length: 1, Edges: []int{edge}}}
	s.src.Edges = append(s.src.Edges, EdgeSite{Statement: index})
	s.src.add(st)
}

func (s *stateParser) declare(i int, rest string, st Statement) {
	open := strings.HasSuffix(rest, "{")
	rest = strings.TrimSpace(strings.TrimSuffix(rest, "{"))
	label := ""
	if strings.HasPrefix(rest, `"`) {
		close := strings.IndexByte(rest[1:], '"')
		if close < 0 {
			s.problem(i, -1, "the state description is missing its closing quote")
			return
		}
		label = cleanLabel(rest[1 : close+1])
		after := strings.TrimSpace(rest[close+2:])
		if !strings.HasPrefix(after, "as ") {
			s.problem(i, -1, `a described state needs a name, like state "Waiting" as Wait`)
			return
		}
		rest = strings.TrimSpace(after[3:])
		line := s.lines[i]
		q := strings.IndexByte(line, '"')
		st.Label = Span{q, q + close + 2}
	}
	id, kind, _ := strings.Cut(rest, " ")
	kind = strings.TrimSpace(kind)
	if id == "" {
		s.problem(i, -1, "state needs a name")
		return
	}
	if open {
		g := &graph.Group{ID: id, Label: id, Parent: s.scope(), Line: i}
		if label != "" {
			g.Label = label
		}
		s.d.Groups = append(s.d.Groups, g)
		st.Kind, st.Group, st.Targets = StmtSubgraph, id, []string{id}
		s.src.add(st)
		s.scopes = append(s.scopes, stateScope{id: id, line: i})
		return
	}
	n := s.stateNode(id, i, true)
	n.Implicit = false
	if label != "" {
		n.Label = label
	}
	switch strings.ToLower(kind) {
	case "<<fork>>", "<<join>>":
		n.Shape, n.Label = graph.ShapeFork, ""
	case "<<choice>>":
		n.Shape, n.Label = graph.ShapeDiamond, ""
	case "", "<<state>>":
	default:
		if !strings.HasPrefix(kind, ":::") {
			s.problem(i, -1, "unknown state kind "+kind+": use <<fork>>, <<join>> or <<choice>>")
		}
	}
	st.Kind, st.Targets = StmtState, []string{n.ID}
	s.src.add(st)
}

func (s *stateParser) noteLine(i int, rest string, st Statement) {
	lower := strings.ToLower(rest)
	var place string
	switch {
	case strings.HasPrefix(lower, "right of "):
		place = rest[len("right of "):]
	case strings.HasPrefix(lower, "left of "):
		place = rest[len("left of "):]
	default:
		s.problem(i, -1, "a note goes right of or left of a state")
		return
	}
	target, text, inline := strings.Cut(place, ":")
	target = strings.TrimSpace(target)
	if target == "" {
		s.problem(i, -1, "the note does not say which state it belongs to")
		return
	}
	t := s.stateNode(target, i, true)
	s.notes++
	id := "note" + strconv.Itoa(s.notes)
	for s.nodes[id] != nil {
		s.notes++
		id = "note" + strconv.Itoa(s.notes)
	}
	n := s.node(id, i)
	n.Shape, n.Implicit, n.Label, n.Parent = graph.ShapeNote, false, "", t.Parent
	s.addEdge(&graph.Edge{From: t.ID, To: id, Stroke: graph.StrokeDotted, Line: i})
	st.Kind, st.Targets = StmtNote, []string{t.ID}
	s.src.add(st)
	if inline {
		n.Label = cleanLabel(text)
		return
	}
	s.note, s.noteAt, s.noteFor = n, i, t.ID
}
