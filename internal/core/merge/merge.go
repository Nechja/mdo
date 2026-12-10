package merge

import (
	"slices"

	"mdoffice/internal/core/gitstate"
)

type Result struct {
	Mine      []string
	Theirs    []string
	Conflicts int
	Shared    int
}

type change struct {
	start, end int
	lines      []string
	mine       bool
}

func changes(base, side []string, mine, items bool) []change {
	var out []change
	for _, h := range gitstate.DiffLines(base, side) {
		old, now := base[h.OldStart:h.OldStart+h.OldCount], side[h.NewStart:h.NewStart+h.NewCount]
		if !items || len(old) != len(now) || !allItems(old) || !allItems(now) {
			out = append(out, change{start: h.OldStart, end: h.OldStart + h.OldCount, lines: now, mine: mine})
			continue
		}
		for i := range old {
			if old[i] != now[i] {
				out = append(out, change{start: h.OldStart + i, end: h.OldStart + i + 1, lines: now[i : i+1], mine: mine})
			}
		}
	}
	return out
}

func Three(base, mine, theirs []string, prose bool) Result {
	var mask []bool
	if prose {
		mask = ProseLines(base)
	}
	r := three(base, mine, theirs, mask)
	r.Shared = sharedParagraphs(base, mine, theirs)
	return r
}

func three(base, mine, theirs []string, prose []bool) Result {
	items := prose != nil
	all := append(changes(base, mine, true, items), changes(base, theirs, false, items)...)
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
		case prose != nil && allTrue(prose[start:end]) && allProse(ours) && allProse(their) && refined(base[start:end], ours, their, &r):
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
