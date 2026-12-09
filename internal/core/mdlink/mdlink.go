package mdlink

import (
	"sort"
	"strconv"
	"strings"
)

type Kind uint8

const (
	Wiki Kind = iota

	Markdown

	Autolink

	BareURL
)

type Link struct {
	Kind Kind

	Embed bool

	External bool

	Line int

	Start, End int

	Target string

	Heading string

	BlockID string

	Text string

	Title string

	TargetStart, TargetEnd int

	Ref string
}

type RefDef struct {
	Line       int
	Start, End int
	Dest       string
	Title      string
}

type Tag struct {
	Name       string
	Line       int
	Start, End int
}

type Heading struct {
	Level int

	Text string

	Slug string
	Line int

	Start, End int
}

type Doc struct {
	FrontMatter FrontMatter
	Headings    []Heading
	Links       []Link
	Tags        []Tag
	Refs        map[string]RefDef
}

type State struct {
	fenceChar byte
	fenceLen  uint16
	comment   bool
}

func (s State) InFence() bool { return s.fenceLen > 0 }

func (s State) InComment() bool { return s.comment }

const byteOrderMark = "\ufeff"

func blankByteOrderMark(text string) string {
	if rest, ok := strings.CutPrefix(text, byteOrderMark); ok {
		return "   " + rest
	}
	return text
}

func Parse(text string) *Doc {
	d := &Doc{}
	off, ln := 0, 0
	if fm, bodyOff, ok := parseFrontMatter(text); ok {
		d.FrontMatter = fm
		off, ln = bodyOff, fm.EndLine+1
	}
	text = blankByteOrderMark(text)
	var st State
	para := paragraph{line: -1}
	for off <= len(text) {
		var line string
		if nl := strings.IndexByte(text[off:], '\n'); nl < 0 {
			line = text[off:]
			off = len(text) + 1
		} else {
			line = text[off : off+nl]
			off += nl + 1
		}
		if len(line) > 0 && line[len(line)-1] == '\r' {
			line = line[:len(line)-1]
		}
		before, headings := st, len(d.Headings)
		if line != "" {
			st = ParseLine(d, line, ln, st)
		}
		plain := !before.InFence() && !before.InComment() && !st.InFence() && len(d.Headings) == headings
		if level := underlineLevel(line); plain && level > 0 && para.line >= 0 && para.line == ln-1 {
			d.Headings = append(d.Headings, para.heading(level))
			para.line = -1
		} else if plain && startsParagraph(line) {
			para = paragraph{line: ln, text: line}
		} else {
			para.line = -1
		}
		ln++
	}
	d.resolveRefs()
	dedupeSlugs(d.Headings)
	return d
}

type paragraph struct {
	line int
	text string
}

func (p paragraph) heading(level int) Heading {
	cs, ce := 0, len(p.text)
	for cs < ce && (p.text[cs] == ' ' || p.text[cs] == '\t') {
		cs++
	}
	for ce > cs && (p.text[ce-1] == ' ' || p.text[ce-1] == '\t') {
		ce--
	}
	text := PlainText(p.text[cs:ce])
	return Heading{Level: level, Text: text, Slug: Slug(text), Line: p.line, Start: cs, End: ce}
}

func underlineLevel(line string) int {
	ind := 0
	for ind < len(line) && ind < 3 && line[ind] == ' ' {
		ind++
	}
	rest := strings.TrimRight(line[ind:], " \t")
	if rest == "" || (rest[0] != '=' && rest[0] != '-') || runLen(rest, rest[0]) != len(rest) {
		return 0
	}
	if rest[0] == '=' {
		return 1
	}
	return 2
}

func startsParagraph(line string) bool {
	ind := 0
	for ind < len(line) && line[ind] == ' ' {
		ind++
	}
	rest := line[ind:]
	if ind > 3 || rest == "" || rest[0] == '\t' {
		return false
	}
	switch rest[0] {
	case '>', '|', '#':
		return rest[0] == '#' && !isATXStart(rest)
	case '-', '*', '+':
		if len(rest) == 1 || rest[1] == ' ' || rest[1] == '\t' {
			return false
		}
		return !isRuleLine(rest)
	case '_', '=':
		return !isRuleLine(rest)
	}
	digits := 0
	for digits < len(rest) && isDigit(rest[digits]) {
		digits++
	}
	if digits > 0 && digits < len(rest) && (rest[digits] == '.' || rest[digits] == ')') &&
		(digits+1 == len(rest) || rest[digits+1] == ' ') {
		return false
	}
	_, _, isDef := refDefinition(line)
	return !isDef
}

func isATXStart(rest string) bool {
	n := runLen(rest, '#')
	return n <= 6 && (len(rest) == n || rest[n] == ' ' || rest[n] == '\t')
}

func isRuleLine(rest string) bool {
	count := 0
	for i := 0; i < len(rest); i++ {
		switch rest[i] {
		case rest[0]:
			count++
		case ' ', '\t':
		default:
			return false
		}
	}
	return count >= 3 || rest[0] == '='
}

func ParseLine(d *Doc, line string, lineNo int, st State) State {
	p := lineParser{d: d, st: st}
	if !st.comment && st.fenceLen == 0 {
		if label, def, ok := refDefinition(line); ok {
			def.Line = lineNo
			if d.Refs == nil {
				d.Refs = map[string]RefDef{}
			}
			if _, defined := d.Refs[label]; !defined {
				d.Refs[label] = def
			}
		}
	}
	if !st.comment {
		ind := 0
		for ind < len(line) && (line[ind] == ' ' || line[ind] == '\t') {
			ind++
		}
		rest := line[ind:]
		if st.fenceLen > 0 {
			if n := runLen(rest, st.fenceChar); n >= int(st.fenceLen) && strings.TrimSpace(rest[n:]) == "" {
				return State{}
			}
			return st
		}
		if len(rest) >= 3 && (rest[0] == '`' || rest[0] == '~') {

			if n := runLen(rest, rest[0]); n >= 3 && (rest[0] == '~' || strings.IndexByte(rest[n:], '`') < 0) {
				return State{fenceChar: rest[0], fenceLen: uint16(min(n, 1<<15))}
			}
		}
		if ind <= 3 && len(rest) > 0 && rest[0] == '#' {
			if n := runLen(rest, '#'); n <= 6 && (len(rest) == n || rest[n] == ' ' || rest[n] == '\t') {
				cs, ce := headingContent(line, ind+n)
				text := PlainText(line[cs:ce])
				d.Headings = append(d.Headings, Heading{Level: n, Text: text, Slug: Slug(text), Line: lineNo, Start: cs, End: ce})
				p.inline(line, lineNo, cs, ce)
				return p.st
			}
		}
	}
	p.inline(line, lineNo, 0, len(line))
	return p.st
}

func headingContent(line string, from int) (int, int) {
	s, e := from, len(line)
	for s < e && (line[s] == ' ' || line[s] == '\t') {
		s++
	}
	for e > s && (line[e-1] == ' ' || line[e-1] == '\t') {
		e--
	}
	k := e
	for k > s && line[k-1] == '#' {
		k--
	}
	if k < e && (k == s || line[k-1] == ' ' || line[k-1] == '\t') {
		e = k
		for e > s && (line[e-1] == ' ' || line[e-1] == '\t') {
			e--
		}
	}
	return s, e
}

func dedupeSlugs(hs []Heading) {
	if len(hs) < 2 {
		return
	}
	seen := make(map[string]int, len(hs))
	for i := range hs {
		base := hs[i].Slug
		n, dup := seen[base]
		if dup {

			for {
				n++
				cand := base + "-" + strconv.Itoa(n)
				if _, taken := seen[cand]; !taken {
					hs[i].Slug = cand
					break
				}
			}
			seen[base] = n
		}
		seen[hs[i].Slug] = 0
	}
}

func runLen(s string, c byte) int {
	n := 0
	for n < len(s) && s[n] == c {
		n++
	}
	return n
}

func (d *Doc) LinksOnLine(line int) []Link {
	lo := sort.Search(len(d.Links), func(i int) bool { return d.Links[i].Line >= line })
	hi := lo
	for hi < len(d.Links) && d.Links[hi].Line == line {
		hi++
	}
	return d.Links[lo:hi]
}

func (d *Doc) LinkAt(line, col int) (Link, bool) {
	for _, l := range d.LinksOnLine(line) {
		if l.Start <= col && col < l.End {
			return l, true
		}
	}
	return Link{}, false
}

func (d *Doc) TagAt(line, col int) (Tag, bool) {
	lo := sort.Search(len(d.Tags), func(i int) bool { return d.Tags[i].Line >= line })
	for ; lo < len(d.Tags) && d.Tags[lo].Line == line; lo++ {
		if t := d.Tags[lo]; t.Start <= col && col < t.End {
			return t, true
		}
	}
	return Tag{}, false
}

func (d *Doc) HeadingAt(line int) (Heading, bool) {
	i := sort.Search(len(d.Headings), func(i int) bool { return d.Headings[i].Line > line })
	if i == 0 {
		return Heading{}, false
	}
	return d.Headings[i-1], true
}

func (d *Doc) AllTags() []string {
	if len(d.Tags) == 0 && len(d.FrontMatter.Tags) == 0 {
		return nil
	}
	var out []string
	add := func(name string) {
		for _, have := range out {
			if strings.EqualFold(have, name) {
				return
			}
		}
		out = append(out, name)
	}
	for _, t := range d.FrontMatter.Tags {
		add(t)
	}
	for _, t := range d.Tags {
		add(t.Name)
	}
	return out
}

func LinkAt(text string, line, col int) (Link, bool) {
	return Parse(text).LinkAt(line, col)
}
