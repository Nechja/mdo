package mermaid

import (
	"strings"

	"mdoffice/internal/core/diagram/graph"
)

type seqArrow struct {
	token  string
	stroke graph.Stroke
	head   graph.Head
	tail   graph.Head
}

var seqArrows = []seqArrow{
	{"<<-->>", graph.StrokeDotted, graph.HeadArrow, graph.HeadArrow},
	{"<<->>", graph.StrokeSolid, graph.HeadArrow, graph.HeadArrow},
	{"-->>", graph.StrokeDotted, graph.HeadArrow, graph.HeadNone},
	{"->>", graph.StrokeSolid, graph.HeadArrow, graph.HeadNone},
	{"--x", graph.StrokeDotted, graph.HeadCross, graph.HeadNone},
	{"-x", graph.StrokeSolid, graph.HeadCross, graph.HeadNone},
	{"--)", graph.StrokeDotted, graph.HeadOpenArrow, graph.HeadNone},
	{"-)", graph.StrokeSolid, graph.HeadOpenArrow, graph.HeadNone},
	{"-->", graph.StrokeDotted, graph.HeadNone, graph.HeadNone},
	{"->", graph.StrokeSolid, graph.HeadNone, graph.HeadNone},
}

type seqParser struct {
	*parser
	seq   *graph.SequenceModel
	known map[string]*graph.Participant
	open  []seqBlock
}

type seqBlock struct {
	fragment int
	line     int
	box      bool
}

var fragmentKinds = map[string]bool{"loop": true, "alt": true, "opt": true, "par": true, "critical": true, "break": true, "rect": true}

func (p *parser) sequence(body int) {
	s := &seqParser{parser: p, seq: &graph.SequenceModel{}, known: map[string]*graph.Participant{}}
	p.d.Sequence = s.seq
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
		s.line(i, text)
	}
	for len(s.open) > 0 {
		top := s.open[len(s.open)-1]
		p.problem(top.line, leadingSpace(p.lines[top.line]), "this block is never closed: add end")
		s.close()
	}
}

func (s *seqParser) participant(id string, line int) *graph.Participant {
	if pt := s.known[id]; pt != nil {
		return pt
	}
	pt := &graph.Participant{ID: id, Label: id, Line: line}
	s.known[id] = pt
	s.seq.Participants = append(s.seq.Participants, pt)
	return pt
}

func (s *seqParser) line(i int, text string) {
	word := firstWord(text)
	rest := strings.TrimSpace(text[len(word):])
	switch word {
	case "create":
		if w := firstWord(rest); w == "participant" || w == "actor" {
			s.line(i, rest)
			return
		}
		s.problem(i, -1, "create must be followed by participant or actor")
		return
	case "destroy":
		if rest != "" {
			s.participant(strings.TrimSpace(rest), i)
		}
		return
	case "participant", "actor":
		s.declare(i, word == "actor", rest)
		return
	case "box":
		s.open = append(s.open, seqBlock{fragment: -1, line: i, box: true})
		return
	case "end":
		if len(s.open) == 0 {
			s.problem(i, leadingSpace(s.lines[i]), "end without a block to close")
			return
		}
		s.close()
		return
	case "else", "and", "option":
		s.section(i, word, rest)
		return
	case "autonumber":
		s.seq.Autonumber = true
		return
	case "activate", "deactivate":
		if rest == "" {
			s.problem(i, -1, word+" needs a participant name")
			return
		}
		s.participant(rest, i)
		step := graph.Step{Activate: rest}
		if word == "deactivate" {
			step = graph.Step{Deactivate: rest}
		}
		s.seq.Steps = append(s.seq.Steps, step)
		return
	case "title", "title:":
		s.d.Title = cleanLabel(strings.TrimPrefix(rest, ":"))
		return
	case "accTitle:", "accDescr:", "accTitle", "accDescr", "links", "link", "properties", "details":
		return
	}
	if strings.EqualFold(word, "note") {
		s.note(i, rest)
		return
	}
	if fragmentKinds[word] {
		s.seq.Fragments = append(s.seq.Fragments, graph.Fragment{Kind: word, Label: cleanLabel(rest), Start: len(s.seq.Steps), End: -1, Line: i})
		s.open = append(s.open, seqBlock{fragment: len(s.seq.Fragments) - 1, line: i})
		return
	}
	if strings.HasPrefix(text, "title:") {
		s.d.Title = cleanLabel(strings.TrimPrefix(text, "title:"))
		return
	}
	s.message(i, text)
}

func (s *seqParser) declare(i int, actor bool, rest string) {
	if rest == "" {
		s.problem(i, -1, "participant needs a name")
		return
	}
	id, alias := rest, ""
	if at := strings.Index(rest, " as "); at >= 0 {
		id, alias = strings.TrimSpace(rest[:at]), strings.TrimSpace(rest[at+4:])
	}
	if open := strings.Index(id, "@{"); open >= 0 {
		id = strings.TrimSpace(id[:open])
	}
	pt := s.participant(id, i)
	pt.Actor = pt.Actor || actor
	if alias != "" {
		pt.Label = cleanLabel(alias)
	}
}

func (s *seqParser) close() {
	top := s.open[len(s.open)-1]
	s.open = s.open[:len(s.open)-1]
	if !top.box {
		s.seq.Fragments[top.fragment].End = len(s.seq.Steps)
	}
}

func (s *seqParser) section(i int, word, rest string) {
	for k := len(s.open) - 1; k >= 0; k-- {
		if s.open[k].box {
			continue
		}
		f := &s.seq.Fragments[s.open[k].fragment]
		f.Sections = append(f.Sections, graph.Section{Label: cleanLabel(rest), At: len(s.seq.Steps)})
		return
	}
	s.problem(i, leadingSpace(s.lines[i]), word+" must be inside alt, par or critical")
}

func (s *seqParser) note(i int, rest string) {
	place, text, ok := strings.Cut(rest, ":")
	if !ok {
		s.problem(i, -1, "a note needs a colon before its text, like Note right of A: text")
		return
	}
	place = strings.TrimSpace(place)
	n := &graph.Note{Text: cleanLabel(text), Line: i}
	lower := strings.ToLower(place)
	var who string
	switch {
	case strings.HasPrefix(lower, "right of "):
		n.Side, who = graph.NoteRight, place[len("right of "):]
	case strings.HasPrefix(lower, "left of "):
		n.Side, who = graph.NoteLeft, place[len("left of "):]
	case strings.HasPrefix(lower, "over "):
		n.Side, who = graph.NoteOver, place[len("over "):]
	default:
		s.problem(i, -1, "a note goes right of, left of or over a participant")
		return
	}
	for _, id := range splitList(who) {
		s.participant(id, i)
		n.Over = append(n.Over, id)
	}
	if len(n.Over) == 0 {
		s.problem(i, -1, "the note does not say which participant it belongs to")
		return
	}
	s.seq.Steps = append(s.seq.Steps, graph.Step{Note: n})
}

func findArrow(text string) (int, seqArrow, bool) {
	for i := 0; i < len(text); i++ {
		if text[i] != '-' && text[i] != '<' {
			continue
		}
		for _, a := range seqArrows {
			if strings.HasPrefix(text[i:], a.token) {
				return i, a, true
			}
		}
	}
	return 0, seqArrow{}, false
}

func (s *seqParser) message(i int, text string) {
	head, body, hasText := strings.Cut(text, ":")
	at, arrow, ok := findArrow(head)
	if !ok {
		s.problem(i, leadingSpace(s.lines[i]), "expected a message like A->>B: hello")
		return
	}
	from := strings.TrimSpace(head[:at])
	to := strings.TrimSpace(head[at+len(arrow.token):])
	m := &graph.Message{Stroke: arrow.stroke, Head: arrow.head, Tail: arrow.tail, Line: i}
	if strings.HasPrefix(to, "+") {
		m.Activate, to = true, strings.TrimSpace(to[1:])
	} else if strings.HasPrefix(to, "-") {
		m.Deactivate, to = true, strings.TrimSpace(to[1:])
	}
	if from == "" || to == "" {
		s.problem(i, leadingSpace(s.lines[i]), "a message needs a sender and a receiver, like A->>B: hello")
		return
	}
	m.From, m.To = from, to
	if hasText {
		m.Text = cleanLabel(body)
	}
	s.participant(from, i)
	s.participant(to, i)
	s.seq.Steps = append(s.seq.Steps, graph.Step{Message: m})
}
