package buffer

import (
	"unicode/utf8"

	"github.com/clipperhouse/displaywidth"
)

func NextCluster(s string, off int) (end, width int) {
	if off >= len(s) {
		return len(s), 0
	}
	c := s[off]

	if c < utf8.RuneSelf && c != '\r' && (off+1 == len(s) || s[off+1] < utf8.RuneSelf) {
		return off + 1, 1
	}
	g := displaywidth.StringGraphemes(s[off:])
	if !g.Next() || len(g.Value()) == 0 {
		return off + 1, 1
	}
	return off + len(g.Value()), max(1, g.Width())
}

func EachCluster(s string, fn func(start, end, width int) bool) {
	off := 0
	for off < len(s) {

		if c := s[off]; c < utf8.RuneSelf && c != '\r' && (off+1 == len(s) || s[off+1] < utf8.RuneSelf) {
			if !fn(off, off+1, 1) {
				return
			}
			off++
			continue
		}
		g := displaywidth.StringGraphemes(s[off:])
		progressed := false
		for g.Next() {
			v := g.Value()
			if len(v) == 0 {
				break
			}
			progressed = true
			if !fn(off, off+len(v), max(1, g.Width())) {
				return
			}
			off += len(v)
			if off < len(s) && s[off] < utf8.RuneSelf && s[off] != '\r' {
				break
			}
		}
		if !progressed {
			if !fn(off, off+1, 1) {
				return
			}
			off++
		}
	}
}

func Renderable(cluster string) bool {
	return cluster != "" && utf8.ValidString(cluster) && displaywidth.String(cluster) > 0
}

func TabWidthAt(x, tabWidth int) int {
	if tabWidth < 1 {
		tabWidth = 1
	}
	return tabWidth - x%tabWidth
}

func SnapCol(line string, col int) int {
	if col <= 0 {
		return 0
	}
	if col >= len(line) {
		return len(line)
	}
	base := clusterRestart(line, col)
	snapped := base
	EachCluster(line[base:], func(start, end, _ int) bool {
		if base+start > col {
			return false
		}
		snapped = base + start
		return true
	})
	return snapped
}

const clusterLookback = 4096

func clusterRestart(line string, col int) int {
	for i := col; i > 0 && i > col-clusterLookback; i-- {
		if i < len(line) && line[i] < utf8.RuneSelf && line[i-1] < utf8.RuneSelf && line[i-1] != '\r' {
			return i
		}
	}
	return 0
}

func NextCol(line string, col int) int {
	end, _ := NextCluster(line, SnapCol(line, col))
	return end
}

func PrevCol(line string, col int) int {
	if col > len(line) {
		col = len(line)
	}
	if col <= 0 {
		return 0
	}
	base := clusterRestart(line, col-1)
	prev := base
	EachCluster(line[base:], func(start, _, _ int) bool {
		if base+start >= col {
			return false
		}
		prev = base + start
		return true
	})
	return prev
}

func GraphemeCount(line string) int {
	n := 0
	EachCluster(line, func(_, _, _ int) bool { n++; return true })
	return n
}

func ColToGrapheme(line string, col int) int {
	n := 0
	EachCluster(line, func(_, end, _ int) bool {
		if end > col {
			return false
		}
		n++
		return true
	})
	return n
}

func GraphemeToCol(line string, idx int) int {
	col := len(line)
	n := 0
	EachCluster(line, func(start, _, _ int) bool {
		if n == idx {
			col = start
			return false
		}
		n++
		return true
	})
	if idx <= 0 {
		return 0
	}
	return col
}

func ColToCell(line string, col, tabWidth int) int {
	x := 0
	EachCluster(line, func(start, end, w int) bool {
		if end > col {
			return false
		}
		if line[start] == '\t' {
			w = TabWidthAt(x, tabWidth)
		}
		x += w
		return true
	})
	return x
}

func CellToCol(line string, cell, tabWidth int) int {
	col := len(line)
	x := 0
	EachCluster(line, func(start, _, w int) bool {
		if line[start] == '\t' {
			w = TabWidthAt(x, tabWidth)
		}
		if cell < x+w {
			col = start
			return false
		}
		x += w
		return true
	})
	return col
}

func LineWidth(line string, tabWidth int) int {
	return ColToCell(line, len(line), tabWidth)
}
