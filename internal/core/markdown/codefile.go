package markdown

import (
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/alecthomas/chroma/v2"
)

const (
	maxCodeFileLines = 1_000_000
	maxCodeWindow    = 4096
	codeLookback     = 20000
	restartSearch    = 500
	codeWindow       = 10
	refineSpan       = 400
)

type codeFile struct {
	lang  string
	lx    chroma.Lexer
	hints []string

	spans [][]Span
	start []bool
	reach []int
	rough []bool

	clean int
	valid int
	stale int

	lexed int
	win   []string
}

func newCodeFile(lang string) *codeFile {
	f := &codeFile{lang: lang}
	if lang != LanguageText {
		f.lx = lexerFor(lang)
		f.hints = hintsFor(strings.ToLower(lang))
	}
	return f
}

func (f *codeFile) reset() {
	f.spans, f.start, f.reach, f.rough = f.spans[:0], f.start[:0], f.reach[:0], f.rough[:0]
	f.clean, f.valid, f.stale = 0, 0, 0
}

func (f *codeFile) info() Info {
	if f.lang == LanguageText {
		return Info{Block: BlockParagraph}
	}
	return Info{Block: BlockCode}
}

func (f *codeFile) state() State { return State{mode: ModeCode, lang: f.lang} }

func (f *codeFile) invalidate(first, oldLast, newLast int) {
	known := len(f.spans)
	first = max(first, 0)
	if first >= known {
		f.clean = min(f.clean, known, f.segmentReaching(known-1))
		return
	}
	oldLast = min(max(oldLast, first-1), known-1)
	newLast = max(newLast, first-1)
	shift := newLast - oldLast
	pending := f.clean < f.valid

	segStart := f.segmentReaching(first)

	count := newLast - first + 1
	f.spans = slices.Replace(f.spans, first, oldLast+1, make([][]Span, count)...)
	f.start = slices.Replace(f.start, first, oldLast+1, make([]bool, count)...)
	f.reach = slices.Replace(f.reach, first, oldLast+1, make([]int, count)...)
	f.rough = slices.Replace(f.rough, first, oldLast+1, make([]bool, count)...)

	stale := newLast + 1
	if pending && f.stale > oldLast {
		stale = max(stale, f.stale+shift)
	}
	if f.valid > oldLast {
		f.valid += shift
	} else {
		f.valid = min(f.valid, first)
	}
	f.stale = stale
	f.clean = min(f.clean, segStart)
}

func (f *codeFile) segmentReaching(line int) int {
	s := min(line, f.clean, len(f.start)-1)
	for s > 0 && !f.start[s] {
		s--
	}
	for s > 0 {
		p := s - 1
		for p > 0 && !f.start[p] {
			p--
		}
		if p+f.reach[p] < line {
			break
		}
		s = p
	}
	return max(s, 0)
}

func (f *codeFile) prepare(src Source, last int) {
	n := src.Len()
	if len(f.spans) > n {
		f.spans, f.start, f.reach, f.rough = f.spans[:n], f.start[:n], f.reach[:n], f.rough[:n]
		f.clean, f.valid = min(f.clean, n), min(f.valid, n)
	}
	last = min(last, n-1)
	if skip := last - codeLookback; skip > f.clean {
		skip = restartPoint(src, skip, f.clean)
		for i := f.clean; i < skip; i++ {
			f.put(i, plainCode(src.Line(i)), true, true)
		}
		f.clean = skip
		if skip >= f.valid {
			f.valid = skip
		}
		f.stale = max(f.stale, skip+1)
	}
	for f.clean <= last {
		a := f.clean
		rows, reach := f.segment(src, a, n)
		for j, row := range rows {
			f.put(a+j, row, j == 0, false)
		}
		f.reach[a] = reach - a
		b := a + len(rows)
		f.clean = b
		switch {
		case b >= f.valid:
			f.valid = b
		case b >= f.stale && f.start[b]:
			f.clean = f.valid
		default:
			f.stale = max(f.stale, b+1)
		}
	}
}

func (f *codeFile) put(i int, row []Span, start, rough bool) {
	if i == len(f.spans) {
		f.spans = append(f.spans, row)
		f.start = append(f.start, start)
		f.reach = append(f.reach, 0)
		f.rough = append(f.rough, rough)
		return
	}
	f.spans[i], f.start[i], f.reach[i], f.rough[i] = row, start, 0, rough
}

func (f *codeFile) line(src Source, i int) []Span {
	if f.rough[i] {
		f.refine(src, i)
	}
	return f.spans[i]
}

func restartPoint(src Source, at, floor int) int {
	lo := max(floor, at-restartSearch, 0)
	for _, after := range []func(prev string) bool{
		func(prev string) bool { return strings.TrimSpace(prev) == "" },
		func(prev string) bool {
			switch strings.TrimRight(prev, " \t") {
			case "}", "};", ")", "end", "fi", "done", "esac", "]":
				return true
			}
			return false
		},
	} {
		for i := at; i > lo; i-- {
			l := src.Line(i)
			if l != "" && l[0] != ' ' && l[0] != '\t' && after(src.Line(i-1)) {
				return i
			}
		}
	}
	return at
}

func (f *codeFile) refine(src Source, from int) {
	n := src.Len()
	start := from
	for start > 0 && from-start < restartSearch && f.rough[start-1] {
		start--
	}
	from = restartPoint(src, from, start-1)
	for a := from; a < min(f.clean, from+refineSpan) && f.rough[a]; {
		rows, reach := f.segment(src, a, n)
		k := 0
		for k < len(rows) && a+k < f.clean && f.rough[a+k] {
			f.put(a+k, rows[k], k == 0, false)
			k++
		}
		f.reach[a] = reach - a
		a += k
	}
}

func (f *codeFile) highlighted(src Source) bool {
	return f.lx != nil && src.Len() <= maxCodeFileLines
}

func codeLineOK(l string) bool {
	return len(l) <= maxCodeLine && utf8.ValidString(l) && !strings.ContainsAny(l, "\r\n")
}

func (f *codeFile) segment(src Source, a, n int) ([][]Span, int) {
	first := src.Line(a)
	if !f.highlighted(src) || !codeLineOK(first) {
		return [][]Span{plainCode(first)}, a
	}
	w := codeWindow
	for {
		end := min(a+w, n)
		win := f.win[:0]
		total := 0
		broken, overflow := false, false
		for i := a; i < end; i++ {
			l := src.Line(i)
			if !codeLineOK(l) {
				broken = true
				break
			}
			if total += len(l) + 1; total > maxCodeBlock {
				overflow = true
				break
			}
			win = append(win, l)
		}
		f.win = win
		atEnd := end == n || broken || overflow || w >= maxCodeWindow
		var sb strings.Builder
		sb.Grow(total)
		for _, l := range win {
			sb.WriteString(l)
			sb.WriteByte('\n')
		}
		f.lexed += len(win)
		seg := lexSegmentWith(f.lx, win, sb.String(), atEnd, true, f.hints)
		clear(f.win)
		if seg.grow == 0 {
			return seg.lines, a + len(win) - 1
		}
		w = min(max(seg.grow, 2*w), maxCodeWindow)
	}
}
