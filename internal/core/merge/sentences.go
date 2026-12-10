package merge

import (
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"mdoffice/internal/core/gitstate"
)

func Sentences(line string) []string {
	var out []string
	start := 0
	for i := 0; i < len(line); {
		r, size := utf8.DecodeRuneInString(line[i:])
		if !strings.ContainsRune(".!?", r) {
			i += size
			continue
		}
		end := skipWhile(line, i, func(r rune) bool { return strings.ContainsRune(".!?", r) })
		marks := line[i:end]
		end = skipWhile(line, end, func(r rune) bool { return strings.ContainsRune(closers, r) })
		if endsSentence(line, i, marks, end) {
			out = append(out, line[start:end])
			start = end
		}
		i = end
	}
	return append(out, line[start:])
}

const (
	closers = `"')]}”’»`
	openers = `"'([{“‘«`
)

func skipWhile(s string, i int, keep func(rune) bool) int {
	for i < len(s) {
		r, size := utf8.DecodeRuneInString(s[i:])
		if !keep(r) {
			break
		}
		i += size
	}
	return i
}

func endsSentence(line string, at int, marks string, end int) bool {
	if strings.Contains(marks, "..") {
		return false
	}
	next := skipWhile(line, end, unicode.IsSpace)
	if next == end || next == len(line) {
		return false
	}
	next = skipWhile(line, next, func(r rune) bool { return strings.ContainsRune(openers, r) })
	if r, _ := utf8.DecodeRuneInString(line[next:]); !unicode.IsUpper(r) {
		return false
	}
	return marks != "." || !abbreviation(wordBefore(line, at))
}

func wordBefore(line string, at int) string {
	start := at
	for start > 0 {
		r, size := utf8.DecodeLastRuneInString(line[:start])
		if !unicode.IsLetter(r) {
			break
		}
		start -= size
	}
	return line[start:at]
}

func abbreviation(word string) bool {
	n := utf8.RuneCountInString(word)
	if n == 1 {
		return true
	}
	first, _ := utf8.DecodeRuneInString(word)
	return n > 0 && n <= 4 && unicode.IsUpper(first)
}

func refine(base, mine, theirs []string) ([]string, bool) {
	if len(base) != len(mine) || len(base) != len(theirs) {
		return nil, false
	}
	out := make([]string, len(base))
	for i := range base {
		r := three(Sentences(base[i]), Sentences(mine[i]), Sentences(theirs[i]), nil)
		if r.Conflicts > 0 {
			return nil, false
		}
		out[i] = strings.Join(r.Mine, "")
	}
	return out, true
}

func Both(old, cur []string, prose bool) []string {
	if prose && len(old) == 1 && len(cur) == 1 && Prose(old[0]) && Prose(cur[0]) && (len(Sentences(old[0])) > 1 || len(Sentences(cur[0])) > 1) {
		return []string{bothLine(old[0], cur[0])}
	}
	return slices.Concat(cur, old)
}

func bothLine(old, cur string) string {
	a, b := Sentences(old), Sentences(cur)
	var out strings.Builder
	add := func(parts []string) {
		for _, p := range parts {
			s := out.String()
			if s != "" && p != "" && !strings.HasSuffix(s, " ") && !startsWithSpace(p) {
				out.WriteString(" ")
			}
			out.WriteString(p)
		}
	}
	at := 0
	for _, h := range gitstate.DiffLines(a, b) {
		add(b[at:h.NewStart])
		add(a[h.OldStart : h.OldStart+h.OldCount])
		add(b[h.NewStart : h.NewStart+h.NewCount])
		at = h.NewStart + h.NewCount
	}
	add(b[at:])
	return out.String()
}

func startsWithSpace(s string) bool {
	r, _ := utf8.DecodeRuneInString(s)
	return unicode.IsSpace(r)
}
