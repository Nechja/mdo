package llm

import (
	"strings"
	"unicode"
	"unicode/utf8"

	"mdoffice/internal/ports"
)

type span struct{ start, end int }

type locator struct {
	text    string
	mask    []bool
	claimed []span
	cursor  int
}

func (l *locator) free(s, e int) bool {
	for _, c := range l.claimed {
		if s < c.end && c.start < e {
			return false
		}
	}
	return true
}

func isWordRune(r rune) bool { return unicode.IsLetter(r) || unicode.IsDigit(r) }

func (l *locator) wholeWord(s, e int) bool {
	first, _ := utf8.DecodeRuneInString(l.text[s:])
	last, _ := utf8.DecodeLastRuneInString(l.text[:e])
	if isWordRune(first) && s > 0 {
		if r, _ := utf8.DecodeLastRuneInString(l.text[:s]); isWordRune(r) {
			return false
		}
	}
	if isWordRune(last) && e < len(l.text) {
		if r, _ := utf8.DecodeRuneInString(l.text[e:]); isWordRune(r) {
			return false
		}
	}
	return true
}

type finder func(text string, from int) (start, end int)

func exact(needle string) finder {
	return func(text string, from int) (int, int) {
		i := strings.Index(text[from:], needle)
		if i < 0 {
			return -1, -1
		}
		return from + i, from + i + len(needle)
	}
}

func loose(fields []string) finder {
	return func(text string, from int) (int, int) {
		for pos := from; ; {
			i := strings.Index(text[pos:], fields[0])
			if i < 0 {
				return -1, -1
			}
			s := pos + i
			if e, ok := matchLoose(text, s+len(fields[0]), fields[1:]); ok {
				return s, e
			}
			pos = s + 1
		}
	}
}

func matchLoose(text string, e int, rest []string) (int, bool) {
	for _, f := range rest {
		k := skipSpace(text, e)
		if k == e || !strings.HasPrefix(text[k:], f) {
			return 0, false
		}
		e = k + len(f)
	}
	return e, true
}

func skipSpace(text string, i int) int {
	for i < len(text) && (text[i] == ' ' || text[i] == '\n' || text[i] == '\t' || text[i] == '\r') {
		i++
	}
	return i
}

func (l *locator) search(find finder, from int) (int, int, bool) {
	for pos := from; pos <= len(l.text); {
		s, e := find(l.text, pos)
		if s < 0 {
			break
		}
		if l.free(s, e) && l.wholeWord(s, e) {
			return s, e, true
		}
		pos = s + 1
	}
	return 0, 0, false
}

func (l *locator) find(find finder) (int, int, bool) {
	if s, e, ok := l.search(find, l.cursor); ok {
		return s, e, true
	}
	return l.search(find, 0)
}

func (l *locator) touchesSyntax(s, e int, replacement string) bool {
	prose := false
	for i := s; i < e; {
		if !l.mask[i] {
			if c := l.text[i]; c != ' ' && c != '\n' && c != '\t' && c != '\r' {
				prose = true
			}
			i++
			continue
		}
		j := i
		for j < e && l.mask[j] {
			j++
		}
		if kept := strings.TrimSpace(l.text[i:j]); replacement != "" && kept != "" && !strings.Contains(replacement, kept) {
			return true
		}
		i = j
	}
	return !prose
}

func (l *locator) trim(s, e int, repl string) (int, int, string) {
	for s < e && l.mask[s] && repl != "" && l.text[s] == repl[0] {
		s, repl = s+1, repl[1:]
	}
	for s < e && l.mask[e-1] && repl != "" && l.text[e-1] == repl[len(repl)-1] {
		e, repl = e-1, repl[:len(repl)-1]
	}
	for s < e && isSpace(l.text[s]) && repl != "" && repl[0] == l.text[s] {
		s, repl = s+1, repl[1:]
	}
	for s < e && isSpace(l.text[e-1]) && repl != "" && repl[len(repl)-1] == l.text[e-1] {
		e, repl = e-1, repl[:len(repl)-1]
	}
	return s, e, repl
}

func isSpace(c byte) bool { return c == ' ' || c == '\n' || c == '\t' || c == '\r' }

func (l *locator) duplicates(s, e int, repl string) bool {
	orig := l.text[s:e]
	if added, found := strings.CutSuffix(repl, orig); found && strings.TrimSpace(added) != "" {
		before := strings.TrimRightFunc(l.text[:s], unicode.IsSpace)
		word := strings.TrimSpace(added)
		if !strings.HasSuffix(strings.ToLower(before), strings.ToLower(word)) {
			return false
		}
		r, _ := utf8.DecodeLastRuneInString(before[:len(before)-len(word)])
		return !isWordRune(r)
	}
	if added, found := strings.CutPrefix(repl, orig); found && strings.TrimSpace(added) != "" {
		after := strings.TrimLeftFunc(l.text[e:], unicode.IsSpace)
		word := strings.TrimSpace(added)
		if !strings.HasPrefix(strings.ToLower(after), strings.ToLower(word)) {
			return false
		}
		r, _ := utf8.DecodeRuneInString(after[len(word):])
		return !isWordRune(r)
	}
	return false
}

func (l *locator) locate(raws []rawIssue) []ports.GrammarIssue {
	var out []ports.GrammarIssue
	for _, raw := range raws {
		orig, repl := raw.original, raw.replacement
		s, e, ok := l.find(exact(orig))
		if !ok {

			if t := strings.TrimSpace(orig); t != "" && t != orig {
				if s, e, ok = l.find(exact(t)); ok {
					repl = strings.TrimSpace(repl)
				}
			}
		}
		if !ok {
			if fields := strings.Fields(orig); len(fields) > 1 {
				s, e, ok = l.find(loose(fields))
			}
		}
		if ok {
			s, e, repl = l.trim(s, e, repl)
		}
		if !ok || repl == l.text[s:e] || l.touchesSyntax(s, e, repl) || l.duplicates(s, e, repl) {
			continue
		}
		msg := strings.TrimSpace(raw.message)
		if msg == "" {
			msg = "Possible grammar issue"
		}
		l.claimed = append(l.claimed, span{s, e})
		l.cursor = e
		out = append(out, ports.GrammarIssue{Start: s, End: e, Message: msg, Replacement: repl})
	}
	return out
}
