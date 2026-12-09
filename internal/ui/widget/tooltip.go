package widget

import (
	"mdoffice/internal/core/theme"
	"mdoffice/internal/icons"
	"mdoffice/internal/plugin"
	"mdoffice/internal/ui/draw"
)

const tooltipMaxWidth = 60

func tooltipLines(h plugin.Hover, textWidth int) (lines []string, titleLines int) {
	if h.Title != "" {
		lines = WrapText(h.Title, textWidth)
		titleLines = len(lines)
	}
	for _, line := range h.Lines {
		lines = append(lines, WrapText(line, textWidth)...)
	}
	return lines, titleLines
}

func richLineWidth(line plugin.HoverLine) int {
	w := 0
	for _, span := range line {
		w += draw.TextWidth(span.Text)
	}
	return w
}

func widestRichLine(lines []plugin.HoverLine, limit int) int {
	w := 0
	for _, line := range lines {
		w = max(w, min(limit, richLineWidth(line)))
	}
	return w
}

func MeasureTooltip(h plugin.Hover, maxW, maxH int) (width, height int) {
	textWidth := max(1, min(maxW, tooltipMaxWidth)-2)
	lines, _ := tooltipLines(h, textWidth)
	widest := max(widestLine(lines), widestRichLine(h.Rich, textWidth))
	return max(0, min(maxW, widest+2)), max(0, min(maxH, len(lines)+len(h.Rich)))
}

func drawRichLine(c draw.Canvas, y, maxW int, line plugin.HoverLine, base draw.Style) {
	x := 1
	for _, span := range line {
		if x-1 >= maxW {
			return
		}
		st := base
		if span.HasRole {
			st = base.WithFG(c.StyleOn(span.Role, theme.Tooltip).FG)
		}
		x += c.TextTruncated(x, y, maxW-(x-1), span.Text, st.With(span.Attr))
	}
}

func DrawTooltip(c draw.Canvas, h plugin.Hover) {
	w, height := c.Size()
	if w <= 0 || height <= 0 {
		return
	}
	st := c.Style(theme.Tooltip)
	c.Fill(c.Bounds(), st)
	lines, titleLines := tooltipLines(h, max(1, w-2))
	if len(h.Rich) == 0 {
		lines = clampLines(lines, height, w-2, c.Icon(icons.Ellipsis))
	}
	for y, line := range lines {
		lineStyle := st
		if y < titleLines {
			lineStyle = st.With(draw.Bold)
		}
		c.TextMax(1, y, w-2, line, lineStyle)
	}
	for i, line := range h.Rich {
		if y := len(lines) + i; y < height {
			drawRichLine(c, y, w-2, line, st)
		}
	}
}

func TooltipRows(h plugin.Hover, width int) int {
	lines, _ := tooltipLines(h, max(1, width-2))
	return len(lines) + len(h.Rich)
}

func DrawScrollingTooltip(c draw.Canvas, h plugin.Hover, offset int, scrolled func(offset int)) {
	w, height := c.Size()
	total := TooltipRows(h, w)
	if total <= height {
		DrawTooltip(c, h)
		return
	}
	st := c.Style(theme.Tooltip)
	c.Fill(c.Bounds(), st)
	lines, titleLines := tooltipLines(h, max(1, w-2))
	for y := 0; y < height; y++ {
		i := offset + y
		switch {
		case i < len(lines):
			lineStyle := st
			if i < titleLines {
				lineStyle = st.With(draw.Bold)
			}
			c.TextMax(1, y, w-2, lines[i], lineStyle)
		case i-len(lines) < len(h.Rich):
			drawRichLine(c, y, w-2, h.Rich[i-len(lines)], st)
		}
	}
	bar := draw.Scrollbar{Total: total, Visible: height, Offset: offset}
	bar.Draw(c, draw.Rect{X: w - 1, W: 1, H: height}, scrolled)
}
