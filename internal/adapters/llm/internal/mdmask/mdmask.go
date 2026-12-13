package mdmask

import (
	"regexp"
	"strings"
)

var (
	reHeading = regexp.MustCompile(`^#{1,6}(?:[ \t]+|$)`)
	reList    = regexp.MustCompile(`^[ \t]*(?:[-*+]|\d{1,9}[.)])(?:[ \t]+\[[ xX]\])?(?:[ \t]+|$)`)
	reRefDef  = regexp.MustCompile(`^[ \t]{0,3}\[([^\]]+)\]:(?:[ \t]|$)`)
	reCallout = regexp.MustCompile(`^\[![A-Za-z]+\][+-]?[ \t]*`)
	reTag     = regexp.MustCompile(`^<(?:/?[A-Za-z][^<>]*|[A-Za-z][A-Za-z0-9+.-]*:[^<>\s]*|[^<>\s@]+@[^<>\s]+)>`)

	reGlobal = regexp.MustCompile(`(?s)<!--.*?-->|%%.*?%%` +
		`|(?:https?://|ftp://|file://|mailto:|www\.)[^\s<>]+` +
		`|[\w.+-]+@[\w-]+(?:\.[\w-]+)+` +
		`|(?:^|[\s(])#[\pL\d_/-]+`)
)

type line struct{ start, end int }

func Mask(text string) []bool {
	m := make([]bool, len(text))
	lines := splitLines(text)
	fill := func(a, b int) {
		for ; a < b && a < len(m); a++ {
			m[a] = true
		}
	}
	whole := func(l line) { fill(l.start, l.end+1) }
	i := maskFrontmatter(text, lines, fill)

	var (
		fence     string
		inMath    bool
		inList    bool
		inTable   bool
		prevBlank = true
		prevCode  bool
	)
	for ; i < len(lines); i++ {
		l := lines[i]
		body := skipQuote(text, l, m)
		content := text[body:l.end]
		trimmed := strings.TrimSpace(content)
		indent := indentWidth(content)

		if fence != "" {
			whole(l)
			if indent < 4 && closesFence(trimmed, fence) {
				fence = ""
			}
			continue
		}
		if inMath {
			whole(l)
			if strings.HasSuffix(trimmed, "$$") {
				inMath = false
			}
			continue
		}
		if f := fenceOpen(trimmed); f != "" && indent < 4 {
			fence = f
			whole(l)
			prevBlank, prevCode = false, false
			continue
		}
		if strings.HasPrefix(trimmed, "$$") {
			whole(l)
			inMath = len(trimmed) == 2 || !strings.HasSuffix(trimmed, "$$")
			prevBlank = false
			continue
		}
		if trimmed == "" {
			prevBlank, inTable = true, false
			continue
		}
		if indent >= 4 && !inList && (prevBlank || prevCode) {
			whole(l)
			prevCode = true
			continue
		}
		prevBlank, prevCode = false, false

		if isRule(trimmed) {
			whole(l)
			if i > 0 {
				fill(lines[i-1].end, lines[i-1].end+1)
			}
			inTable = false
			continue
		}
		if isTableRow(text, lines, i, trimmed, inTable) {
			whole(l)
			inTable = true
			continue
		}
		inTable = false

		if loc := reHeading.FindStringIndex(content); loc != nil && indent < 4 {
			maskHeading(text, body, l.end, loc[1], m, fill)
			inList = false
			continue
		}
		if loc := reList.FindStringIndex(content); loc != nil {
			fill(body, body+loc[1])
			inList = true
			inline(text, body+loc[1], l.end, m)
			continue
		}
		if indent < 2 {
			inList = false
		}
		if loc := reRefDef.FindStringSubmatchIndex(content); loc != nil {
			if strings.HasPrefix(content[loc[2]:loc[3]], "^") {
				fill(body, body+loc[1])
				inline(text, body+loc[1], l.end, m)
			} else {
				whole(l)
			}
			continue
		}
		inline(text, body, l.end, m)
	}

	maskGlobalMatches(text, fill)
	return m
}

func splitLines(text string) []line {
	var lines []line
	for pos := 0; pos <= len(text); {
		nl := strings.IndexByte(text[pos:], '\n')
		if nl < 0 {
			if pos < len(text) {
				lines = append(lines, line{pos, len(text)})
			}
			break
		}
		lines = append(lines, line{pos, pos + nl})
		pos += nl + 1
	}
	return lines
}

func maskFrontmatter(text string, lines []line, fill func(int, int)) int {
	if len(lines) == 0 || strings.TrimRight(text[:lines[0].end], " \t\r") != "---" {
		return 0
	}
	for j := 1; j < len(lines); j++ {
		if s := strings.TrimRight(text[lines[j].start:lines[j].end], " \t\r"); s == "---" || s == "..." {
			fill(0, lines[j].end+1)
			return j + 1
		}
	}
	return 0
}

func isTableRow(text string, lines []line, i int, trimmed string, inTable bool) bool {
	if !strings.Contains(trimmed, "|") {
		return false
	}
	if inTable || strings.HasPrefix(trimmed, "|") || isDelimRow(trimmed) {
		return true
	}
	return i+1 < len(lines) && isDelimRow(strings.TrimSpace(text[lines[i+1].start:lines[i+1].end]))
}

func maskHeading(text string, body, lineEnd, markerLen int, m []bool, fill func(int, int)) {
	fill(body, body+markerLen)
	end := lineEnd
	for end > body && (text[end-1] == ' ' || text[end-1] == '\t' || text[end-1] == '\r') {
		end--
	}
	closing := end
	for closing > body && text[closing-1] == '#' {
		closing--
	}
	if closing < end && closing > body && (text[closing-1] == ' ' || text[closing-1] == '\t') {
		fill(closing, end)
	}
	fill(lineEnd, lineEnd+1)
	inline(text, body+markerLen, lineEnd, m)
}

func maskGlobalMatches(text string, fill func(int, int)) {
	for _, loc := range reGlobal.FindAllStringIndex(text, -1) {
		end := loc[1]
		for end > loc[0] && strings.IndexByte(".,;:!?)\"'", text[end-1]) >= 0 {
			end--
		}
		fill(loc[0], end)
	}
}

func skipQuote(text string, l line, m []bool) int {
	p := l.start
	quoted := false
	for {
		q := p
		for q < l.end && q-p < 3 && text[q] == ' ' {
			q++
		}
		if q >= l.end || text[q] != '>' {
			break
		}
		quoted = true
		q++
		if q < l.end && text[q] == ' ' {
			q++
		}
		for k := p; k < q; k++ {
			m[k] = true
		}
		p = q
	}
	if quoted {
		if loc := reCallout.FindStringIndex(text[p:l.end]); loc != nil {
			for k := p; k < p+loc[1]; k++ {
				m[k] = true
			}
			p += loc[1]
		}
	}
	return p
}

func indentWidth(s string) int {
	n := 0
	for i := 0; i < len(s); i++ {
		switch s[i] {
		case ' ':
			n++
		case '\t':
			n += 4
		default:
			return n
		}
	}
	return n
}

func fenceOpen(trimmed string) string {
	if len(trimmed) < 3 || (trimmed[0] != '`' && trimmed[0] != '~') {
		return ""
	}
	n := 0
	for n < len(trimmed) && trimmed[n] == trimmed[0] {
		n++
	}
	if n < 3 {
		return ""
	}

	if trimmed[0] == '`' && strings.IndexByte(trimmed[n:], '`') >= 0 {
		return ""
	}
	return trimmed[:n]
}

func closesFence(trimmed, fence string) bool {
	if len(trimmed) < len(fence) {
		return false
	}
	for i := 0; i < len(trimmed); i++ {
		if trimmed[i] != fence[0] {
			return false
		}
	}
	return true
}

func isRule(trimmed string) bool {
	var c byte
	n := 0
	for i := 0; i < len(trimmed); i++ {
		b := trimmed[i]
		if b == ' ' || b == '\t' {
			continue
		}
		if b != '-' && b != '*' && b != '_' && b != '=' {
			return false
		}
		if c != 0 && b != c {
			return false
		}
		c = b
		n++
	}
	if c == '=' {
		return n >= 1 && !strings.ContainsAny(trimmed, " \t")
	}
	return n >= 3
}

func isDelimRow(trimmed string) bool {
	if !strings.Contains(trimmed, "-") || !strings.Contains(trimmed, "|") {
		return false
	}
	return strings.Trim(trimmed, "|:- \t") == ""
}

func inline(text string, from, end int, m []bool) {
	fill := func(a, b int) {
		for ; a < b; a++ {
			m[a] = true
		}
	}
	for p := from; p < end; {
		switch c := text[p]; {
		case c == '\\' && p+1 < end && text[p+1] < 0x80:
			fill(p, p+2)
			p += 2
		case c == '`':
			p = maskBackticks(text, p, end, fill)
		case c == '$' && p+1 < end && text[p+1] != ' ' && text[p+1] != '$':
			p = maskInlineMath(text, p, end, fill)
		case c == '[':
			p = maskBracket(text, from, p, end, fill)
		case c == '<':
			if loc := reTag.FindStringIndex(text[p:end]); loc != nil {
				fill(p, p+loc[1])
				p += loc[1]
				continue
			}
			p++
		default:
			p++
		}
	}
}

func maskBackticks(text string, p, end int, fill func(int, int)) int {
	n := countRun(text, p, end, '`')
	for q := p + n; q < end; {
		if text[q] != '`' {
			q++
			continue
		}
		k := countRun(text, q, end, '`')
		if k == n {
			fill(p, q+n)
			return q + n
		}
		q += k
	}
	return p + n
}

func countRun(text string, p, end int, ch byte) int {
	n := 0
	for p+n < end && text[p+n] == ch {
		n++
	}
	return n
}

func maskInlineMath(text string, p, end int, fill func(int, int)) int {
	for q := p + 2; q < end; q++ {
		if text[q] != '$' || text[q-1] == ' ' || text[q-1] == '\\' {
			continue
		}
		if q+1 < end && text[q+1] >= '0' && text[q+1] <= '9' {
			continue
		}
		fill(p, q+1)
		return q + 1
	}
	return p + 1
}

func maskBracket(text string, from, p, end int, fill func(int, int)) int {
	image := p > from && text[p-1] == '!'
	start := p
	if image {
		start = p - 1
	}
	if p+1 < end && text[p+1] == '[' {
		if j := strings.Index(text[p+2:end], "]]"); j >= 0 {
			fill(start, p+2+j+2)
			return p + 2 + j + 2
		}
	}
	closeAt := matching(text, p, end, '[', ']')
	if closeAt < 0 {
		return p + 1
	}
	if p+1 < end && text[p+1] == '^' {
		fill(p, closeAt+1)
		return closeAt + 1
	}
	if closeAt+1 < end && text[closeAt+1] == '(' {
		if pe := matching(text, closeAt+1, end, '(', ')'); pe >= 0 {
			if image {
				fill(start, pe+1)
				return pe + 1
			}
			fill(p, p+1)
			fill(closeAt, pe+1)
		}
		return p + 1
	}
	if closeAt+1 < end && text[closeAt+1] == '[' {
		if j := strings.IndexByte(text[closeAt+1:end], ']'); j >= 0 {
			fill(p, p+1)
			fill(closeAt, closeAt+1+j+1)
		}
	}
	return p + 1
}

func matching(text string, open, end int, o, c byte) int {
	depth := 0
	for q := open; q < end; q++ {
		switch text[q] {
		case '\\':
			q++
		case o:
			depth++
		case c:
			depth--
			if depth == 0 {
				return q
			}
		}
	}
	return -1
}
