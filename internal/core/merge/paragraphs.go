package merge

import (
	"slices"
	"strings"
)

func sharedParagraphs(base, mine, theirs []string) int {
	ours, their := changes(base, mine, true, false), changes(base, theirs, false, false)
	ours, their = slices.DeleteFunc(ours, func(c change) bool { return slices.ContainsFunc(their, c.same) }),
		slices.DeleteFunc(their, func(c change) bool { return slices.ContainsFunc(ours, c.same) })
	n := 0
	for _, p := range paragraphs(base) {
		if slices.ContainsFunc(ours, p.touchedBy) && slices.ContainsFunc(their, p.touchedBy) {
			n++
		}
	}
	return n
}

func (c change) same(o change) bool {
	return c.start == o.start && c.end == o.end && slices.Equal(c.lines, o.lines)
}

type paragraph struct{ start, end int }

func (p paragraph) touchedBy(c change) bool {
	return c.start <= p.end && c.end >= p.start
}

func paragraphs(lines []string) []paragraph {
	var out []paragraph
	for i := 0; i < len(lines); {
		if strings.TrimSpace(lines[i]) == "" {
			i++
			continue
		}
		start := i
		for i < len(lines) && strings.TrimSpace(lines[i]) != "" {
			i++
		}
		out = append(out, paragraph{start, i})
	}
	if len(out) == 0 {
		out = append(out, paragraph{0, len(lines)})
	}
	return out
}
