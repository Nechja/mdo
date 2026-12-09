package slide

import (
	"strings"

	"mdoffice/internal/core/diagram"
	diagramrender "mdoffice/internal/core/diagram/render"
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

var diagramInks = map[diagramrender.Ink]struct {
	role theme.Role
	attr draw.Attr
}{
	diagramrender.InkBorder:     {theme.MDHeading2, 0},
	diagramrender.InkText:       {theme.Text, 0},
	diagramrender.InkEdge:       {theme.TextMuted, 0},
	diagramrender.InkArrow:      {theme.MDHeading1, draw.Bold},
	diagramrender.InkEdgeText:   {theme.MDHeading3, 0},
	diagramrender.InkFrame:      {theme.TextMuted, 0},
	diagramrender.InkFrameTitle: {theme.MDHeading3, draw.Bold},
	diagramrender.InkNoteBorder: {theme.MDCallout, 0},
	diagramrender.InkNoteText:   {theme.MDCallout, 0},
	diagramrender.InkLifeline:   {theme.TextMuted, 0},
	diagramrender.InkActivation: {theme.MDHeading2, 0},
	diagramrender.InkTitle:      {theme.MDHeading1, draw.Bold},
	diagramrender.InkMuted:      {theme.TextMuted, 0},
	diagramrender.InkWedge:      {theme.Text, 0},
}

func (c *composer) diagram(b Block, width int) ([]Row, bool) {
	body := codeLines(b)
	room := c.opts.Height - 4
	if c.opts.Thumbnail {
		room = c.opts.Height
	}
	for _, compact := range []bool{false, true} {
		d, scene := diagram.Draw(body, diagram.Options{Compact: compact})
		if d == nil || scene == nil || len(d.Problems) > 0 && len(d.Nodes) == 0 && d.Sequence == nil && d.Pie == nil {
			return nil, false
		}
		cells := diagramrender.Cells(scene, diagramrender.Options{ASCII: !c.k.g.Blocks})
		w := 0
		for _, row := range cells {
			n := 0
			for _, cell := range row {
				n += max(cell.Width, 0)
			}
			w = max(w, n)
		}
		if w == 0 || w > width || len(cells) > room && room > 0 {
			continue
		}
		return c.diagramRows(b, cells, w, width), true
	}
	return nil, false
}

func (c *composer) diagramRows(b Block, cells [][]diagramrender.Cell, w, width int) []Row {
	x0 := alignOffset(width, w, AlignCenter)
	if b.Align == AlignLeft {
		x0 = 0
	}
	fill := draw.Style{FG: c.k.text.FG, BG: c.k.codeBG}.BG.Mix(c.k.bg, 0.5)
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
			ink, known := diagramInks[cell.Ink]
			st := c.k.text
			if known && cell.Ink != diagramrender.InkNone {
				st = draw.Style{FG: c.k.on(ink.role).FG, BG: c.k.bg}.With(ink.attr)
			}
			st.BG = c.k.bg
			if cell.Filled {
				st.BG = fill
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
