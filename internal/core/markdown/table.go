package markdown

import (
	"strings"

	"mdoffice/internal/core/layout"
)

type Align uint8

const (
	AlignNone Align = iota
	AlignLeft
	AlignCenter
	AlignRight
)

type Table struct {
	First, Last int

	Prefix string
	Align  []Align
	Rows   [][]string
	Tab    int

	raw []string
}

func pipesIn(s string) []int {
	var out []int
	budget := 8*len(s) + 1024
	for i := 0; ; {
		k := nextPipe(s, i, len(s), &budget)
		if k < 0 {
			return out
		}
		out = append(out, k)
		i = k + 1
	}
}

func InterruptsTable(line string) bool {
	at := bodyStart(line)
	return at < len(line) && breaksTable(line, at)
}

func bodyStart(line string) int {
	return skipBlanks(line, splitLine(line).quoteEnd)
}

func splitCells(s string) []string {
	pipes := pipesIn(s)
	var cells []string
	start := 0
	for k := 0; k <= len(pipes); k++ {
		end := len(s)
		if k < len(pipes) {
			end = pipes[k]
		}
		cell := strings.TrimSpace(s[start:end])
		edge := (k == 0 || k == len(pipes)) && len(pipes) > 0
		if !(edge && cell == "") {
			cells = append(cells, cell)
		}
		start = end + 1
	}
	return cells
}

func TableAt(src Source, line int) (*Table, bool) {
	n := src.Len()
	if line < 0 || line >= n {
		return nil, false
	}
	isRow := func(i int) bool {
		l := src.Line(i)
		return len(pipesIn(l)) > 0 && !InterruptsTable(l)
	}
	if !isRow(line) {
		return nil, false
	}
	top, bot := line, line
	for top > 0 && isRow(top-1) {
		top--
	}
	for bot+1 < n && isRow(bot+1) {
		bot++
	}
	d := -1
	for i := top + 1; i <= bot; i++ {
		l := src.Line(i)
		if isDelimRow(l[bodyStart(l):]) {
			d = i
			break
		}
	}
	if d < 0 || line < d-1 {
		return nil, false
	}
	head := src.Line(d - 1)
	t := &Table{First: d - 1, Last: bot, Prefix: head[:bodyStart(head)]}
	for i := d - 1; i <= bot; i++ {
		l := src.Line(i)
		t.raw = append(t.raw, l)
		cells := splitCells(l[bodyStart(l):])
		if i == d {
			for _, c := range cells {
				l, r := strings.HasPrefix(c, ":"), strings.HasSuffix(c, ":")
				a := AlignNone
				switch {
				case l && r:
					a = AlignCenter
				case l:
					a = AlignLeft
				case r:
					a = AlignRight
				}
				t.Align = append(t.Align, a)
			}
			continue
		}
		t.Rows = append(t.Rows, cells)
	}
	cols := len(t.Align)
	for _, r := range t.Rows {
		cols = max(cols, len(r))
	}
	for len(t.Align) < cols {
		t.Align = append(t.Align, AlignNone)
	}
	for i, r := range t.Rows {
		for len(r) < cols {
			r = append(r, "")
		}
		t.Rows[i] = r
	}
	if tabs, ok := src.(interface{ TabWidth() int }); ok {
		t.Tab = tabs.TabWidth()
	}
	return t, true
}

func (t *Table) Columns() int { return len(t.Align) }

func (t *Table) tab() int {
	if t.Tab > 0 {
		return t.Tab
	}
	return 4
}

func (t *Table) widths() []int {
	w := make([]int, len(t.Align))
	x := layout.TextWidthAt(t.Prefix, 0, t.tab()) + 1
	for c := range w {
		w[c] = 3
		for _, r := range t.Rows {
			w[c] = max(w[c], layout.TextWidthAt(r[c], x+1, t.tab()))
		}
		x += w[c] + 3
	}
	return w
}

func (t *Table) formatRow(cells []string, w []int, want int) (text string, start, end int) {
	var sb strings.Builder
	sb.WriteString(t.Prefix)
	sb.WriteByte('|')
	x := layout.TextWidthAt(t.Prefix, 0, t.tab()) + 1
	for c, cell := range cells {
		pad := w[c] - layout.TextWidthAt(cell, x+1, t.tab())
		lead := 0
		switch t.Align[c] {
		case AlignRight:
			lead = pad
		case AlignCenter:
			lead = pad / 2
		}
		left := layout.Fit(cell, x+1, w[c], lead, t.tab())
		right := w[c] - left - layout.TextWidthAt(cell, x+1+left, t.tab())
		x += w[c] + 3
		sb.WriteString(strings.Repeat(" ", left+1))
		if c == want {
			start = sb.Len()
			end = start + len(cell)
		}
		sb.WriteString(cell)
		sb.WriteString(strings.Repeat(" ", right+1))
		sb.WriteByte('|')
	}
	return sb.String(), start, end
}

func (t *Table) Lines() []string {
	w := t.widths()
	out := make([]string, 0, len(t.Rows)+1)
	for i, r := range t.Rows {
		s, _, _ := t.formatRow(r, w, -1)
		out = append(out, s)
		if i > 0 {
			continue
		}
		var sb strings.Builder
		sb.WriteString(t.Prefix)
		sb.WriteByte('|')
		for c, a := range t.Align {
			l, r := "-", "-"
			if a == AlignLeft || a == AlignCenter {
				l = ":"
			}
			if a == AlignRight || a == AlignCenter {
				r = ":"
			}
			sb.WriteString(" " + l + strings.Repeat("-", w[c]-2) + r + " |")
		}
		out = append(out, sb.String())
	}
	return out
}

func (t *Table) Edit() Edit { return Edit{First: t.First, Last: t.Last, Lines: t.Lines()} }

func (t *Table) CellSpan(row, col int) (line, start, end int) {
	if row < 0 || row >= len(t.Rows) || col < 0 || col >= len(t.Align) {
		return t.First, 0, 0
	}
	_, start, end = t.formatRow(t.Rows[row], t.widths(), col)
	line = t.First + row
	if row > 0 {
		line++
	}
	return line, start, end
}

func (t *Table) Locate(line, col int) (row, column int) {
	idx := max(0, min(line-t.First, len(t.raw)-1))
	if idx >= 2 {
		row = idx - 1
	}
	s := t.raw[idx]
	b := bodyStart(s)
	pipes := pipesIn(s[b:])
	for _, p := range pipes {
		if b+p < col {
			column++
		}
	}
	if len(pipes) > 0 && strings.TrimSpace(s[b:b+pipes[0]]) == "" {
		column--
	}
	return row, max(0, min(column, len(t.Align)-1))
}

func (t *Table) Next(row, col int) (r, c int, ok bool) {
	if col+1 < len(t.Align) {
		return row, col + 1, true
	}
	if row+1 < len(t.Rows) {
		return row + 1, 0, true
	}
	return row, col, false
}

func (t *Table) Prev(row, col int) (r, c int, ok bool) {
	if col > 0 {
		return row, col - 1, true
	}
	if row > 0 {
		return row - 1, len(t.Align) - 1, true
	}
	return row, col, false
}

func (t *Table) InsertRow(at int) int {
	at = max(1, min(at, len(t.Rows)))
	t.Rows = append(t.Rows, nil)
	copy(t.Rows[at+1:], t.Rows[at:])
	t.Rows[at] = make([]string, len(t.Align))
	return at
}

func (t *Table) DeleteRow(row int) bool {
	if row < 1 || row >= len(t.Rows) {
		return false
	}
	t.Rows = append(t.Rows[:row], t.Rows[row+1:]...)
	return true
}

func (t *Table) InsertColumn(at int) int {
	at = max(0, min(at, len(t.Align)))
	t.Align = append(t.Align, AlignNone)
	copy(t.Align[at+1:], t.Align[at:])
	t.Align[at] = AlignNone
	for i, r := range t.Rows {
		r = append(r, "")
		copy(r[at+1:], r[at:])
		r[at] = ""
		t.Rows[i] = r
	}
	return at
}

func (t *Table) DeleteColumn(col int) bool {
	if col < 0 || col >= len(t.Align) || len(t.Align) == 1 {
		return false
	}
	t.Align = append(t.Align[:col], t.Align[col+1:]...)
	for i, r := range t.Rows {
		t.Rows[i] = append(r[:col], r[col+1:]...)
	}
	return true
}

func FormatTable(src Source, line int) (Edit, bool) {
	t, ok := TableAt(src, line)
	if !ok {
		return Edit{}, false
	}
	return t.Edit(), true
}
