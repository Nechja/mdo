package mermaid

import (
	"regexp"
	"strings"

	"mdoffice/internal/core/diagram/graph"
)

const erName = `([\p{L}\p{N}_\-]+(?:\["[^"]*"\])?|"[^"]*")`

var erRelation = regexp.MustCompile(`^` + erName + `\s*(\|o|o\||\|\||\}o|\}\||\{|\})(--|\.\.)(o\||\|o|\|\||o\{|\|\{|\}|\{)\s*` + erName + `\s*(?::\s*(.*))?$`)

var erWordRelation = regexp.MustCompile(`^` + erName + `\s+(.+?)\s+(to|optionally to)\s+(.+?)\s+` + erName + `\s*(?::\s*(.*))?$`)

type erParser struct {
	*parser
	entity string
	at     int
	rows   []string
}

func (p *parser) er(body int) {
	e := &erParser{parser: p}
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
		e.line(i, text)
	}
	if e.entity != "" {
		p.problem(e.at, leadingSpace(p.lines[e.at]), "entity "+e.entity+" is never closed: add }")
		e.finish()
	}
}

func cardinality(token string) graph.Head {
	switch token {
	case "|o", "o|":
		return graph.HeadZeroOrOne
	case "||":
		return graph.HeadOne
	case "}o", "o{", "{", "}":
		return graph.HeadZeroOrMore
	case "}|", "|{":
		return graph.HeadOneOrMore
	}
	return graph.HeadNone
}

var wordCardinality = map[string]graph.Head{
	"one or zero": graph.HeadZeroOrOne, "zero or one": graph.HeadZeroOrOne, "only one": graph.HeadOne,
	"exactly one": graph.HeadOne, "one": graph.HeadOne, "1": graph.HeadOne, "zero or more": graph.HeadZeroOrMore,
	"zero or many": graph.HeadZeroOrMore, "many(0)": graph.HeadZeroOrMore, "0+": graph.HeadZeroOrMore,
	"one or more": graph.HeadOneOrMore, "one or many": graph.HeadOneOrMore, "many(1)": graph.HeadOneOrMore,
	"1+": graph.HeadOneOrMore,
}

func (e *erParser) entityNode(raw string, i int) *graph.Node {
	raw = strings.TrimSpace(raw)
	label := ""
	if strings.HasPrefix(raw, `"`) {
		raw = strings.Trim(raw, `"`)
	} else if at := strings.Index(raw, `["`); at > 0 && strings.HasSuffix(raw, `"]`) {
		label = cleanLabel(raw[at+1 : len(raw)-1])
		raw = raw[:at]
	}
	n := e.node(raw, i)
	if label != "" {
		n.Label = label
	}
	return n
}

func (e *erParser) finish() {
	n := e.nodes[e.entity]
	if n != nil && len(e.rows) > 0 {
		n.Sections = append(n.Sections, e.rows)
	}
	e.entity, e.rows = "", nil
}

func (e *erParser) line(i int, text string) {
	if e.entity != "" {
		if text == "}" {
			e.finish()
			return
		}
		e.attribute(i, text)
		return
	}
	word := firstWord(text)
	switch word {
	case "direction":
		if dir, ok := parseDirection(strings.TrimSpace(text[len(word):])); ok {
			e.d.Direction = dir
			return
		}
	case "classDef":
		e.classDef(i, text[len(word):])
		return
	case "class":
		e.assignClass(i, text[len(word):])
		return
	case "style":
		id, props, _ := strings.Cut(strings.TrimSpace(text[len(word):]), " ")
		n := e.node(id, i)
		n.Style = parseStyle(props, n.Style)
		return
	case "title", "accTitle:", "accDescr:":
		return
	}
	if m := erRelation.FindStringSubmatch(text); m != nil {
		from, to := e.entityNode(m[1], i), e.entityNode(m[5], i)
		edge := &graph.Edge{From: from.ID, To: to.ID, Tail: cardinality(m[2]), Head: cardinality(m[4]), Label: cleanLabel(m[6]), Line: i}
		if m[3] == ".." {
			edge.Stroke = graph.StrokeDotted
		}
		e.addEdge(edge)
		return
	}
	if m := erWordRelation.FindStringSubmatch(text); m != nil {
		tail, okTail := wordCardinality[strings.ToLower(m[2])]
		head, okHead := wordCardinality[strings.ToLower(m[4])]
		if okTail && okHead {
			from, to := e.entityNode(m[1], i), e.entityNode(m[5], i)
			edge := &graph.Edge{From: from.ID, To: to.ID, Tail: tail, Head: head, Label: cleanLabel(m[6]), Line: i}
			if m[3] == "optionally to" {
				edge.Stroke = graph.StrokeDotted
			}
			e.addEdge(edge)
			return
		}
	}
	cleaned, emptyBlock := stripEmptyBraces(text)
	open := !emptyBlock && strings.HasSuffix(cleaned, "{")
	name := strings.TrimSpace(strings.TrimSuffix(cleaned, "{"))
	if emptyBlock || open || !strings.ContainsAny(name, " \t") || strings.HasPrefix(name, `"`) {
		classes := ""
		if at := strings.Index(name, ":::"); at >= 0 {
			name, classes = name[:at], name[at+3:]
		}
		if name == "" || strings.ContainsAny(strings.TrimSpace(name), " \t") && !strings.Contains(name, `"`) {
			e.problem(i, leadingSpace(e.lines[i]), "an entity name cannot contain spaces")
			return
		}
		n := e.entityNode(name, i)
		n.Implicit = false
		if classes != "" {
			n.Classes = appendUnique(n.Classes, strings.TrimSpace(classes))
		}
		if open {
			e.entity, e.at = n.ID, i
		}
		return
	}
	e.problem(i, leadingSpace(e.lines[i]), "expected an entity or a relationship like CUSTOMER ||--o{ ORDER : places")
}

func (e *erParser) attribute(i int, text string) {
	if comment := strings.IndexByte(text, '"'); comment >= 0 {
		text = strings.TrimSpace(text[:comment])
	}
	fields := strings.Fields(text)
	if len(fields) < 2 {
		e.problem(i, leadingSpace(e.lines[i]), "an attribute needs a type and a name, like string name")
		return
	}
	e.rows = append(e.rows, strings.Join(fields, " "))
}
