package mermaid

import (
	"strconv"
	"strings"
	"unicode/utf8"

	"mdoffice/internal/core/diagram/graph"
)

type frame struct {
	id        string
	line      int
	mentioned []string
}

type flow struct {
	*parser
	frames   []*frame
	claimed  map[string]bool
	later    []func()
	subgraph int
}

func (p *parser) flowchart(header int) {
	f := &flow{parser: p, claimed: map[string]bool{}}
	line := p.lines[header]
	pos := skipSpace(line, leadingSpace(line)+len(firstWord(line)))
	p.src.Direction = Span{pos, pos}
	word := firstWord(line[pos:])
	if dir, ok := parseDirection(word); ok && word != "" {
		p.d.Direction = dir
		w := strings.TrimRight(word, ";")
		p.src.Direction = Span{pos, pos + len(w)}
		pos += len(w)
	} else if word != "" && !strings.HasPrefix(word, ";") {
		p.problem(header, pos, `"`+word+`" is not a direction: use TD, LR, BT or RL`)
	}
	p.src.Statements[len(p.src.Statements)-1].Span.End = trimRightSpace(line, pos)
	if rest := skipSpace(line, pos); rest < len(line) && line[rest] == ';' {
		f.statements(header, rest+1)
	}
	for i := header + 1; i < len(p.lines); i++ {
		if p.comment(i) || strings.TrimSpace(p.lines[i]) == "" {
			continue
		}
		f.statements(i, 0)
	}
	for len(f.frames) > 0 {
		top := f.frames[len(f.frames)-1]
		p.problem(top.line, leadingSpace(p.lines[top.line]), "subgraph "+top.id+" is never closed: add end")
		f.close()
	}
	for _, g := range p.d.Groups {
		if n := p.nodes[g.ID]; n != nil && n.Implicit {
			p.dropNode(g.ID)
		}
	}
	for _, fn := range f.later {
		fn()
	}
}

func splitStatements(line string, from int) []Span {
	var spans []Span
	quote, pipe := false, false
	depth := 0
	start := from
	for i := from; i < len(line); i++ {
		switch c := line[i]; {
		case c == '"':
			quote = !quote
		case quote:
		case c == '|':
			pipe = !pipe
		case pipe:
		case c == '[' || c == '(' || c == '{':
			depth++
		case c == ']' || c == ')' || c == '}':
			depth = max(0, depth-1)
		case c == ';' && depth == 0:
			spans = append(spans, Span{start, i})
			start = i + 1
		case c == '%' && depth == 0 && i+1 < len(line) && line[i+1] == '%':
			return append(spans, Span{start, i})
		}
	}
	return append(spans, Span{start, len(line)})
}

func (f *flow) statements(i, from int) {
	line := f.lines[i]
	for _, s := range splitStatements(line, from) {
		start := skipSpace(line, s.Start)
		end := trimRightSpace(line, s.End)
		if start >= end {
			continue
		}
		f.statement(i, start, end)
	}
}

func (f *flow) parent() string {
	if len(f.frames) == 0 {
		return ""
	}
	return f.frames[len(f.frames)-1].id
}

func (f *flow) statement(i, start, end int) {
	line := f.lines[i]
	text := line[start:end]
	word := firstWord(text)
	rest := strings.TrimSpace(text[len(word):])
	st := Statement{Line: i, Span: Span{start, end}, Parent: f.parent(), Depth: len(f.frames)}
	switch word {
	case "subgraph":
		f.openSubgraph(i, st, start+len(word))
	case "end":
		if rest != "" {
			f.problem(i, start+len(word), "nothing may follow end")
		}
		if len(f.frames) == 0 {
			f.problem(i, start, "end without a subgraph to close")
			return
		}
		st.Kind, st.Group = StmtEnd, f.frames[len(f.frames)-1].id
		st.Depth--
		f.src.add(st)
		f.close()
	case "direction":
		st.Kind = StmtDirection
		dir, ok := parseDirection(rest)
		if !ok {
			f.problem(i, start+len(word), "direction must be TD, LR, BT or RL")
			return
		}
		at := strings.Index(text, rest)
		st.Label = Span{start + at, start + at + len(rest)}
		if len(f.frames) > 0 {
			g := f.d.Group(f.frames[len(f.frames)-1].id)
			st.Group = g.ID
			g.Direction = &dir
		} else {
			f.d.Direction = dir
		}
		f.src.add(st)
	case "classDef":
		st.Kind = StmtClassDef
		f.src.add(st)
		f.classDef(i, rest)
	case "class":
		st.Kind = StmtClass
		fields := strings.Fields(rest)
		if len(fields) < 2 {
			f.problem(i, start, "class needs node names and a class, like class A,B warn")
			return
		}
		class := fields[len(fields)-1]
		st.Targets = splitList(strings.Join(fields[:len(fields)-1], " "))
		f.src.add(st)
		for _, id := range st.Targets {
			f.later = append(f.later, func() {
				if n := f.nodes[id]; n != nil {
					n.Classes = appendUnique(n.Classes, class)
				}
			})
		}
	case "style":
		st.Kind = StmtStyle
		id, props, _ := strings.Cut(rest, " ")
		if id == "" {
			f.problem(i, start, "style needs a node name and styles, like style A fill:#fdd")
			return
		}
		st.Targets = []string{id}
		f.src.add(st)
		f.later = append(f.later, func() {
			if n := f.nodes[id]; n != nil {
				n.Style = parseStyle(props, n.Style)
			}
		})
	case "linkStyle":
		st.Kind = StmtLinkStyle
		f.src.add(st)
	case "click":
		st.Kind = StmtClick
		st.Targets = []string{firstWord(rest)}
		f.src.add(st)
	case "accTitle:", "accDescr:", "accTitle", "accDescr", "title":
		st.Kind = StmtOther
		f.src.add(st)
	default:
		f.chain(i, st, start, end)
	}
}

func (f *flow) openSubgraph(i int, st Statement, pos int) {
	line := f.lines[i]
	end := st.Span.End
	pos = skipSpace(line, pos)
	rest := line[pos:end]
	id, label := "", ""
	st.Label = Span{pos, pos}
	switch {
	case rest == "":
		id = f.freshSubgraph()
	case rest[0] == '"':
		id = f.freshSubgraph()
		label = cleanLabel(rest)
		st.Label = Span{pos, end}
	default:
		n := 0
		for n < len(rest) && rest[n] != '[' && rest[n] != ' ' && rest[n] != '\t' {
			n++
		}
		id = rest[:n]
		after := skipSpace(rest, n)
		switch {
		case after < len(rest) && rest[after] == '[':
			closing := strings.LastIndexByte(rest, ']')
			if closing < after {
				f.problem(i, pos+after, "the subgraph title is missing its closing ]")
				closing = len(rest)
				label = cleanLabel(rest[after+1:])
			} else {
				label = cleanLabel(rest[after+1 : closing])
				closing++
			}
			st.Label = Span{pos + after, pos + closing}
		case after < len(rest):
			id = strings.TrimSpace(rest)
			label = cleanLabel(id)
			st.Label = Span{pos, end}
		default:
			label = id
			st.Label = Span{pos, pos + n}
		}
	}
	if label == "" && rest != "" {
		label = id
	}
	g := &graph.Group{ID: id, Label: label, Parent: f.parent(), Line: i}
	if existing := f.d.Group(id); existing != nil {
		f.problem(i, pos, "subgraph "+id+" is already used")
	}
	f.d.Groups = append(f.d.Groups, g)
	st.Kind, st.Group = StmtSubgraph, id
	f.src.add(st)
	f.frames = append(f.frames, &frame{id: id, line: i})
}

func (f *flow) freshSubgraph() string {
	for {
		id := "subGraph" + strconv.Itoa(f.subgraph)
		f.subgraph++
		if f.d.Group(id) == nil && f.nodes[id] == nil {
			return id
		}
	}
}

func (f *flow) close() {
	top := f.frames[len(f.frames)-1]
	f.frames = f.frames[:len(f.frames)-1]
	for _, id := range top.mentioned {
		if f.claimed[id] {
			continue
		}
		if n := f.nodes[id]; n != nil {
			n.Parent = top.id
			f.claimed[id] = true
		}
	}
}

func (f *flow) mention(id string) {
	if len(f.frames) > 0 {
		top := f.frames[len(f.frames)-1]
		top.mentioned = append(top.mentioned, id)
	}
}

func (f *flow) chain(i int, st Statement, start, end int) {
	line := f.lines[i]
	group, pos, ok := f.refGroup(line, start, end)
	if !ok {
		f.problem(i, start, "expected a node name here")
		return
	}
	st.Kind = StmtChain
	st.Groups = [][]Ref{group}
	for {
		pos = skipSpace(line, pos)
		if pos >= end {
			break
		}
		link, next, ok := parseLink(line, pos, end)
		if !ok {
			last := st.Groups[len(st.Groups)-1]
			f.problem(i, pos, "expected an arrow like --> after "+last[len(last)-1].ID)
			break
		}
		pos = skipSpace(line, next)
		target, next, ok := f.refGroup(line, pos, end)
		if !ok {
			f.problem(i, pos, "expected a node after the arrow")
			break
		}
		st.Links = append(st.Links, link)
		st.Groups = append(st.Groups, target)
		pos = next
	}
	st.Span.End = trimRightSpace(line, min(pos, end))
	index := len(f.src.Statements)
	for _, g := range st.Groups {
		for _, r := range g {
			f.defineRef(i, r, len(st.Groups) == 1)
		}
	}
	for k := range st.Links {
		l := &st.Links[k]
		for a, from := range st.Groups[k] {
			for b, to := range st.Groups[k+1] {
				if len(f.d.Edges) > graph.MaxEdges {
					break
				}
				e := &graph.Edge{From: from.ID, To: to.ID, Label: l.Label, Stroke: l.Stroke, Head: l.Head, Tail: l.Tail, MinLength: l.Length, Line: i}
				l.Edges = append(l.Edges, f.addEdge(e))
				f.src.Edges = append(f.src.Edges, EdgeSite{Statement: index, Link: k, From: a, To: b})
			}
		}
	}
	f.src.add(st)
}

func (f *flow) defineRef(i int, r Ref, standalone bool) {
	n := f.node(r.ID, i)
	f.mention(r.ID)
	line := f.lines[i]
	if standalone {
		n.Implicit = false
	}
	if r.HasShape() {
		shape, label := parseShapeText(line[r.Shape.Start:r.Shape.End])
		n.Shape = shape
		if label != nil {
			n.Label = *label
		}
		n.Implicit = false
	}
	if at := strings.Index(line[r.Span.Start:r.Span.End], ":::"); at >= 0 {
		for _, class := range strings.Split(line[r.Span.Start+at+3:r.Span.End], ",") {
			if class = strings.TrimSpace(class); class != "" {
				n.Classes = appendUnique(n.Classes, class)
			}
		}
	}
}

func (f *flow) refGroup(line string, pos, end int) ([]Ref, int, bool) {
	var refs []Ref
	for {
		r, next, ok := parseRef(line, pos, end)
		if !ok {
			return refs, pos, false
		}
		refs = append(refs, r)
		after := skipSpace(line, next)
		if after < end && line[after] == '&' {
			pos = skipSpace(line, after+1)
			continue
		}
		return refs, next, true
	}
}

func idEnd(line string, pos, end int) int {
	i := pos
	for i < end {
		r, size := utf8.DecodeRuneInString(line[i:end])
		if isIDRune(r) {
			i += size
			continue
		}
		if (r == '-' || r == '.') && i > pos && i+size < end {
			next, _ := utf8.DecodeRuneInString(line[i+size : end])
			if isIDRune(next) {
				i += size
				continue
			}
		}
		break
	}
	return i
}

func parseRef(line string, pos, end int) (Ref, int, bool) {
	idStop := idEnd(line, pos, end)
	if idStop == pos {
		return Ref{}, pos, false
	}
	r := Ref{ID: line[pos:idStop], IDSpan: Span{pos, idStop}}
	i := idStop
	if strings.HasPrefix(line[i:end], "@{") {
		close := strings.IndexByte(line[i:end], '}')
		if close < 0 {
			return Ref{}, pos, false
		}
		r.Shape = Span{i, i + close + 1}
		i += close + 1
	} else if shapeEnd, ok := scanShape(line, i, end); ok {
		r.Shape = Span{i, shapeEnd}
		i = shapeEnd
	}
	if strings.HasPrefix(line[i:end], ":::") {
		j := i + 3
		for j < end {
			c, size := utf8.DecodeRuneInString(line[j:end])
			if !isIDRune(c) && c != '-' && c != ',' {
				break
			}
			j += size
		}
		i = j
	}
	r.Span = Span{pos, i}
	return r, i, true
}

type bracket struct {
	open, close string
	shape       graph.Shape
}

var brackets = []bracket{
	{"(((", ")))", graph.ShapeDoubleCircle},
	{"((", "))", graph.ShapeCircle},
	{"([", "])", graph.ShapeStadium},
	{"[[", "]]", graph.ShapeSubroutine},
	{"[(", ")]", graph.ShapeDatabase},
	{"{{", "}}", graph.ShapeHexagon},
	{"[/", "/]", graph.ShapeParallelogram},
	{"[/", "\\]", graph.ShapeTrapezoid},
	{"[\\", "\\]", graph.ShapeParallelogramAlt},
	{"[\\", "/]", graph.ShapeTrapezoidAlt},
	{"[", "]", graph.ShapeRect},
	{"(", ")", graph.ShapeRound},
	{"{", "}", graph.ShapeDiamond},
	{">", "]", graph.ShapeAsymmetric},
}

func scanShape(line string, pos, end int) (int, bool) {
	text := line[pos:end]
	for _, b := range brackets {
		if !strings.HasPrefix(text, b.open) {
			continue
		}
		if stop, ok := shapeClose(text, b); ok {
			return pos + stop, true
		}
	}
	return pos, false
}

func balancePair(b bracket) (byte, byte, bool) {
	switch b.close[len(b.close)-1] {
	case ')':
		return '(', ')', true
	case ']':
		if b.open[0] == '[' {
			return '[', ']', true
		}
	case '}':
		return '{', '}', true
	}
	return 0, 0, false
}

func balancedClose(text string, body int, b bracket) (int, bool) {
	openCh, closeCh, ok := balancePair(b)
	if !ok {
		return 0, false
	}
	depth, quote := 0, false
	for i := body; i < len(text); i++ {
		if text[i] == '"' {
			quote = !quote
			continue
		}
		if quote {
			continue
		}
		if depth == 0 && strings.HasPrefix(text[i:], b.close) {
			return i - body, true
		}
		switch text[i] {
		case openCh:
			depth++
		case closeCh:
			if depth > 0 {
				depth--
			}
		}
	}
	return 0, false
}

func shapeClose(text string, b bracket) (int, bool) {
	body := len(b.open)
	inner := skipSpace(text, body)
	if inner < len(text) && text[inner] == '"' {
		q := strings.IndexByte(text[inner+1:], '"')
		if q >= 0 {
			after := skipSpace(text, inner+1+q+1)
			if strings.HasPrefix(text[after:], b.close) {
				return after + len(b.close), true
			}
		}
	}
	at, ok := balancedClose(text, body, b)
	if !ok {
		at = strings.Index(text[body:], b.close)
		if at < 0 {
			return 0, false
		}
	}
	if b.open == "[/" || b.open == "[\\" {
		other := "\\]"
		if b.close == "\\]" {
			other = "/]"
		}
		if o := strings.Index(text[body:], other); o >= 0 && o < at {
			return 0, false
		}
	}
	return body + at + len(b.close), true
}

func parseShapeText(text string) (graph.Shape, *string) {
	if strings.HasPrefix(text, "@{") {
		return parseAtShape(text)
	}
	for _, b := range brackets {
		if !strings.HasPrefix(text, b.open) || !strings.HasSuffix(text, b.close) || len(text) < len(b.open)+len(b.close) {
			continue
		}
		if stop, ok := shapeClose(text, b); !ok || stop != len(text) {
			continue
		}
		label := cleanLabel(text[len(b.open) : len(text)-len(b.close)])
		return b.shape, &label
	}
	return graph.ShapeRect, nil
}

var atShapes = map[string]graph.Shape{
	"rect": graph.ShapeRect, "rectangle": graph.ShapeRect, "proc": graph.ShapeRect, "process": graph.ShapeRect,
	"rounded": graph.ShapeRound, "event": graph.ShapeRound, "stadium": graph.ShapeStadium, "pill": graph.ShapeStadium,
	"terminal": graph.ShapeStadium, "subproc": graph.ShapeSubroutine, "subprocess": graph.ShapeSubroutine,
	"fr-rect": graph.ShapeSubroutine, "subroutine": graph.ShapeSubroutine, "cyl": graph.ShapeDatabase,
	"cylinder": graph.ShapeDatabase, "db": graph.ShapeDatabase, "database": graph.ShapeDatabase,
	"circle": graph.ShapeCircle, "circ": graph.ShapeCircle, "dbl-circ": graph.ShapeDoubleCircle,
	"double-circle": graph.ShapeDoubleCircle, "diam": graph.ShapeDiamond, "diamond": graph.ShapeDiamond,
	"decision": graph.ShapeDiamond, "question": graph.ShapeDiamond, "hex": graph.ShapeHexagon,
	"hexagon": graph.ShapeHexagon, "prepare": graph.ShapeHexagon, "lean-r": graph.ShapeParallelogram,
	"lean-right": graph.ShapeParallelogram, "in-out": graph.ShapeParallelogram, "lean-l": graph.ShapeParallelogramAlt,
	"lean-left": graph.ShapeParallelogramAlt, "out-in": graph.ShapeParallelogramAlt, "trap-b": graph.ShapeTrapezoid,
	"trapezoid-bottom": graph.ShapeTrapezoid, "priority": graph.ShapeTrapezoid, "trap-t": graph.ShapeTrapezoidAlt,
	"trapezoid-top": graph.ShapeTrapezoidAlt, "manual": graph.ShapeTrapezoidAlt, "odd": graph.ShapeAsymmetric,
	"text": graph.ShapeText, "start": graph.ShapeStart, "sm-circ": graph.ShapeStart, "small-circle": graph.ShapeStart,
	"stop": graph.ShapeEnd, "fr-circ": graph.ShapeEnd, "framed-circle": graph.ShapeEnd, "fork": graph.ShapeFork,
	"join": graph.ShapeFork, "notch-rect": graph.ShapeNote, "card": graph.ShapeNote, "doc": graph.ShapeRect,
	"document": graph.ShapeRect,
}

func parseAtShape(text string) (graph.Shape, *string) {
	inner := strings.TrimSuffix(strings.TrimPrefix(text, "@{"), "}")
	shape := graph.ShapeRect
	var label *string
	for _, part := range splitOutsideQuotes(inner, ',') {
		key, value, ok := strings.Cut(part, ":")
		if !ok {
			continue
		}
		key = strings.TrimSpace(key)
		value = strings.TrimSpace(value)
		switch key {
		case "shape":
			if s, known := atShapes[strings.ToLower(strings.Trim(value, `"'`))]; known {
				shape = s
			}
		case "label":
			l := cleanLabel(value)
			label = &l
		}
	}
	return shape, label
}

func splitOutsideQuotes(s string, sep byte) []string {
	var parts []string
	quote := false
	start := 0
	for i := 0; i < len(s); i++ {
		switch {
		case s[i] == '"':
			quote = !quote
		case s[i] == sep && !quote:
			parts = append(parts, s[start:i])
			start = i + 1
		}
	}
	return append(parts, s[start:])
}

func headOf(c byte) graph.Head {
	switch c {
	case '>', '<':
		return graph.HeadArrow
	case 'o':
		return graph.HeadCircle
	case 'x':
		return graph.HeadCross
	}
	return graph.HeadNone
}

func countRun(s string, i int, c byte) int {
	n := 0
	for i+n < len(s) && s[i+n] == c {
		n++
	}
	return n
}

func headAt(s string, i int) (graph.Head, int) {
	if i >= len(s) {
		return graph.HeadNone, 0
	}
	switch s[i] {
	case '>':
		return graph.HeadArrow, 1
	case 'o', 'x':
		return headOf(s[i]), 1
	}
	return graph.HeadNone, 0
}

func parseLink(line string, pos, end int) (Link, int, bool) {
	s := line[pos:end]
	l := Link{Length: 1}
	if n := countRun(s, 0, '~'); n >= 3 {
		l.Stroke = graph.StrokeInvisible
		l.Length = n - 2
		return finishLink(line, pos, end, n, l)
	}
	j := 0
	if len(s) > 1 && strings.IndexByte("<ox", s[0]) >= 0 && strings.IndexByte("-=.", s[1]) >= 0 {
		l.Tail = headOf(s[0])
		j = 1
	}
	if j >= len(s) {
		return Link{}, pos, false
	}
	switch {
	case s[j] == '-' && j+1 < len(s) && s[j+1] == '.':
		dots := countRun(s, j+1, '.')
		k := j + 1 + dots
		if k < len(s) && s[k] == '-' {
			l.Stroke = graph.StrokeDotted
			l.Length = dots
			head, size := headAt(s, k+1)
			l.Head = head
			return finishLink(line, pos, end, k+1+size, l)
		}
		return labelledLink(line, pos, end, j+2, l, graph.StrokeDotted)
	case s[j] == '-' || s[j] == '=':
		c := s[j]
		n := countRun(s, j, c)
		stroke := graph.StrokeSolid
		if c == '=' {
			stroke = graph.StrokeThick
		}
		head, size := headAt(s, j+n)
		if n >= 2 && size > 0 {
			l.Stroke, l.Head, l.Length = stroke, head, n-1
			return finishLink(line, pos, end, j+n+size, l)
		}
		if n >= 3 {
			l.Stroke, l.Length = stroke, n-2
			return finishLink(line, pos, end, j+n, l)
		}
		if n == 2 {
			return labelledLink(line, pos, end, j+2, l, stroke)
		}
	}
	return Link{}, pos, false
}

func labelledLink(line string, pos, end, from int, l Link, stroke graph.Stroke) (Link, int, bool) {
	s := line[pos:end]
	closer := "--"
	switch stroke {
	case graph.StrokeThick:
		closer = "=="
	case graph.StrokeDotted:
		closer = ".-"
	}
	at := strings.Index(s[from:], closer)
	if at < 0 {
		return Link{}, pos, false
	}
	k := from + at
	label := s[from:k]
	l.Stroke = stroke
	if stroke == graph.StrokeDotted {
		dots := 0
		for strings.HasSuffix(label, ".") {
			label = label[:len(label)-1]
			dots++
		}
		l.Length = dots + 1
		head, size := headAt(s, k+2)
		l.Head = head
		k += 2 + size
	} else {
		n := countRun(s, k, closer[0])
		head, size := headAt(s, k+n)
		switch {
		case size > 0:
			l.Head, l.Length = head, n-1
		case n >= 3:
			l.Length = n - 2
		default:
			return Link{}, pos, false
		}
		k += n + size
	}
	l.Label = cleanLabel(label)
	if l.Label == "" {
		return Link{}, pos, false
	}
	return finishLink(line, pos, end, k, l)
}

func finishLink(line string, pos, end, size int, l Link) (Link, int, bool) {
	stop := pos + size
	after := skipSpace(line, stop)
	if after < end && line[after] == '|' {
		close := pipeClose(line, after+1, end)
		if close < 0 {
			return Link{}, pos, false
		}
		l.Label = cleanLabel(line[after+1 : close])
		stop = close + 1
	}
	l.Span = Span{pos, stop}
	return l, stop, true
}

func pipeClose(line string, from, end int) int {
	i := skipSpace(line, from)
	if i < end && line[i] == '"' {
		if q := strings.IndexByte(line[i+1:end], '"'); q >= 0 {
			if c := strings.IndexByte(line[i+1+q+1:end], '|'); c >= 0 {
				return i + 1 + q + 1 + c
			}
		}
	}
	if c := strings.IndexByte(line[from:end], '|'); c >= 0 {
		return from + c
	}
	return -1
}
