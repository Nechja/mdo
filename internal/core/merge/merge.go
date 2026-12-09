package merge

import (
	"slices"

	"mdoffice/internal/core/gitstate"
)

type Result struct {
	Mine      []string
	Theirs    []string
	Conflicts int
}

type change struct {
	start, end int
	lines      []string
	mine       bool
}

func changes(base, side []string, mine bool) []change {
	var out []change
	for _, h := range gitstate.DiffLines(base, side) {
		out = append(out, change{start: h.OldStart, end: h.OldStart + h.OldCount, lines: side[h.NewStart : h.NewStart+h.NewCount], mine: mine})
	}
	return out
}

func Three(base, mine, theirs []string) Result {
	return three(base, mine, theirs, true)
}

func three(base, mine, theirs []string, sentences bool) Result {
	all := append(changes(base, mine, true), changes(base, theirs, false)...)
	slices.SortStableFunc(all, func(a, b change) int {
		if a.start != b.start {
			return a.start - b.start
		}
		return a.end - b.end
	})
	var r Result
	pos := 0
	for i := 0; i < len(all); {
		start, end := all[i].start, all[i].end
		j := i + 1
		for j < len(all) && (all[j].start < end || all[j].start == start) {
			end = max(end, all[j].end)
			j++
		}
		group := all[i:j]
		r.Mine = append(r.Mine, base[pos:start]...)
		r.Theirs = append(r.Theirs, base[pos:start]...)
		ours, ourOK := apply(base, start, end, group, true)
		their, theirOK := apply(base, start, end, group, false)
		switch {
		case !theirOK || slices.Equal(ours, their):
			r.Mine, r.Theirs = append(r.Mine, ours...), append(r.Theirs, ours...)
		case !ourOK:
			r.Mine, r.Theirs = append(r.Mine, their...), append(r.Theirs, their...)
		case sentences && refined(base[start:end], ours, their, &r):
		default:
			r.Mine, r.Theirs = append(r.Mine, ours...), append(r.Theirs, their...)
			r.Conflicts++
		}
		pos, i = end, j
	}
	r.Mine = append(r.Mine, base[pos:]...)
	r.Theirs = append(r.Theirs, base[pos:]...)
	return r
}

func apply(base []string, start, end int, group []change, mine bool) ([]string, bool) {
	var out []string
	pos, touched := start, false
	for _, c := range group {
		if c.mine != mine {
			continue
		}
		touched = true
		out = append(out, base[pos:c.start]...)
		out = append(out, c.lines...)
		pos = c.end
	}
	return append(out, base[pos:end]...), touched
}

func refined(base, ours, theirs []string, r *Result) bool {
	lines, ok := refine(base, ours, theirs)
	if ok {
		r.Mine, r.Theirs = append(r.Mine, lines...), append(r.Theirs, lines...)
	}
	return ok
}
