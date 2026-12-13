package export

import (
	"net/url"
	"path"
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"

	"mdoffice/internal/core/safeurl"
)

const escapable = "!\"#$%&'()*+,-./:;<=>?@[\\]^_`{|}~"

var (
	entityPattern = regexp.MustCompile(`^&(?:[a-zA-Z][a-zA-Z0-9]{1,31}|#[0-9]{1,7}|#[xX][0-9a-fA-F]{1,6});`)
	urlPattern    = regexp.MustCompile(`^https?://[^\s<>]+`)
	wwwPattern    = regexp.MustCompile(`^www\.[^\s<>]+\.[^\s<>]+`)
	tagPattern    = regexp.MustCompile(`^#[\p{L}_][\p{L}\p{N}_/-]*`)
	autoPattern   = regexp.MustCompile(`^<((?:https?://|mailto:)[^\s<>]+)>`)
)

type spanBuilder struct {
	out             []span
	text            strings.Builder
	noInlineBefore  int
	noDisplayBefore int
	nextLine        int
}

func (b *spanBuilder) flush() {
	if b.text.Len() > 0 {
		b.out = append(b.out, span{kind: spanText, text: b.text.String()})
		b.text.Reset()
	}
}

func (b *spanBuilder) add(s span) {
	b.flush()
	b.out = append(b.out, s)
}

func (b *spanBuilder) done() []span {
	b.flush()
	return b.out
}

func (p *parser) inline(s string) []span {
	s = p.withFigureRefs(s)
	var b spanBuilder
	i := 0
	for i < len(s) {
		if n := p.inlineAt(s, i, &b); n > 0 {
			i += n
			continue
		}
		_, size := utf8.DecodeRuneInString(s[i:])
		b.text.WriteString(s[i : i+size])
		i += size
	}
	return b.done()
}

func (p *parser) inlineAt(s string, i int, b *spanBuilder) int {
	rest := s[i:]
	switch s[i] {
	case '\\':
		return inlineEscape(rest, b)
	case '\n':
		if p.opts.KeepBreaks {
			b.add(span{kind: spanBreak})
		} else {
			b.add(span{kind: spanBreak, text: "\n"})
		}
		return 1
	case ' ':
		if n := hardBreak(rest); n > 0 {
			b.add(span{kind: spanBreak})
			return n
		}
	case '`':
		return inlineCode(rest, b)
	case '$':
		return p.math(s, i, b)
	case '*', '_':
		return p.emphasis(s, i, b)
	case '~':
		return p.paired(s, i, '~', spanStrike, b)
	case '=':
		return p.paired(s, i, '=', spanMark, b)
	case '!':
		if strings.HasPrefix(rest, "![[") {
			if n := p.wikilink(rest[1:], true, b); n > 0 {
				return n + 1
			}
		}
		if strings.HasPrefix(rest, "![") {
			return p.link(rest[1:], true, b)
		}
	case '[':
		if strings.HasPrefix(rest, "[[") {
			return p.wikilink(rest, false, b)
		}
		if strings.HasPrefix(rest, "[^") {
			if n := p.footnoteRef(rest, b); n > 0 {
				return n
			}
		}
		return p.link(rest, false, b)
	case '<':
		if m := autoPattern.FindStringSubmatch(rest); m != nil {
			b.add(span{kind: spanLink, href: m[1], children: []span{{kind: spanText, text: strings.TrimPrefix(m[1], "mailto:")}}})
			return len(m[0])
		}
	case '&':
		if m := entityPattern.FindString(rest); m != "" {
			b.add(span{kind: spanEntity, text: m})
			return len(m)
		}
	case 'h', 'w':
		if boundaryBefore(s, i) {
			return bareURL(rest, b)
		}
	case '#':
		if boundaryBefore(s, i) {
			if m := tagPattern.FindString(rest); m != "" {
				b.add(span{kind: spanTag, text: m})
				return len(m)
			}
		}
	}
	return 0
}

func bareURL(rest string, b *spanBuilder) int {
	m := urlPattern.FindString(rest)
	prefix := ""
	if m == "" {
		m = wwwPattern.FindString(rest)
		if m == "" {
			return 0
		}
		prefix = "https://"
	}
	m = trimURLTail(m)
	if m == "" {
		return 0
	}
	b.add(span{kind: spanLink, href: prefix + m, children: []span{{kind: spanText, text: m}}})
	return len(m)
}

func trimURLTail(m string) string {
	for len(m) > 0 {
		last := m[len(m)-1]
		if strings.IndexByte(".,;:!?'\"", last) >= 0 {
			m = m[:len(m)-1]
			continue
		}
		if last == ')' && strings.Count(m, ")") > strings.Count(m, "(") {
			m = m[:len(m)-1]
			continue
		}
		break
	}
	return m
}

func boundaryBefore(s string, i int) bool {
	if i == 0 {
		return true
	}
	r, _ := utf8.DecodeLastRuneInString(s[:i])
	return unicode.IsSpace(r) || strings.ContainsRune("([{>\"'", r)
}

func inlineEscape(rest string, b *spanBuilder) int {
	if len(rest) < 2 {
		return 0
	}
	if rest[1] == '\n' {
		b.add(span{kind: spanBreak})
		return 2
	}
	if strings.IndexByte(escapable, rest[1]) >= 0 {
		b.text.WriteByte(rest[1])
		return 2
	}
	return 0
}

func hardBreak(rest string) int {
	n := 0
	for n < len(rest) && rest[n] == ' ' {
		n++
	}
	if n >= 2 && n < len(rest) && rest[n] == '\n' {
		return n + 1
	}
	return 0
}

func runLength(s string, c byte) int {
	n := 0
	for n < len(s) && s[n] == c {
		n++
	}
	return n
}

func inlineCode(rest string, b *spanBuilder) int {
	n := runLength(rest, '`')
	for j := n; j < len(rest); {
		if rest[j] != '`' {
			j++
			continue
		}
		m := runLength(rest[j:], '`')
		if m == n {
			body := strings.ReplaceAll(rest[n:j], "\n", " ")
			if len(body) > 2 && body[0] == ' ' && body[len(body)-1] == ' ' && strings.TrimSpace(body) != "" {
				body = body[1 : len(body)-1]
			}
			b.add(span{kind: spanCode, text: body})
			return j + m
		}
		j += m
	}
	b.text.WriteString(rest[:n])
	return n
}

func skipCode(s string, j int) int {
	n := runLength(s[j:], '`')
	for k := j + n; k < len(s); {
		if s[k] != '`' {
			k++
			continue
		}
		m := runLength(s[k:], '`')
		if m == n {
			return k + m
		}
		k += m
	}
	return j + n
}

func isWordRune(r rune) bool { return unicode.IsLetter(r) || unicode.IsDigit(r) }

func closingRun(s string, from int, c byte, n int) (at, length int) {
	fallbackAt, fallbackLen := -1, 0
	for j := from; j < len(s); {
		switch {
		case s[j] == '\\':
			j += 2
		case s[j] == '`':
			j = skipCode(s, j)
		case s[j] == c:
			m := runLength(s[j:], c)
			prev, _ := utf8.DecodeLastRuneInString(s[:j])
			next, _ := utf8.DecodeRuneInString(s[j+m:])
			closes := j > from && !unicode.IsSpace(prev) && (c != '_' || !isWordRune(next))
			if closes && m == n {
				return j, m
			}
			if closes && m > n && fallbackAt < 0 {
				fallbackAt, fallbackLen = j, m
			}
			j += m
		default:
			j++
		}
	}
	return fallbackAt, fallbackLen
}

func (p *parser) emphasis(s string, i int, b *spanBuilder) int {
	c := s[i]
	n := runLength(s[i:], c)
	literal := func() int {
		b.text.WriteString(s[i : i+n])
		return n
	}
	if n > 3 || i+n >= len(s) {
		return literal()
	}
	next, _ := utf8.DecodeRuneInString(s[i+n:])
	if unicode.IsSpace(next) {
		return literal()
	}
	if c == '_' && i > 0 {
		if prev, _ := utf8.DecodeLastRuneInString(s[:i]); isWordRune(prev) {
			return literal()
		}
	}
	at, length := closingRun(s, i+n, c, n)
	if at < 0 {
		return literal()
	}
	end := at
	if length > n {
		end = at + length - n
	}
	inner := p.inline(s[i+n : end])
	switch n {
	case 1:
		b.add(span{kind: spanItalic, children: inner})
	case 2:
		b.add(span{kind: spanBold, children: inner})
	default:
		b.add(span{kind: spanBold, children: []span{{kind: spanItalic, children: inner}}})
	}
	return end + n - i
}

func closingPaired(s string, from int, c byte) int {
	for j := from; j < len(s); {
		switch s[j] {
		case '\\':
			j += 2
		case '`':
			j = skipCode(s, j)
		case c:
			m := runLength(s[j:], c)
			prev, _ := utf8.DecodeLastRuneInString(s[:j])
			if m == 2 && j > from && !unicode.IsSpace(prev) {
				return j
			}
			j += m
		default:
			j++
		}
	}
	return -1
}

func (p *parser) paired(s string, i int, c byte, kind spanKind, b *spanBuilder) int {
	n := runLength(s[i:], c)
	if n != 2 || i+2 >= len(s) {
		b.text.WriteString(s[i : i+n])
		return n
	}
	next, _ := utf8.DecodeRuneInString(s[i+2:])
	if unicode.IsSpace(next) {
		b.text.WriteString(s[i : i+2])
		return 2
	}
	at := closingPaired(s, i+2, c)
	if at < 0 {
		b.text.WriteString(s[i : i+2])
		return 2
	}
	b.add(span{kind: kind, children: p.inline(s[i+2 : at])})
	return at + 2 - i
}

func (p *parser) wikilink(rest string, embed bool, b *spanBuilder) int {
	end := strings.Index(rest, "]]")
	if end < 0 || strings.Contains(rest[:end], "\n") || strings.Contains(rest[2:end], "[") {
		return 0
	}
	body := rest[2:end]
	if strings.TrimSpace(body) == "" {
		return 0
	}
	target, alias, hasAlias := strings.Cut(body, "|")
	target = strings.TrimSuffix(target, "\\")
	target, heading, _ := strings.Cut(strings.TrimSpace(target), "#")
	target = strings.TrimSpace(target)
	label := strings.TrimSpace(alias)
	if !hasAlias || label == "" {
		label = target
		if heading != "" && target != "" {
			label = target + " › " + heading
		} else if heading != "" {
			label = heading
		}
	}
	if embed && heading == "" && isPictureFile(target) {
		p.picture(label, escapePath(target), "", true, b)
		return end + 2
	}
	if note, ok := p.withinSet(target, heading); ok {
		if !hasAlias || strings.TrimSpace(alias) == "" {
			label = p.chapterLabel(note, target, heading)
		}
		b.add(span{kind: spanWiki, text: label, note: note, anchor: heading})
		return end + 2
	}
	out := span{kind: spanWiki, text: label, broken: true}
	if target == "" && heading != "" {
		out.href, out.broken = "#"+slug(heading), false
	} else if p.opts.Resolve != nil {
		if href, ok := p.opts.Resolve(target, heading); ok {
			out.href, out.broken = p.rebasedLink(href, exportedNote(href, target)), false
		}
	}
	if !out.broken && p.opts.PlainLinks && target != "" {
		out = span{kind: spanText, text: label}
	}
	b.add(out)
	return end + 2
}

func (p *parser) withinSet(target, heading string) (string, bool) {
	if p.opts.Within == nil {
		return "", false
	}
	if target == "" {
		return p.source, heading != "" && p.source != ""
	}
	return p.opts.Within(p.source, target)
}

func (p *parser) footnoteRef(rest string, b *spanBuilder) int {
	end := strings.IndexByte(rest, ']')
	if end < 3 {
		return 0
	}
	id := rest[2:end]
	key := footnoteKey(p.source, id)
	if _, defined := p.noteLines[key]; !defined || strings.ContainsAny(id, " \n") {
		return 0
	}
	b.add(span{kind: spanFootnote, text: id, number: p.noteNumber(key)})
	return end + 1
}

func matchingBracket(s string, open, close byte) int {
	depth := 0
	for j := 0; j < len(s); j++ {
		switch s[j] {
		case '\\':
			j++
		case '`':
			j = skipCode(s, j) - 1
		case open:
			depth++
		case close:
			depth--
			if depth == 0 {
				return j
			}
		}
	}
	return -1
}

func splitDestination(dest string) (href, title string) {
	dest = strings.TrimSpace(dest)
	if strings.HasPrefix(dest, "<") {
		if end := strings.IndexByte(dest, '>'); end > 0 {
			return dest[1:end], unquoteTitle(dest[end+1:])
		}
	}
	if cut := strings.IndexAny(dest, " \t\n"); cut > 0 {
		return dest[:cut], unquoteTitle(dest[cut:])
	}
	return dest, ""
}

func unquoteTitle(s string) string {
	s = strings.TrimSpace(s)
	if len(s) >= 2 && (s[0] == '"' && s[len(s)-1] == '"' || s[0] == '\'' && s[len(s)-1] == '\'' || s[0] == '(' && s[len(s)-1] == ')') {
		return s[1 : len(s)-1]
	}
	return ""
}

func (p *parser) link(rest string, image bool, b *spanBuilder) int {
	labelEnd := matchingBracket(rest, '[', ']')
	if labelEnd < 0 || labelEnd+1 >= len(rest) || rest[labelEnd+1] != '(' {
		return 0
	}
	destEnd := matchingBracket(rest[labelEnd+1:], '(', ')')
	if destEnd < 0 {
		return 0
	}
	href, title := splitDestination(rest[labelEnd+2 : labelEnd+1+destEnd])
	label := rest[1:labelEnd]
	consumed := labelEnd + 1 + destEnd + 1
	if image {
		p.picture(plainText(p.inline(label)), href, title, false, b)
		return consumed + 1
	}
	if note, anchor, ok := p.linkedNote(href); ok {
		b.add(span{kind: spanLink, note: note, anchor: anchor, title: title, children: p.inline(label)})
		return consumed
	}
	local, missing := p.localHref(href)
	if !missing {
		local = p.rebasedLink(local, local != href)
	}
	b.add(span{kind: spanLink, href: local, title: title, children: p.inline(label), broken: missing})
	return consumed
}

func (p *parser) picture(alt, href, title string, wiki bool, b *spanBuilder) {
	if p.opts.Locate != nil {
		href = p.opts.Locate(href, wiki)
	}
	refused := p.opts.Picture != nil && urlScheme(href) == "" && !strings.HasPrefix(href, "#") && !p.opts.Picture(href)
	if p.opts.WebPicture != nil && safeurl.Remote(href) {
		p.opts.WebPicture()
	}
	b.add(span{kind: spanImage, text: alt, href: p.rebased(href, true), title: title, broken: refused})
}

func (p *parser) linkedNote(href string) (note, anchor string, ok bool) {
	if p.opts.WithinFile == nil || !isRelativeFile(href) {
		return "", "", false
	}
	file, anchor, _ := strings.Cut(href, "#")
	lower := strings.ToLower(file)
	if !strings.HasSuffix(lower, ".md") && !strings.HasSuffix(lower, ".markdown") {
		return "", "", false
	}
	if decoded, err := url.PathUnescape(file); err == nil {
		file = decoded
	}
	note, ok = p.opts.WithinFile(file)
	return note, anchor, ok
}

func (p *parser) localHref(href string) (local string, missing bool) {
	if p.opts.LinkExt == "md" || urlScheme(href) != "" || strings.HasPrefix(href, "#") || strings.HasPrefix(href, "//") {
		return href, false
	}
	file, fragment, hasFragment := strings.Cut(href, "#")
	lower := strings.ToLower(file)
	for _, ext := range []string{".md", ".markdown"} {
		if strings.HasSuffix(lower, ext) {
			if p.opts.Missing != nil && p.opts.Missing(file) {
				return href, true
			}
			file = file[:len(file)-len(ext)] + ".html"
		}
	}
	if hasFragment {
		return file + "#" + fragment, false
	}
	return file, false
}

func exportedNote(href, target string) bool {
	file, _, _ := strings.Cut(href, "#")
	return strings.HasSuffix(file, ".html") && !strings.HasSuffix(strings.ToLower(target), ".html")
}

func (p *parser) rebasedLink(href string, note bool) string {
	if note && p.opts.NotesBeside {
		return href
	}
	return p.rebased(href, false)
}

func (p *parser) rebased(href string, image bool) string {
	if p.opts.Rebase == nil || !isRelativeFile(href) {
		return href
	}
	return p.opts.Rebase(href, image)
}

func isPictureFile(name string) bool {
	switch strings.ToLower(path.Ext(name)) {
	case ".png", ".jpg", ".jpeg", ".gif":
		return true
	}
	return false
}

func isRelativeFile(href string) bool {
	return href != "" && urlScheme(href) == "" && !strings.HasPrefix(href, "#") && !strings.HasPrefix(href, "/") && !strings.HasPrefix(href, "?")
}

func plainText(spans []span) string {
	var b strings.Builder
	writePlain(&b, spans)
	return b.String()
}

func writePlain(b *strings.Builder, spans []span) {
	for _, s := range spans {
		switch s.kind {
		case spanBreak:
			b.WriteByte(' ')
		case spanFootnote:
		case spanEntity:
			b.WriteString(unescapeEntity(s.text))
		case spanMath:
			b.WriteString(mathSource(s))
		default:
			b.WriteString(s.text)
			writePlain(b, s.children)
		}
	}
}

var orderingPrefix = regexp.MustCompile(`^\d+[\s._-]+`)

func (p *parser) chapterLabel(note, target, heading string) string {
	if heading != "" {
		return heading
	}
	if title := p.opts.NoteTitles[note]; title != "" {
		return title
	}
	if stripped := orderingPrefix.ReplaceAllString(target, ""); stripped != "" {
		return stripped
	}
	return target
}
