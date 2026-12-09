package render

import (
	"strings"

	"mdoffice/internal/core/diagram/graph"
	"mdoffice/internal/core/diagram/layout"
)

type Ink int

const (
	InkNone Ink = iota
	InkBorder
	InkText
	InkEdge
	InkArrow
	InkEdgeText
	InkFrame
	InkFrameTitle
	InkNoteBorder
	InkNoteText
	InkLifeline
	InkActivation
	InkTitle
	InkMuted
	InkWedge
)

type Cell struct {
	Text   string
	Width  int
	Ink    Ink
	Box    int
	Path   int
	Frame  int
	Wedge  int
	Style  graph.Style
	Filled bool
}

type Options struct {
	ASCII bool
}

type grid struct {
	cells [][]Cell
	w, h  int
	ascii bool
}

func blank() Cell { return Cell{Text: " ", Width: 1, Box: -1, Path: -1, Frame: -1, Wedge: -1} }

func newGrid(w, h int, ascii bool) *grid {
	g := &grid{w: w, h: h, ascii: ascii}
	g.cells = make([][]Cell, h)
	for y := range g.cells {
		row := make([]Cell, w)
		for x := range row {
			row[x] = blank()
		}
		g.cells[y] = row
	}
	return g
}

func (g *grid) at(x, y int) *Cell {
	if x < 0 || y < 0 || x >= g.w || y >= g.h {
		return nil
	}
	return &g.cells[y][x]
}

func (g *grid) fixWide(x, y int) {
	c := g.at(x, y)
	if c == nil {
		return
	}
	if c.Width == 0 {
		if l := g.at(x-1, y); l != nil && l.Width == 2 {
			l.Text, l.Width = " ", 1
		}
	}
	if c.Width == 2 {
		if r := g.at(x+1, y); r != nil && r.Width == 0 {
			r.Text, r.Width = " ", 1
		}
	}
}

func (g *grid) put(x, y int, glyph string, ink Ink) *Cell {
	c := g.at(x, y)
	if c == nil {
		return nil
	}
	g.fixWide(x, y)
	c.Text, c.Width, c.Ink = glyph, 1, ink
	return c
}

func (g *grid) text(x, y, limit int, s string, ink Ink, decorate func(*Cell)) {
	for _, gr := range layout.Graphemes(s) {
		if x+gr.Width > limit || x+gr.Width > g.w {
			return
		}
		if c := g.at(x, y); c != nil && x >= 0 {
			g.fixWide(x, y)
			c.Text, c.Width, c.Ink = gr.Text, gr.Width, ink
			if decorate != nil {
				decorate(c)
			}
			if gr.Width == 2 {
				if n := g.at(x+1, y); n != nil {
					g.fixWide(x+1, y)
					*n = *c
					n.Text, n.Width = "", 0
				}
			}
		}
		x += gr.Width
	}
}

func Cells(s *graph.Scene, o Options) [][]Cell {
	if s == nil || s.W <= 0 || s.H <= 0 {
		return nil
	}
	g := newGrid(s.W, s.H, o.ASCII)
	for i, b := range s.Boxes {
		if b.Role == graph.RoleActivation {
			g.box(b, i)
		}
	}
	for i, f := range s.Frames {
		g.frame(f, i)
	}
	for _, sg := range s.Segments {
		g.segment(sg)
	}
	g.paths(s)
	for i, b := range s.Boxes {
		if b.Role != graph.RoleActivation {
			g.box(b, i)
		}
	}
	g.joints(s)
	g.heads(s)
	for i, p := range s.Paths {
		g.pathLabels(p, i)
	}
	for _, t := range s.Texts {
		g.text(t.At.X, t.At.Y, g.w, t.Text, textInk(t.Role), nil)
	}
	for _, w := range s.Wedges {
		g.wedge(w)
	}
	return g.cells
}

func textInk(r graph.TextRole) Ink {
	switch r {
	case graph.TextTitle:
		return InkTitle
	case graph.TextMuted, graph.TextNumber:
		return InkMuted
	}
	return InkText
}

func Lines(s *graph.Scene, o Options) []string {
	cells := Cells(s, o)
	out := make([]string, len(cells))
	for y, row := range cells {
		var b strings.Builder
		for _, c := range row {
			if c.Width == 0 {
				continue
			}
			b.WriteString(c.Text)
		}
		out[y] = strings.TrimRight(b.String(), " ")
	}
	return out
}

func (g *grid) wedge(w graph.Wedge) {
	glyph := "█"
	if g.ascii {
		glyph = "#"
	}
	for x := w.Rect.X; x < w.Rect.Right(); x++ {
		for y := w.Rect.Y; y < w.Rect.Bottom(); y++ {
			if c := g.put(x, y, glyph, InkWedge); c != nil {
				c.Wedge = w.Index
			}
		}
	}
}

func (g *grid) segment(sg graph.Segment) {
	dx, dy := sgn(sg.To.X-sg.From.X), sgn(sg.To.Y-sg.From.Y)
	if dx != 0 && dy != 0 {
		return
	}
	glyph := "┆"
	if dx != 0 {
		glyph = "┄"
	}
	if sg.Stroke == graph.StrokeSolid {
		glyph = "│"
		if dx != 0 {
			glyph = "─"
		}
	}
	if g.ascii {
		glyph = ":"
		if dx != 0 {
			glyph = "."
		}
		if sg.Stroke == graph.StrokeSolid {
			glyph = "|"
			if dx != 0 {
				glyph = "-"
			}
		}
	}
	p := sg.From
	for {
		if c := g.at(p.X, p.Y); c != nil && c.Text == " " && c.Ink == InkNone && c.Frame < 0 {
			g.put(p.X, p.Y, glyph, InkLifeline)
		}
		if p == sg.To {
			break
		}
		p.X += dx
		p.Y += dy
	}
}

func sgn(v int) int {
	switch {
	case v < 0:
		return -1
	case v > 0:
		return 1
	}
	return 0
}
