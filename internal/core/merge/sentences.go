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
