package diagram

import (
	"strconv"
	"strings"

	"mdoffice/internal/core/diagram/graph"
	"mdoffice/internal/core/diagram/layout"
	"mdoffice/internal/core/diagram/mermaid"
	"mdoffice/internal/core/diagram/render"
)

type Colours struct {
	Text       string
	Muted      string
	Border     string
	Edge       string
	Label      string
	Frame      string
	Title      string
	Note       string
	Accents    []string
	Monochrome bool
}

type Cell struct {
	Text   string
	Width  int
	FG, BG string
	Bold   bool
	Italic bool
}

type CellOptions struct {
	ASCII   bool
	Colours Colours
}

func fits(s *graph.Scene, width, height int) bool {
	return (width <= 0 || s.W <= width) && (height <= 0 || s.H <= height)
}

func Fit(body []string, width, height int) (*graph.Diagram, *graph.Scene) {
	d := mermaid.Parse(body)
	scene := layout.Layout(d, layout.Options{})
	if fits(scene, width, height) {
		return d, scene
	}
	candidates := []*graph.Scene{
		scene,
		layout.Layout(d, layout.Options{Compact: true}),
		layout.Layout(d, layout.Options{Compact: true, MaxLabelWidth: 14}),
	}
	if d.Kind != graph.Sequence && d.Kind != graph.Pie && d.Kind != graph.Mindmap {
		turned := *d
		turned.Direction = graph.LeftRight
		if d.Direction.Horizontal() {
			turned.Direction = graph.TopDown
		}
		candidates = append(candidates, layout.Layout(&turned, layout.Options{Compact: true}))
	}
	for _, c := range candidates {
		if fits(c, width, height) {
			return d, c
		}
	}
	for _, c := range candidates {
		if fits(c, width, 0) {
			return d, c
		}
	}
	best := candidates[0]
	for _, c := range candidates[1:] {
		if c.W < best.W {
			best = c
		}
	}
	return d, best
}

func Cells(body []string, width, height int, o CellOptions) [][]Cell {
	_, scene := Fit(body, width, height)
	return sceneCells(scene, width, height, o)
}

func FitCells(body []string, width, height int, o CellOptions) ([][]Cell, bool) {
	d, scene := Fit(body, width, height)
	if d == nil || scene == nil || scene.W == 0 || !fits(scene, width, height) {
		return nil, false
	}
	if len(d.Problems) > 0 && len(d.Nodes) == 0 && d.Sequence == nil && d.Pie == nil {
		return nil, false
	}
	return sceneCells(scene, width, height, o), true
}

func sceneCells(scene *graph.Scene, width, height int, o CellOptions) [][]Cell {
	grid := render.Cells(scene, render.Options{ASCII: o.ASCII})
	rows := len(grid)
	if height > 0 {
		rows = min(rows, height)
	}
	out := make([][]Cell, rows)
	for y := range rows {
		row := grid[y]
		columns := len(row)
		if width > 0 {
			columns = min(columns, width)
		}
		out[y] = make([]Cell, columns)
		for x := range columns {
			out[y][x] = colour(row[x], o.Colours)
		}
	}
	return out
}

func colour(c render.Cell, p Colours) Cell {
	out := Cell{Text: c.Text, Width: c.Width}
	if out.Text == "" && out.Width != 0 {
		out.Text, out.Width = " ", 1
	}
	if p.Monochrome {
		return out
	}
	switch c.Ink {
	case render.InkBorder:
		out.FG = first(c.Style.Stroke, p.Border)
	case render.InkNoteBorder:
		out.FG = first(c.Style.Stroke, p.Note, p.Border)
	case render.InkText, render.InkNoteText:
		out.FG = first(c.Style.Color, p.Text)
	case render.InkEdge, render.InkLifeline:
		out.FG = p.Edge
	case render.InkArrow:
		out.FG, out.Bold = p.Edge, true
	case render.InkEdgeText:
		out.FG, out.Italic = first(p.Label, p.Text), true
	case render.InkFrame:
		out.FG = p.Frame
	case render.InkFrameTitle, render.InkTitle:
		out.FG, out.Bold = first(p.Title, p.Text), true
	case render.InkActivation:
		out.FG = p.Border
	case render.InkMuted:
		out.FG = p.Muted
	case render.InkWedge:
		if len(p.Accents) > 0 {
			out.FG = p.Accents[c.Wedge%len(p.Accents)]
		}
	}
	if c.Filled && c.Style.Fill != "" {
		out.BG = c.Style.Fill
		if c.Style.Color == "" && (c.Ink == render.InkText || c.Ink == render.InkNoteText) {
			out.FG = contrastInk(c.Style.Fill, out.FG)
		}
	}
	return out
}

func parseHexRGB(s string) (r, g, b float64, ok bool) {
	s = strings.TrimPrefix(strings.TrimSpace(s), "#")
	switch len(s) {
	case 3, 4:
		s = string([]byte{s[0], s[0], s[1], s[1], s[2], s[2]})
	case 6, 8:
		s = s[:6]
	default:
		return 0, 0, 0, false
	}
	v, err := strconv.ParseUint(s, 16, 32)
	if err != nil {
		return 0, 0, 0, false
	}
	return float64(v>>16&0xFF) / 255, float64(v>>8&0xFF) / 255, float64(v&0xFF) / 255, true
}

func contrastInk(fill, fallback string) string {
	r, g, b, ok := parseHexRGB(fill)
	if !ok {
		return fallback
	}
	if 0.2126*r+0.7152*g+0.0722*b > 0.5 {
		return "#1f2328"
	}
	return "#f0f3f6"
}

func first(values ...string) string {
	for _, v := range values {
		if v != "" {
			return v
		}
	}
	return ""
}
