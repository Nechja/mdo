package gitstate

import "strconv"

const hunkContext = 3

func unifiedRange(start, count int) string {
	switch count {
	case 0:
		return strconv.Itoa(start) + ",0"
	case 1:
		return strconv.Itoa(start + 1)
	}
	return strconv.Itoa(start+1) + "," + strconv.Itoa(count)
}

func groupHunks(hunks []Hunk) [][]Hunk {
	var out [][]Hunk
	for i, h := range hunks {
		if i > 0 {
			last := out[len(out)-1]
			prev := last[len(last)-1]
			if h.OldStart-(prev.OldStart+prev.OldCount) <= 2*hunkContext {
				out[len(out)-1] = append(last, h)
				continue
			}
		}
		out = append(out, []Hunk{h})
	}
	return out
}

func UnifiedDiff(oldName, newName string, old, cur []string) (lines []string, words map[int][]Span) {
	words = map[int][]Span{}
	lines = append(lines, "--- a/"+oldName, "+++ b/"+newName)
	for _, g := range groupHunks(DiffLines(old, cur)) {
		first, last := g[0], g[len(g)-1]
		lead := min(first.OldStart, hunkContext)
		oldEnd := min(last.OldStart+last.OldCount+hunkContext, len(old))
		trail := oldEnd - (last.OldStart + last.OldCount)
		os, ns := first.OldStart-lead, first.NewStart-lead
		ne := last.NewStart + last.NewCount + trail
		lines = append(lines, "@@ -"+unifiedRange(os, oldEnd-os)+" +"+unifiedRange(ns, ne-ns)+" @@")
		bi := ns
		for _, h := range g {
			for ; bi < h.NewStart; bi++ {
				lines = append(lines, " "+cur[bi])
			}
			removed := len(lines)
			for i := range h.OldCount {
				lines = append(lines, "-"+old[h.OldStart+i])
			}
			added := len(lines)
			for i := range h.NewCount {
				lines = append(lines, "+"+cur[h.NewStart+i])
			}
			for i := 0; i < min(h.OldCount, h.NewCount); i++ {
				o, c := old[h.OldStart+i], cur[h.NewStart+i]
				if len(o)+len(c) > 4000 {
					continue
				}
				ow, cw := WordDiff(o, c)
				words[removed+i], words[added+i] = shift(ow), shift(cw)
			}
			bi = h.NewStart + h.NewCount
		}
		for ; bi < ne; bi++ {
			lines = append(lines, " "+cur[bi])
		}
	}
	return lines, words
}

func shift(spans []Span) []Span {
	out := make([]Span, len(spans))
	for i, s := range spans {
		out[i] = Span{Start: s.Start + 1, End: s.End + 1}
	}
	return out
}
