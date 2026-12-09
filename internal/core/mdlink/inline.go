package mdlink

import (
	"strings"
	"unicode"
	"unicode/utf8"
)

type lineParser struct {
	d  *Doc
	st State
}

func (p *lineParser) inline(line string, ln, i, end int) {
	for i < end {
		if p.st.comment {
			j := strings.Index(line[i:end], "-->")
			if j < 0 {
				return
			}
			p.st.comment = false
			i += j + 3
			continue
		}
		switch line[i] {
		case '\\':
			i += 2
			continue
		case '`':
			i = skipCodeSpan(line, i, end)
			continue
		case '<':
			if strings.HasPrefix(line[i:end], "<!--") {
				p.st.comment = true
				i += 4
				continue
			}
			if e := autolinkEnd(line, i, end); e > 0 {
				p.d.Links = append(p.d.Links, Link{
					Kind: Autolink, External: true, Line: ln, Start: i, End: e,
					Target: line[i+1 : e-1], TargetStart: i + 1, TargetEnd: e - 1,
				})
				i = e
				continue
			}
		case '[':
			embed := i > 0 && line[i-1] == '!' && !(i > 1 && line[i-2] == '\\')
			if i+1 < end && line[i+1] == '[' {
				if e := p.wikilink(line, ln, i, end, embed); e > 0 {
					i = e
					continue
				}
			} else if m, ok := parseMdLink(line, i, end); ok {
				p.mdLink(line, ln, i, m, embed)
				p.inline(line, ln, i+1, m.textEnd)
				i = m.end
				continue
			} else if r, ok := parseRefLink(line, i, end); ok {
				l := Link{
					Kind: Markdown, Embed: embed, Line: ln, Start: i, End: r.end,
					Text: line[i+1 : r.textEnd], TargetStart: r.labelStart, TargetEnd: r.labelEnd,
					Ref: RefKey(line[r.labelStart:r.labelEnd]),
				}
				if embed {
					l.Start--
				}
				p.d.Links = append(p.d.Links, l)
				i = r.end
				continue
			}
		case '#':
			if e := tagEnd(line, i, end); e > 0 {
				p.d.Tags = append(p.d.Tags, Tag{Name: line[i+1 : e], Line: ln, Start: i, End: e})
				i = e
				continue
			}
		case 'h':
			if e := bareURLEnd(line, i, end); e > 0 {
				p.d.Links = append(p.d.Links, Link{
					Kind: BareURL, External: true, Line: ln, Start: i, End: e,
					Target: line[i:e], TargetStart: i, TargetEnd: e,
				})
				i = e
				continue
			}
		}
		i++
	}
}

func skipCodeSpan(line string, i, end int) int {
	n := 0
	for i+n < end && line[i+n] == '`' {
		n++
	}
	for j := i + n; j < end; {
		if line[j] != '`' {
			j++
			continue
		}
		k := 0
		for j+k < end && line[j+k] == '`' {
			k++
		}
		if k == n {
			return j + k
		}
		j += k
	}
	return i + n
}

func autolinkEnd(line string, i, end int) int {
	j := i + 1
	for j < end && isSchemeByte(line[j]) {
		j++
	}
	if j-i-1 < 2 || j >= end || line[j] != ':' || !isAlpha(line[i+1]) {
		return 0
	}
	for j++; j < end; j++ {
		switch line[j] {
		case '>':
			return j + 1
		case ' ', '\t', '<':
			return 0
		}
	}
	return 0
}

func isAlpha(c byte) bool { return c|0x20 >= 'a' && c|0x20 <= 'z' }
func isDigit(c byte) bool { return c >= '0' && c <= '9' }
func isSchemeByte(c byte) bool {
	return isAlpha(c) || isDigit(c) || c == '+' || c == '.' || c == '-'
}

func hasScheme(dest string) bool {
	if strings.HasPrefix(dest, "//") {
		return true
	}
	i := 0
	for i < len(dest) && isSchemeByte(dest[i]) {
		i++
	}
	return i >= 2 && i < len(dest) && dest[i] == ':' && isAlpha(dest[0])
}

func (p *lineParser) wikilink(line string, ln, i, end int, embed bool) int {
	rel := strings.Index(line[i+2:end], "]]")
	if rel < 0 {
		return 0
	}
	is, ie := i+2, i+2+rel
	inner := line[is:ie]

	if strings.Contains(inner, "[[") {
		return 0
	}
	body, alias := inner, ""
	if pipe := strings.IndexByte(inner, '|'); pipe >= 0 {
		alias = strings.TrimSpace(inner[pipe+1:])
		body = inner[:pipe]

		body = strings.TrimSuffix(body, "\\")
	}
	target, anchor := body, ""
	if hash := strings.IndexByte(body, '#'); hash >= 0 {
		target, anchor = body[:hash], strings.TrimSpace(body[hash+1:])
	}
	ts, te := is, is+len(target)
	for ts < te && line[ts] == ' ' {
		ts++
	}
	for te > ts && line[te-1] == ' ' {
		te--
	}
	if ts == te && anchor == "" {
		return 0
	}
	l := Link{
		Kind: Wiki, Embed: embed, Line: ln, Start: i, End: ie + 2,
		Target: line[ts:te], Text: alias, TargetStart: ts, TargetEnd: te,
	}
	if embed {
		l.Start--
	}
	if strings.HasPrefix(anchor, "^") {
		l.BlockID = anchor[1:]
	} else {
		l.Heading = anchor
	}
	p.d.Links = append(p.d.Links, l)
	return l.End
}

type mdSpan struct {
	textEnd    int
	destStart  int
	destEnd    int
	titleStart int
	titleEnd   int
	end        int
}

func parseMdLink(line string, i, end int) (mdSpan, bool) {
	var m mdSpan
	depth := 0
	j := i + 1
	for ; j < end; j++ {
		c := line[j]
		if c == '\\' {
			j++
		} else if c == '`' {
			j = skipCodeSpan(line, j, end) - 1
		} else if c == '[' {
			depth++
		} else if c == ']' {
			if depth == 0 {
				break
			}
			depth--
		}
	}
	if j+1 >= end || line[j] != ']' || line[j+1] != '(' {
		return m, false
	}
	m.textEnd = j
	k := j + 2
	skipSpace := func() {
		for k < end && (line[k] == ' ' || line[k] == '\t') {
			k++
		}
	}
	skipSpace()
	if k < end && line[k] == '<' {
		close := strings.IndexByte(line[k:end], '>')
		if close < 0 {
			return m, false
		}
		m.destStart, m.destEnd = k+1, k+close
		k += close + 1
	} else {
		m.destStart = k
		parens := 0
	dest:
		for k < end {
			switch line[k] {
			case '\\':
				k++
			case ' ', '\t':
				break dest
			case '(':
				parens++
			case ')':
				if parens == 0 {
					break dest
				}
				parens--
			}
			k++
		}
		k = min(k, end)
		m.destEnd = k
	}
	if m.destEnd == m.destStart {
		return m, false
	}
	skipSpace()
	if k < end && (line[k] == '"' || line[k] == '\'' || line[k] == '(') {
		closer := line[k]
		if closer == '(' {
			closer = ')'
		}
		close := strings.IndexByte(line[k+1:end], closer)
		if close < 0 {
			return m, false
		}
		m.titleStart, m.titleEnd = k+1, k+1+close
		k += close + 2
		skipSpace()
	}
	if k >= end || line[k] != ')' {
		return m, false
	}
	m.end = k + 1
	return m, true
}

func (p *lineParser) mdLink(line string, ln, i int, m mdSpan, embed bool) {
	l := Link{
		Kind: Markdown, Embed: embed, Line: ln, Start: i, End: m.end,
		Text: line[i+1 : m.textEnd], Title: line[m.titleStart:m.titleEnd],
		TargetStart: m.destStart, TargetEnd: m.destEnd,
	}
	if embed {
		l.Start--
	}
	l.TargetEnd = m.destStart + applyDest(&l, line[m.destStart:m.destEnd])
	p.d.Links = append(p.d.Links, l)
}

func applyDest(l *Link, dest string) (pathLen int) {
	if hasScheme(dest) {
		l.External = true
		l.Target = dest
		return len(dest)
	}
	pathPart, frag := dest, ""
	if hash := strings.IndexByte(dest, '#'); hash >= 0 {
		pathPart, frag = dest[:hash], DecodeDest(dest[hash+1:])
	}
	l.Target = DecodeDest(pathPart)
	if strings.HasPrefix(frag, "^") {
		l.BlockID = frag[1:]
	} else {
		l.Heading = frag
	}
	return len(pathPart)
}

type refSpan struct {
	textEnd    int
	labelStart int
	labelEnd   int
	end        int
}

func bracketEnd(line string, i, end int) int {
	depth := 0
	for j := i + 1; j < end; j++ {
		switch line[j] {
		case '\\':
			j++
		case '`':
			j = skipCodeSpan(line, j, end) - 1
		case '[':
			depth++
		case ']':
			if depth == 0 {
				return j
			}
			depth--
		}
	}
	return -1
}

func parseRefLink(line string, i, end int) (refSpan, bool) {
	var r refSpan
	textEnd := bracketEnd(line, i, end)
	if textEnd < 0 || textEnd == i+1 || textEnd+1 >= end || line[textEnd+1] != '[' || line[i+1] == '^' {
		return r, false
	}
	labelEnd := strings.IndexByte(line[textEnd+2:end], ']')
	if labelEnd < 0 || strings.IndexByte(line[textEnd+2:textEnd+2+labelEnd], '[') >= 0 {
		return r, false
	}
	r.textEnd, r.labelStart, r.labelEnd, r.end = textEnd, textEnd+2, textEnd+2+labelEnd, textEnd+3+labelEnd
	if labelEnd == 0 {
		r.labelStart, r.labelEnd = i+1, textEnd
	}
	if strings.TrimSpace(line[r.labelStart:r.labelEnd]) == "" {
		return r, false
	}
	return r, true
}

func RefKey(label string) string {
	return strings.ToLower(strings.Join(strings.Fields(label), " "))
}

func refDefinition(line string) (label string, def RefDef, ok bool) {
	ind := 0
	for ind < len(line) && line[ind] == ' ' {
		ind++
	}
	if ind > 3 || ind+1 >= len(line) || line[ind] != '[' || line[ind+1] == '^' {
		return "", def, false
	}
	closeAt := bracketEnd(line, ind, len(line))
	if closeAt < 0 || closeAt+1 >= len(line) || line[closeAt+1] != ':' {
		return "", def, false
	}
	label = RefKey(line[ind+1 : closeAt])
	k := closeAt + 2
	for k < len(line) && (line[k] == ' ' || line[k] == '\t') {
		k++
	}
	if label == "" || k >= len(line) {
		return "", def, false
	}
	if line[k] == '<' {
		closing := strings.IndexByte(line[k:], '>')
		if closing < 0 {
			return "", def, false
		}
		def.Start, def.End = k+1, k+closing
		k += closing + 1
	} else {
		def.Start = k
		for k < len(line) && line[k] != ' ' && line[k] != '\t' {
			k++
		}
		def.End = k
	}
	if def.End == def.Start {
		return "", def, false
	}
	def.Dest = line[def.Start:def.End]
	title := strings.TrimSpace(line[k:])
	if title != "" {
		opener, closer := title[0], title[len(title)-1]
		paired := (opener == '"' && closer == '"') || (opener == '\'' && closer == '\'') || (opener == '(' && closer == ')')
		if len(title) < 2 || !paired {
			return "", def, false
		}
		def.Title = title[1 : len(title)-1]
	}
	return label, def, true
}

func RefDefinition(line string) (label string, def RefDef, ok bool) {
	return refDefinition(line)
}

func ResolveRef(l *Link, def RefDef) {
	applyDest(l, def.Dest)
	l.Title = def.Title
}

func (d *Doc) resolveRefs() {
	kept := d.Links[:0]
	for _, l := range d.Links {
		if l.Ref != "" {
			def, ok := d.Refs[l.Ref]
			if !ok {
				continue
			}
			ResolveRef(&l, def)
		}
		kept = append(kept, l)
	}
	d.Links = kept
}

func isTagRune(r rune) bool {
	if r < utf8.RuneSelf {
		c := byte(r)
		return isAlpha(c) || isDigit(c) || c == '_' || c == '-' || c == '/'
	}

	return !unicode.IsSpace(r) && !unicode.IsPunct(r)
}

func tagEnd(line string, i, end int) int {
	if i > 0 {

		if c := line[i-1]; c != ' ' && c != '\t' && c != '(' {
			return 0
		}
	}
	j := i + 1
	nonNumeric := false
	for j < end {
		r, size := rune(line[j]), 1
		if r >= utf8.RuneSelf {
			r, size = utf8.DecodeRuneInString(line[j:end])
		}
		if !isTagRune(r) {
			break
		}
		if !(r >= '0' && r <= '9') && r != '/' {
			nonNumeric = true
		}
		j += size
	}
	for j > i+1 && line[j-1] == '/' {
		j--
	}
	if j == i+1 || !nonNumeric {
		return 0
	}
	return j
}

func bareURLEnd(line string, i, end int) int {
	rest := line[i:end]
	if !strings.HasPrefix(rest, "http://") && !strings.HasPrefix(rest, "https://") {
		return 0
	}
	if i > 0 {
		if c := line[i-1]; isAlpha(c) || isDigit(c) || c >= utf8.RuneSelf {
			return 0
		}
	}
	scheme := strings.Index(rest, "://") + 3
	j := i + scheme
loop:
	for j < end {
		switch line[j] {
		case ' ', '\t', '<', '>', '"', '`':
			break loop
		}
		j++
	}

	for j > i+scheme {
		c := line[j-1]
		if strings.IndexByte(".,;:!?'*_~", c) >= 0 {
			j--
			continue
		}
		if c == ')' && strings.Count(line[i:j], "(") < strings.Count(line[i:j], ")") {
			j--
			continue
		}
		if c == ']' && strings.Count(line[i:j], "[") < strings.Count(line[i:j], "]") {
			j--
			continue
		}
		break
	}
	if j == i+scheme {
		return 0
	}
	return j
}
