package imagecell

import (
	"strings"

	"mdoffice/internal/core/buffer"
	"mdoffice/internal/core/layout"
)

type frame struct{ tl, tr, bl, br, h, v, ellipsis string }

var (
	unicodeFrame = frame{"┌", "┐", "└", "┘", "─", "│", "…"}
	asciiFrame   = frame{"+", "+", "+", "+", "-", "|", "..."}
)

func Label(alt string) string {
	alt = strings.TrimSpace(alt)
	if alt == "" {
		return "[image]"
	}
	return "[image: " + alt + "]"
}

func Placeholder(alt, path string, cols, rows int, ascii bool) [][]Cell {
	if cols <= 0 || rows <= 0 {
		return nil
	}
	f := unicodeFrame
	if ascii {
		f = asciiFrame
	}
	lines := []string{Label(alt)}
	if path != "" {
		lines = append(lines, path)
	}
	inner := 0
	for _, l := range lines {
		inner = max(inner, layout.TextWidth(l))
	}
	if rows < 3 || cols < 5 {
		return [][]Cell{textCells(fitText(strings.Join(lines, " "), cols, f.ellipsis), cols)}
	}
	inner = min(inner+2, cols-2)
	lines = lines[:min(len(lines), rows-2)]
	out := [][]Cell{border(f.tl, f.h, f.tr, inner)}
	for _, l := range lines {
		row := []Cell{{Text: f.v}}
		row = append(row, textCells(" "+fitText(l, inner-2, f.ellipsis), inner)...)
		out = append(out, append(row, Cell{Text: f.v}))
	}
	return append(out, border(f.bl, f.h, f.br, inner))
}

func border(left, fill, right string, inner int) []Cell {
	row := make([]Cell, 0, inner+2)
	row = append(row, Cell{Text: left})
	for range inner {
		row = append(row, Cell{Text: fill})
	}
	return append(row, Cell{Text: right})
}

func fitText(s string, width int, ellipsis string) string {
	if layout.TextWidth(s) <= width {
		return s
	}
	ew := layout.TextWidth(ellipsis)
	if width <= ew {
		return strings.Repeat(".", max(0, width))
	}
	used, cut := 0, 0
	buffer.EachCluster(s, func(_, end, w int) bool {
		if used+w > width-ew {
			return false
		}
		used, cut = used+w, end
		return true
	})
	return s[:cut] + ellipsis
}

func textCells(s string, width int) []Cell {
	out := make([]Cell, 0, width)
	buffer.EachCluster(s, func(start, end, w int) bool {
		if len(out)+w > width {
			return false
		}
		out = append(out, Cell{Text: s[start:end]})
		for range w - 1 {
			out = append(out, Cell{})
		}
		return true
	})
	for len(out) < width {
		out = append(out, Cell{Text: " "})
	}
	return out
}

func Text(row []Cell) string {
	var b strings.Builder
	for _, c := range row {
		b.WriteString(c.Text)
	}
	return b.String()
}
