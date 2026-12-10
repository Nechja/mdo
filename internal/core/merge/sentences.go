package merge

import (
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"mdoffice/internal/core/gitstate"
)

const (
	marks   = ".!?…"
	closers = `"')]}”’»«›`
	openers = `"'([{“‘«»‹¿¡`
	spaced  = "»›"
)

func Sentences(line string) []string {
	var out []string
	start := 0
	for i := 0; i < len(line); {
		r, size := utf8.DecodeRuneInString(line[i:])
		if !strings.ContainsRune(marks, r) {
			i += size
			continue
		}
		end := skipWhile(line, i, isMark)
		run := line[i:end]
		end = afterClosers(line, end)
		if endsSentence(line, i, run, end) {
			out = append(out, line[start:end])
			start = end
		}
		i = end
	}
	return append(out, line[start:])
}

func isMark(r rune) bool { return strings.ContainsRune(marks, r) }

func afterClosers(line string, at int) int {
	for {
		next := skipWhile(line, at, func(r rune) bool { return strings.ContainsRune(closers, r) })
		spaces := skipWhile(line, next, unicode.IsSpace)
		if r, size := utf8.DecodeRuneInString(line[spaces:]); spaces > next && strings.ContainsRune(spaced, r) && !wordStart(line[spaces+size:]) {
			next = spaces + size
		}
		if next == at {
			return at
		}
		at = next
	}
}

func wordStart(s string) bool {
	r, _ := utf8.DecodeRuneInString(s)
	return unicode.IsLetter(r) || unicode.IsDigit(r)
}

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

func endsSentence(line string, at int, run string, end int) bool {
	if strings.Contains(run, "..") {
		return false
	}
	next := skipWhile(line, end, unicode.IsSpace)
	if next == end || next == len(line) {
		return false
	}
	next = skipWhile(line, next, func(r rune) bool { return strings.ContainsRune(openers, r) || unicode.IsSpace(r) })
	if r, _ := utf8.DecodeRuneInString(line[next:]); !unicode.IsUpper(r) {
		return false
	}
	return run != "." || !abbreviation(line[:at])
}

func abbreviation(before string) bool {
	word := trailing(before, unicode.IsLetter)
	if word == "" {
		digits := trailing(before, unicode.IsDigit)
		return digits != "" && utf8.RuneCountInString(digits) <= 3
	}
	n := utf8.RuneCountInString(word)
	first, _ := utf8.DecodeRuneInString(word)
	switch {
	case n == 1, n <= 4 && unicode.IsUpper(first):
		return true
	case n <= 2 && initialBefore(strings.TrimSuffix(before, word)):
		return true
	}
	return slices.Contains(abbreviations, strings.ToLower(word))
}

func initialBefore(s string) bool {
	s = strings.TrimRightFunc(s, unicode.IsSpace)
	if !strings.HasSuffix(s, ".") {
		return false
	}
	word := trailing(strings.TrimSuffix(s, "."), unicode.IsLetter)
	return utf8.RuneCountInString(word) == 1
}

func trailing(s string, keep func(rune) bool) string {
	start := len(s)
	for start > 0 {
		r, size := utf8.DecodeLastRuneInString(s[:start])
		if !keep(r) {
			break
		}
		start -= size
	}
	return s[start:]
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
	if !prose || len(old) != len(cur) || !allProse(old) || !allProse(cur) || !slices.ContainsFunc(slices.Concat(old, cur), manySentences) {
		return slices.Concat(cur, old)
	}
	var out []string
	for i := range old {
		switch {
		case old[i] == cur[i]:
			out = append(out, cur[i])
		case manySentences(old[i]) || manySentences(cur[i]):
			out = append(out, bothLine(old[i], cur[i]))
		default:
			out = append(out, cur[i], old[i])
		}
	}
	return out
}

func manySentences(line string) bool { return len(Sentences(line)) > 1 }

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
