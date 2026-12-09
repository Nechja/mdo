package merge

import (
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
		next := i + size
		if strings.ContainsRune(".!?", r) && next < len(line) {
			if after, _ := utf8.DecodeRuneInString(line[next:]); unicode.IsSpace(after) {
				out = append(out, line[start:next])
				start = next
			}
		}
		i = next
	}
	return append(out, line[start:])
}

func refine(base, mine, theirs []string) ([]string, bool) {
	if len(base) != len(mine) || len(base) != len(theirs) {
		return nil, false
	}
	out := make([]string, len(base))
	for i := range base {
		r := three(Sentences(base[i]), Sentences(mine[i]), Sentences(theirs[i]), false)
		if r.Conflicts > 0 {
			return nil, false
		}
		out[i] = strings.Join(r.Mine, "")
	}
	return out, true
}

func Both(old, cur []string) []string {
	if len(old) != len(cur) {
		return append(append([]string{}, old...), cur...)
	}
	var out []string
	for i := range old {
		if len(Sentences(old[i])) == 1 && len(Sentences(cur[i])) == 1 {
			out = append(out, old[i], cur[i])
			continue
		}
		out = append(out, bothLine(old[i], cur[i]))
	}
	return out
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
