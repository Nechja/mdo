package slide

import (
	"strings"

	"mdoffice/internal/core/diagram"
	"mdoffice/internal/core/theme"
	"mdoffice/internal/ui/draw"
)

func Diagram(b Block) bool {
	return b.Kind == BlockCode && strings.EqualFold(strings.TrimSpace(b.Lang), "mermaid")
}

func codeLines(b Block) []string {
	out := make([]string, len(b.Code))
	for i, runs := range b.Code {
		var sb strings.Builder
		for _, r := range runs {
			sb.WriteString(r.Text)
		}
		out[i] = sb.String()
	}
	return out
}

func (c *composer) diagramColours() diagram.Colours {
	hex := func(r theme.Role) string { return hexOf(c.k.on(r).FG) }
	return diagram.Colours{
		Text: hexOf(c.k.text.FG), Muted: hex(theme.TextMuted), Border: hex(theme.MDHeading2), Edge: hex(theme.TextMuted),
		Label: hex(theme.MDHeading3), Frame: hex(theme.TextMuted), Title: hex(theme.MDHeading1), Note: hex(theme.MDCallout),
		Accents: []string{hex(theme.MDHeading1), hex(theme.MDHeading2), hex(theme.MDHeading3), hex(theme.MDCallout)},
	}
}

func (c *composer) diagram(b Block, width int) ([]Row, bool) {
	body := codeLines(b)
	room := c.opts.Height - 4
	if c.opts.Thumbnail {
		room = c.opts.Height
	}
	o := diagram.CellOptions{ASCII: !c.k.g.Blocks, Colours: c.diagramColours()}
	fit := diagram.FitCells
	if c.opts.Diagram != nil {
		fit = c.opts.Diagram
	}
	cells, ok := fit(body, width, room, o)
	if !ok && c.opts.Thumbnail {
		cells, ok = fit(body, 0, 0, o)
		cells = cells[:min(len(cells), room)]
	}
	if !ok {
		if c.opts.Thumbnail {
			return c.diagramPlaceholder(b, width), true
		}
		return nil, false
	}
	w := 0
	for _, row := range cells {
		n := 0
		for _, cell := range row {
			n += max(cell.Width, 0)
		}
		w = max(w, n)
	}
	if w == 0 {
		return nil, false
	}
	return c.diagramRows(b, cells, w, width), true
}

func (c *composer) diagramPlaceholder(b Block, width int) []Row {
	label := textGlyphs("diagram", c.k.muted.With(draw.Italic))
	row := blankRow(width, b.Step)
	putGlyphs(row.Cells, alignOffset(width, glyphsWidth(label), AlignCenter), label)
	return []Row{row}
}

func (c *composer) diagramRows(b Block, cells [][]diagram.Cell, w, width int) []Row {
	x0 := alignOffset(width, w, AlignCenter)
	if b.Align == AlignLeft {
		x0 = 0
	}
	var rows []Row
	for _, line := range cells {
		row := blankRow(width, b.Step)
		x := x0
		for _, cell := range line {
			if x >= width {
				break
			}
			if cell.Width <= 0 {
				continue
			}
			st := draw.Style{FG: c.k.text.FG, BG: c.k.bg}
			if fg, err := theme.Hex(cell.FG); cell.FG != "" && err == nil {
				st.FG = draw.RGB(fg.RGB8())
			}
			if bg, err := theme.Hex(cell.BG); cell.BG != "" && err == nil {
				st.BG = draw.RGB(bg.RGB8())
			}
			if cell.Bold {
				st = st.With(draw.Bold)
			}
			if cell.Italic {
				st = st.With(draw.Italic)
			}
			row.Cells[x] = draw.Cell{Text: cell.Text, Width: uint8(cell.Width), Style: st}
			for k := 1; k < cell.Width && x+k < width; k++ {
				row.Cells[x+k] = draw.Cell{Style: st}
			}
			x += cell.Width
		}
		rows = append(rows, row)
	}
	return rows
}

func hexOf(c draw.Color) string {
	if !c.Set {
		return ""
	}
	return theme.RGB(c.R, c.G, c.B).Hex()
}
