package gitstate

type Hunk struct {
	OldStart, OldCount int
	NewStart, NewCount int
}

func (h Hunk) Added() bool { return h.OldCount == 0 && h.NewCount > 0 }

func (h Hunk) Deleted() bool { return h.NewCount == 0 && h.OldCount > 0 }

func (h Hunk) Contains(newLine int) bool {
	if h.NewCount == 0 {
		return newLine == max(h.NewStart-1, 0) || newLine == h.NewStart
	}
	return newLine >= h.NewStart && newLine < h.NewStart+h.NewCount
}

const maxEditCost = 2000

func DiffLines(old, cur []string) []Hunk {
	prefix := 0
	for prefix < len(old) && prefix < len(cur) && old[prefix] == cur[prefix] {
		prefix++
	}
	suffix := 0
	for suffix < len(old)-prefix && suffix < len(cur)-prefix && old[len(old)-1-suffix] == cur[len(cur)-1-suffix] {
		suffix++
	}
	hunks := diffMiddle(old[prefix:len(old)-suffix], cur[prefix:len(cur)-suffix])
	for i := range hunks {
		hunks[i].OldStart += prefix
		hunks[i].NewStart += prefix
	}
	return hunks
}

func diffMiddle(old, cur []string) []Hunk {
	ids := map[string]int{}
	intern := func(lines []string) []int {
		out := make([]int, len(lines))
		for i, l := range lines {
			id, ok := ids[l]
			if !ok {
				id = len(ids)
				ids[l] = id
			}
			out[i] = id
		}
		return out
	}
	a, b := intern(old), intern(cur)
	return diffIDs(a, b)
}

func diffIDs(a, b []int) []Hunk {
	prefix := 0
	for prefix < len(a) && prefix < len(b) && a[prefix] == b[prefix] {
		prefix++
	}
	suffix := 0
	for suffix < len(a)-prefix && suffix < len(b)-prefix && a[len(a)-1-suffix] == b[len(b)-1-suffix] {
		suffix++
	}
	ma, mb := a[prefix:len(a)-suffix], b[prefix:len(b)-suffix]
	if len(ma) == 0 && len(mb) == 0 {
		return nil
	}
	if len(ma) == 0 || len(mb) == 0 {
		return []Hunk{{OldStart: prefix, OldCount: len(ma), NewStart: prefix, NewCount: len(mb)}}
	}
	same, ok := myers(ma, mb)
	if !ok {
		return []Hunk{{OldStart: prefix, OldCount: len(ma), NewStart: prefix, NewCount: len(mb)}}
	}
	return hunksFrom(same, len(ma), len(mb), prefix)
}

type match struct{ a, b int }

func myers(a, b []int) ([]match, bool) {
	n, m := len(a), len(b)
	limit := min(n+m, maxEditCost)
	offset := limit + 1
	v := make([]int, 2*limit+3)
	var trace [][]int32
	for d := 0; d <= limit; d++ {
		snapshot := make([]int32, 2*d+1)
		for k := -d; k <= d; k += 2 {
			var x int
			if k == -d || (k != d && v[offset+k-1] < v[offset+k+1]) {
				x = v[offset+k+1]
			} else {
				x = v[offset+k-1] + 1
			}
			y := x - k
			for x < n && y < m && a[x] == b[y] {
				x++
				y++
			}
			v[offset+k] = x
			if x >= n && y >= m {
				for j := -d; j <= d; j++ {
					snapshot[j+d] = int32(v[offset+j])
				}
				trace = append(trace, snapshot)
				return backtrack(trace, a, b), true
			}
		}
		for j := -d; j <= d; j++ {
			snapshot[j+d] = int32(v[offset+j])
		}
		trace = append(trace, snapshot)
	}
	return nil, false
}

func backtrack(trace [][]int32, a, b []int) []match {
	x, y := len(a), len(b)
	var out []match
	at := func(d, k int) int {
		if k < -d || k > d {
			return -1
		}
		return int(trace[d][k+d])
	}
	for d := len(trace) - 1; d > 0; d-- {
		k := x - y
		var prevK int
		if k == -d || (k != d && at(d-1, k-1) < at(d-1, k+1)) {
			prevK = k + 1
		} else {
			prevK = k - 1
		}
		prevX := at(d-1, prevK)
		prevY := prevX - prevK
		for x > prevX && y > prevY {
			x--
			y--
			out = append(out, match{x, y})
		}
		x, y = prevX, prevY
	}
	for x > 0 && y > 0 {
		x--
		y--
		out = append(out, match{x, y})
	}
	for i, j := 0, len(out)-1; i < j; i, j = i+1, j-1 {
		out[i], out[j] = out[j], out[i]
	}
	return out
}

func hunksFrom(same []match, n, m, base int) []Hunk {
	var out []Hunk
	ai, bi := 0, 0
	flush := func(toA, toB int) {
		if toA > ai || toB > bi {
			out = append(out, Hunk{OldStart: base + ai, OldCount: toA - ai, NewStart: base + bi, NewCount: toB - bi})
		}
	}
	for _, s := range same {
		flush(s.a, s.b)
		ai, bi = s.a+1, s.b+1
	}
	flush(n, m)
	return out
}

type LineMark int

const (
	NoMark LineMark = iota
	MarkAdded
	MarkModified
	MarkDeleted
)

func Marks(hunks []Hunk, lineCount int) []LineMark {
	if len(hunks) == 0 || lineCount <= 0 {
		return nil
	}
	marks := make([]LineMark, lineCount)
	for _, h := range hunks {
		switch {
		case h.Deleted():
			at := min(h.NewStart, lineCount-1)
			if marks[at] == NoMark {
				marks[at] = MarkDeleted
			}
		case h.Added():
			for i := h.NewStart; i < h.NewStart+h.NewCount && i < lineCount; i++ {
				marks[i] = MarkAdded
			}
		default:
			for i := h.NewStart; i < h.NewStart+h.NewCount && i < lineCount; i++ {
				marks[i] = MarkModified
			}
		}
	}
	return marks
}

func HunkAt(hunks []Hunk, line int) (int, bool) {
	for i, h := range hunks {
		if h.NewCount > 0 && line >= h.NewStart && line < h.NewStart+h.NewCount {
			return i, true
		}
	}
	for i, h := range hunks {
		if h.NewCount == 0 && h.Contains(line) {
			return i, true
		}
	}
	return -1, false
}

func NextHunk(hunks []Hunk, line int, forward bool) (int, bool) {
	if len(hunks) == 0 {
		return -1, false
	}
	if forward {
		for i, h := range hunks {
			if h.NewStart > line {
				return i, true
			}
		}
		return 0, true
	}
	for i := len(hunks) - 1; i >= 0; i-- {
		if end := hunks[i].NewStart + max(hunks[i].NewCount, 1) - 1; end < line {
			return i, true
		}
	}
	return len(hunks) - 1, true
}

func StageHunk(index, current []string, h Hunk) []string {
	out := make([]string, 0, len(index)-h.OldCount+h.NewCount)
	out = append(out, index[:h.OldStart]...)
	out = append(out, current[h.NewStart:h.NewStart+h.NewCount]...)
	return append(out, index[h.OldStart+h.OldCount:]...)
}

func OriginalLines(base []string, h Hunk) []string {
	return base[h.OldStart : h.OldStart+h.OldCount]
}
