package layout

import (
	"sort"
	"strings"
	"sync"
	"unicode"
	"unicode/utf8"

	"mdoffice/internal/core/buffer"
)

type Options struct {
	Width int

	TabWidth int

	Wrap bool

	HangingIndent bool
}

type Row struct {
	Start, End int

	Indent int

	Width int

	TabBase int
}

type Line struct {
	text string
	tab  int
	rows []Row
}

type Cell struct {
	Col, End int

	X int

	Width int

	Text string
}

type glyph struct {
	start, end, w int
	space, tab    bool
}

var glyphPool = sync.Pool{
	New: func() any {
		s := make([]glyph, 0, 128)
		return &s
	},
}

func New(text string, o Options) Line {
	if o.TabWidth < 1 {
		o.TabWidth = 4
	}
	l := Line{text: text, tab: o.TabWidth}
	if len(text) > LongLine {
		l.rows = chunkRows(text, o.Width, o.TabWidth)
		return l
	}
	if !o.Wrap {
		l.rows = []Row{{Start: 0, End: len(text), Width: buffer.LineWidth(text, o.TabWidth)}}
		return l
	}
	width := max(o.Width, 1)
	hang := 0
	if o.HangingIndent {
		hang = hangingIndent(text, o.TabWidth)

		if hang > width/2 {
			hang = 0
		}
	}

	gsp := glyphPool.Get().(*[]glyph)
	gs := (*gsp)[:0]
	defer func() {
		if cap(gs) <= 4096 {
			*gsp = gs[:0]
			glyphPool.Put(gsp)
		}
	}()
	buffer.EachCluster(text, func(start, end, w int) bool {
		r, _ := utf8.DecodeRuneInString(text[start:])
		gs = append(gs, glyph{start, end, w, unicode.IsSpace(r), r == '\t'})
		return true
	})

	indent := 0
	rowStart := 0
	x := 0

	brk, brkX := -1, 0
	for i := 0; i < len(gs); {
		g := gs[i]
		w := g.w
		if g.tab {
			w = buffer.TabWidthAt(indent+x, o.TabWidth)
		}

		if !g.space && x+w > width-indent && i > rowStart {
			at, rowW := i, x
			if brk > rowStart {
				at, rowW = brk, brkX
			}
			l.rows = append(l.rows, Row{Start: gs[rowStart].start, End: gs[at].start, Indent: indent, Width: rowW})
			rowStart, i, x, indent, brk = at, at, 0, hang, -1
			continue
		}
		x += w
		if i+1 < len(gs) {
			next := gs[i+1]

			if !next.space && (g.space || g.w > 1 || next.w > 1) {
				brk, brkX = i+1, x
			}
		}
		i++
	}
	start := 0
	if rowStart < len(gs) {
		start = gs[rowStart].start
	}
	l.rows = append(l.rows, Row{Start: start, End: len(text), Indent: indent, Width: x})
	return l
}

const (
	LongLine     = 64 << 10
	longRowBytes = 1024
)

func chunkRows(text string, width, tabWidth int) []Row {
	if width < 1 {
		width = longRowBytes
	}
	rows := make([]Row, 0, len(text)/width+1)
	lineX := 0
	for start := 0; start < len(text); {
		end, x := start, 0
		for end < len(text) && x < width {
			if run := plainRun(text, end, width-x); run > 0 {
				end, x = end+run, x+run
				continue
			}
			next, w := clusterAt(text, end)
			if text[end] == '\t' {
				w = buffer.TabWidthAt(lineX+x, tabWidth)
			}
			if x+w > width && end > start {
				break
			}
			end, x = next, x+w
		}
		rows = append(rows, Row{Start: start, End: end, Width: x, TabBase: lineX})
		lineX += x
		start = end
	}
	return rows
}

func plainRun(text string, at, most int) int {
	limit := min(len(text), at+most)
	j := at
	for j < limit && text[j]-' ' < 0x7f-' ' {
		j++
	}
	if j < len(text) && text[j] >= utf8.RuneSelf && j > at {
		j--
	}
	return j - at
}

func clusterAt(text string, at int) (end, width int) {
	end, width = at+1, 1
	buffer.EachCluster(text[at:], func(_, e, w int) bool {
		end, width = at+e, w
		return false
	})
	return end, width
}

func hangingIndent(text string, tabWidth int) int {
	i := 0
	skipBlank := func() {
		for i < len(text) && (text[i] == ' ' || text[i] == '\t') {
			i++
		}
	}
	skipBlank()
	for i < len(text) && text[i] == '>' {
		i++
		skipBlank()
	}
	j := i
	switch {
	case j < len(text) && strings.IndexByte("-*+", text[j]) >= 0:
		j++
	default:
		for j < len(text) && j-i < 9 && text[j] >= '0' && text[j] <= '9' {
			j++
		}
		if j > i && j < len(text) && (text[j] == '.' || text[j] == ')') {
			j++
		} else {
			j = i
		}
	}
	if j > i && j < len(text) && text[j] == ' ' {
		i = j
		skipBlank()
		if rest := text[i:]; len(rest) >= 4 && rest[0] == '[' && rest[2] == ']' && rest[3] == ' ' &&
			strings.IndexByte(" xX", rest[1]) >= 0 {
			i += 3
			skipBlank()
		}
	}
	return buffer.ColToCell(text, i, tabWidth)
}

func (l Line) RowCount() int { return len(l.rows) }

func (l Line) Rows() []Row { return l.rows }

func (l Line) Row(i int) Row { return l.rows[l.clampRow(i)] }

func (l Line) clampRow(i int) int { return min(max(i, 0), len(l.rows)-1) }

func (l Line) walk(r Row, fn func(start, end, x, w int) bool) {
	x := r.Indent
	buffer.EachCluster(l.text[r.Start:r.End], func(start, end, w int) bool {
		if l.text[r.Start+start] == '\t' {
			w = buffer.TabWidthAt(x+r.TabBase, l.tab)
		}
		ok := fn(r.Start+start, r.Start+end, x, w)
		x += w
		return ok
	})
}

func (l Line) Locate(col int) (row, x int) {
	col = min(max(col, 0), len(l.text))
	row = max(0, sort.Search(len(l.rows), func(i int) bool { return l.rows[i].Start > col })-1)
	r := l.rows[row]
	x = r.Indent
	l.walk(r, func(_, end, cx, w int) bool {
		if end > col {
			return false
		}
		x = cx + w
		return true
	})
	return row, x
}

func (l Line) Col(row, x int) int {
	row = l.clampRow(row)
	r := l.rows[row]
	col := l.RowEnd(row)
	l.walk(r, func(start, _, cx, w int) bool {
		if x < cx+w {
			col = min(start, col)
			return false
		}
		return true
	})
	return col
}

func (l Line) Caret(row, x int) (col int, trailing bool) {
	row = l.clampRow(row)
	r := l.rows[row]
	col = r.End
	l.walk(r, func(start, end, cx, w int) bool {
		if x >= cx+w {
			return true
		}
		col = start
		if w > 1 && x-cx >= (w+1)/2 {
			col = end
		}
		return false
	})
	if col < r.End || row == len(l.rows)-1 {
		return col, false
	}
	if end, ok := l.SoftEnd(row); ok {
		return end, true
	}
	return l.RowEnd(row), false
}

func (l Line) SoftEnd(row int) (col int, ok bool) {
	row = l.clampRow(row)
	r := l.rows[row]
	if row == len(l.rows)-1 || r.End == r.Start {
		return 0, false
	}
	last, _ := utf8.DecodeRuneInString(l.text[buffer.PrevCol(l.text[:r.End], r.End):])
	if unicode.IsSpace(last) {
		return 0, false
	}
	return r.End, true
}

func (l Line) RowStart(row int) int { return l.rows[l.clampRow(row)].Start }

func (l Line) RowEnd(row int) int {
	row = l.clampRow(row)
	r := l.rows[row]
	if row == len(l.rows)-1 {
		return r.End
	}
	return buffer.PrevCol(l.text[:r.End], r.End)
}

func (l Line) Cells(row int) []Cell {
	r := l.rows[l.clampRow(row)]
	cells := make([]Cell, 0, r.End-r.Start)
	l.walk(r, func(start, end, x, w int) bool {
		text := l.text[start:end]
		switch {
		case text == "\t":
			text = strings.Repeat(" ", w)
		case !buffer.Renderable(text):
			text = strings.Repeat("\uFFFD", w)
		}
		cells = append(cells, Cell{start, end, x, w, text})
		return true
	})
	return cells
}

type Source interface {
	LineCount() int
	Line(i int) string
}

func MoveRows(src Source, o Options, p buffer.Pos, x, n int) buffer.Pos {
	last := src.LineCount() - 1
	line := min(max(p.Line, 0), last)
	l := New(src.Line(line), o)
	row, _ := l.Locate(p.Col)
	for n != 0 {
		switch {
		case n > 0 && row+n < l.RowCount(), n < 0 && row+n >= 0:
			row += n
			n = 0
		case n > 0:
			if line == last {
				return buffer.Pos{Line: last, Col: len(src.Line(last))}
			}
			n -= l.RowCount() - row
			line++
			l = New(src.Line(line), o)
			row = 0
		default:
			if line == 0 {
				return buffer.Pos{}
			}
			n += row + 1
			line--
			l = New(src.Line(line), o)
			row = l.RowCount() - 1
		}
	}
	return buffer.Pos{Line: line, Col: l.Col(row, x)}
}

func Up(src Source, o Options, p buffer.Pos, x int) buffer.Pos { return MoveRows(src, o, p, x, -1) }

func Down(src Source, o Options, p buffer.Pos, x int) buffer.Pos { return MoveRows(src, o, p, x, 1) }

func TextWidth(s string) int {
	w := 0
	buffer.EachCluster(s, func(_, _, width int) bool {
		w += width
		return true
	})
	return w
}

func TextWidthAt(s string, x, tab int) int {
	end := x
	buffer.EachCluster(s, func(start, _, width int) bool {
		if s[start] == '\t' {
			width = buffer.TabWidthAt(end, max(tab, 1))
		}
		end += width
		return true
	})
	return end - x
}

func Fit(s string, x, width, want, tab int) (left int) {
	want = max(0, min(want, width-TextWidthAt(s, x, tab)))
	if !strings.Contains(s, "\t") {
		return want
	}
	for l := want; l > 0; l-- {
		if l+TextWidthAt(s, x+l, tab) <= width {
			return l
		}
	}
	return 0
}
