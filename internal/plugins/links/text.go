package links

import (
	"strings"

	"mdoffice/internal/core/buffer"
	"mdoffice/internal/icons"
	"mdoffice/internal/ui/draw"
)

const (
	chevron  = icons.ChevronRight
	ellipsis = icons.Ellipsis
)

type textRange struct {
	start, end int
}

func shiftRanges(ranges []textRange, by, limit int) []textRange {
	var out []textRange
	for _, r := range ranges {
		start, end := max(r.start+by, 0), min(r.end+by, limit)
		if start < end {
			out = append(out, textRange{start, end})
		}
	}
	return out
}

func excerpt(text string, ranges []textRange, width int, lead string) (string, []textRange) {
	text = strings.ReplaceAll(text, "\t", " ")
	trimmed := strings.TrimLeft(text, " ")
	ranges = shiftRanges(ranges, len(trimmed)-len(text), len(trimmed))
	text = strings.TrimRight(trimmed, " \r")
	ranges = shiftRanges(ranges, 0, len(text))
	if len(ranges) == 0 || draw.TextWidth(text) <= width || draw.TextWidth(text[:ranges[0].end]) <= width {
		return text, ranges
	}
	leadWidth := draw.TextWidth(lead)
	budget := max((width-draw.TextWidth(text[ranges[0].start:ranges[0].end]))/3, width-leadWidth-draw.TextWidth(text[ranges[0].start:]))
	budget = max(0, min(budget, width-leadWidth-draw.TextWidth(text[ranges[0].start:ranges[0].end])))
	cut := ranges[0].start
	for cut > 0 {
		prev := buffer.PrevCol(text, cut)
		w := draw.TextWidth(text[prev:cut])
		if w > budget {
			break
		}
		budget -= w
		cut = prev
	}
	if cut == 0 {
		return text, ranges
	}
	kept := strings.TrimLeft(text[cut:], " ")
	cut = len(text) - len(kept)
	return lead + kept, shiftRanges(ranges, len(lead)-cut, len(lead)+len(kept))
}

func inRanges(ranges []textRange, offset int) bool {
	for _, r := range ranges {
		if offset >= r.start && offset < r.end {
			return true
		}
	}
	return false
}

func drawRanges(c draw.Canvas, x, y, maxWidth int, text string, ranges []textRange, base, match draw.Style) int {
	if maxWidth <= 0 {
		return 0
	}
	more, budget := "", maxWidth
	if draw.TextWidth(text) > maxWidth {
		more = c.Icon(ellipsis)
		budget = maxWidth - draw.TextWidth(more)
	}
	used := 0
	buffer.EachCluster(text, func(start, end, width int) bool {
		if used+width > budget {
			return false
		}
		st := base
		if inRanges(ranges, start) {
			st = match
		}
		c.TextMax(x+used, y, width, text[start:end], st)
		used += width
		return true
	})
	if more != "" {
		used += c.TextMax(x+used, y, maxWidth-used, more, base)
	}
	return used
}

func positionRanges(text string, positions []int) []textRange {
	var out []textRange
	for _, pos := range positions {
		if pos < 0 || pos >= len(text) {
			continue
		}
		out = append(out, textRange{pos, buffer.NextCol(text, pos)})
	}
	return out
}
