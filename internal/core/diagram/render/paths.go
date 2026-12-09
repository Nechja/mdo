package render

import (
	"mdoffice/internal/core/diagram/graph"
	"mdoffice/internal/core/diagram/layout"
)

const (
	bitUp    = 1
	bitDown  = 2
	bitLeft  = 4
	bitRight = 8
)

type lineCell struct {
	mask   uint8
	stroke graph.Stroke
	path   int
	style  bool
}

func strokeRank(s graph.Stroke) int {
	switch s {
	case graph.StrokeThick:
		return 3
	case graph.StrokeSolid:
		return 2
	case graph.StrokeDotted:
		return 1
	}
	return 0
}

func dirBit(dx, dy int) uint8 {
	switch {
	case dy < 0:
		return bitUp
	case dy > 0:
		return bitDown
	case dx < 0:
		return bitLeft
	}
	return bitRight
}

func flip(b uint8) uint8 {
	switch b {
	case bitUp:
		return bitDown
	case bitDown:
		return bitUp
	case bitLeft:
		return bitRight
	}
	return bitLeft
}

func cellsOf(pts []graph.Point) []graph.Point {
	var out []graph.Point
	for k := 0; k+1 < len(pts); k++ {
		a, b := pts[k], pts[k+1]
		for p := a; p != b; {
			out = append(out, p)
			if p.X != b.X {
				p.X += sgn(b.X - p.X)
			} else {
				p.Y += sgn(b.Y - p.Y)
			}
		}
	}
	if len(pts) > 0 {
		out = append(out, pts[len(pts)-1])
	}
	return out
}

func boxSideBit(p graph.Point, boxes []graph.Box) (uint8, bool) {
	for _, b := range boxes {
		r := b.Rect
		switch {
		case p.Y == r.Y-1 && p.X >= r.X && p.X < r.Right():
			return bitDown, true
		case p.Y == r.Bottom() && p.X >= r.X && p.X < r.Right():
			return bitUp, true
		case p.X == r.X-1 && p.Y >= r.Y && p.Y < r.Bottom():
			return bitRight, true
		case p.X == r.Right() && p.Y >= r.Y && p.Y < r.Bottom():
			return bitLeft, true
		}
	}
	return 0, false
}

func (g *grid) paths(s *graph.Scene) {
	lines := map[graph.Point]*lineCell{}
	var order []graph.Point
	for i, p := range s.Paths {
		if p.Stroke == graph.StrokeInvisible || len(p.Points) == 0 {
			continue
		}
		cells := cellsOf(p.Points)
		add := func(pt graph.Point, bit uint8) {
			lc := lines[pt]
			if lc == nil {
				lc = &lineCell{stroke: p.Stroke, path: i}
				lines[pt] = lc
				order = append(order, pt)
			}
			lc.mask |= bit
			if strokeRank(p.Stroke) > strokeRank(lc.stroke) {
				lc.stroke = p.Stroke
			}
		}
		for k := 0; k+1 < len(cells); k++ {
			b := dirBit(cells[k+1].X-cells[k].X, cells[k+1].Y-cells[k].Y)
			add(cells[k], b)
			add(cells[k+1], flip(b))
		}
		if len(cells) == 1 {
			add(cells[0], 0)
		}
		if s.Kind != graph.Sequence && len(cells) >= 1 {
			if b, ok := boxSideBit(cells[0], s.Boxes); ok && p.Tail == graph.HeadNone {
				add(cells[0], b)
			}
			last := cells[len(cells)-1]
			if b, ok := boxSideBit(last, s.Boxes); ok && p.Head == graph.HeadNone {
				add(last, b)
			}
		}
	}
	for _, pt := range order {
		lc := lines[pt]
		if c := g.put(pt.X, pt.Y, lineGlyph(lc.mask, lc.stroke, g.ascii), InkEdge); c != nil {
			c.Path = lc.path
		}
	}
}

func lineGlyph(mask uint8, stroke graph.Stroke, ascii bool) string {
	vertical := mask&(bitUp|bitDown) != 0
	horizontal := mask&(bitLeft|bitRight) != 0
	if ascii {
		switch {
		case vertical && horizontal:
			return "+"
		case vertical && stroke == graph.StrokeDotted:
			return ":"
		case vertical:
			return "|"
		case stroke == graph.StrokeDotted:
			return "."
		case stroke == graph.StrokeThick:
			return "="
		}
		return "-"
	}
	set := solidGlyphs
	switch stroke {
	case graph.StrokeThick:
		set = thickGlyphs
	case graph.StrokeDotted:
		set = dottedGlyphs
	}
	if mask == bitUp || mask == bitDown {
		mask = bitUp | bitDown
	}
	if mask == bitLeft || mask == bitRight || mask == 0 {
		mask = bitLeft | bitRight
	}
	return set[mask]
}

var solidGlyphs = [16]string{
	bitUp | bitDown:                      "│",
	bitLeft | bitRight:                   "─",
	bitDown | bitRight:                   "╭",
	bitDown | bitLeft:                    "╮",
	bitUp | bitRight:                     "╰",
	bitUp | bitLeft:                      "╯",
	bitUp | bitDown | bitRight:           "├",
	bitUp | bitDown | bitLeft:            "┤",
	bitDown | bitLeft | bitRight:         "┬",
	bitUp | bitLeft | bitRight:           "┴",
	bitUp | bitDown | bitLeft | bitRight: "┼",
}

var dottedGlyphs = [16]string{
	bitUp | bitDown:                      "┆",
	bitLeft | bitRight:                   "┄",
	bitDown | bitRight:                   "╭",
	bitDown | bitLeft:                    "╮",
	bitUp | bitRight:                     "╰",
	bitUp | bitLeft:                      "╯",
	bitUp | bitDown | bitRight:           "├",
	bitUp | bitDown | bitLeft:            "┤",
	bitDown | bitLeft | bitRight:         "┬",
	bitUp | bitLeft | bitRight:           "┴",
	bitUp | bitDown | bitLeft | bitRight: "┼",
}

var thickGlyphs = [16]string{
	bitUp | bitDown:                      "┃",
	bitLeft | bitRight:                   "━",
	bitDown | bitRight:                   "┏",
	bitDown | bitLeft:                    "┓",
	bitUp | bitRight:                     "┗",
	bitUp | bitLeft:                      "┛",
	bitUp | bitDown | bitRight:           "┣",
	bitUp | bitDown | bitLeft:            "┫",
	bitDown | bitLeft | bitRight:         "┳",
	bitUp | bitLeft | bitRight:           "┻",
	bitUp | bitDown | bitLeft | bitRight: "╋",
}

func arrival(cells []graph.Point, atHead bool) (graph.Point, graph.Point, uint8, bool) {
	if len(cells) < 2 {
		return graph.Point{}, graph.Point{}, 0, false
	}
	end, prev := cells[len(cells)-1], cells[len(cells)-2]
	if !atHead {
		end, prev = cells[0], cells[1]
	}
	return end, prev, dirBit(end.X-prev.X, end.Y-prev.Y), true
}

func (g *grid) heads(s *graph.Scene) {
	for i, p := range s.Paths {
		if p.Stroke == graph.StrokeInvisible {
			continue
		}
		cells := cellsOf(p.Points)
		for _, atHead := range []bool{true, false} {
			h := p.Head
			if !atHead {
				h = p.Tail
			}
			if h == graph.HeadNone {
				continue
			}
			end, prev, d, ok := arrival(cells, atHead)
			if !ok {
				continue
			}
			first, second := headGlyphs(h, d, g.ascii)
			if c := g.put(end.X, end.Y, first, InkArrow); c != nil {
				c.Path = i
			}
			if second != "" && len(cells) >= 3 {
				if c := g.put(prev.X, prev.Y, second, InkArrow); c != nil {
					c.Path = i
				}
			}
		}
	}
}

func pick(d uint8, up, down, left, right string) string {
	switch d {
	case bitUp:
		return up
	case bitDown:
		return down
	case bitLeft:
		return left
	}
	return right
}

func headGlyphs(h graph.Head, d uint8, ascii bool) (string, string) {
	if ascii {
		switch h {
		case graph.HeadArrow, graph.HeadOpenArrow, graph.HeadTriangle:
			return pick(d, "^", "v", "<", ">"), ""
		case graph.HeadCircle, graph.HeadDiamondOpen:
			return "o", ""
		case graph.HeadCross:
			return "x", ""
		case graph.HeadDiamond:
			return "*", ""
		}
		crow, bar := pick(d, "v", "^", ">", "<"), "+"
		return erGlyphs(h, crow, bar, "o")
	}
	switch h {
	case graph.HeadArrow:
		return pick(d, "▲", "▼", "◀", "▶"), ""
	case graph.HeadOpenArrow:
		return pick(d, "^", "v", "<", ">"), ""
	case graph.HeadTriangle:
		return pick(d, "△", "▽", "◁", "▷"), ""
	case graph.HeadCircle:
		return "○", ""
	case graph.HeadCross:
		return "×", ""
	case graph.HeadDiamond:
		return "◆", ""
	case graph.HeadDiamondOpen:
		return "◇", ""
	}
	crow := pick(d, "∨", "∧", ">", "<")
	return erGlyphs(h, crow, "┼", "○")
}

func erGlyphs(h graph.Head, crow, bar, ring string) (string, string) {
	switch h {
	case graph.HeadOne:
		return bar, bar
	case graph.HeadZeroOrOne:
		return bar, ring
	case graph.HeadOneOrMore:
		return crow, bar
	case graph.HeadZeroOrMore:
		return crow, ring
	}
	return "", ""
}

func (g *grid) pathLabels(p graph.Path, i int) {
	mark := func(c *Cell) { c.Path = i }
	if len(p.Label) > 0 {
		w := 0
		for _, l := range p.Label {
			w = max(w, layout.Width(l))
		}
		for k, line := range p.Label {
			y := p.LabelAt.Y + k
			for x := p.LabelAt.X - 1; x <= p.LabelAt.X+w; x++ {
				c := g.at(x, y)
				if c == nil || c.Box >= 0 {
					continue
				}
				if (c.Ink == InkEdge && c.Path == i) || c.Text == " " {
					g.put(x, y, " ", InkEdgeText).Path = i
				}
			}
			off := (w - layout.Width(line)) / 2
			g.text(p.LabelAt.X+off, y, p.LabelAt.X+w, line, InkEdgeText, mark)
		}
	}
	if p.HeadLabel != "" {
		g.text(p.HeadAt.X, p.HeadAt.Y, g.w, p.HeadLabel, InkEdgeText, mark)
	}
	if p.TailLabel != "" {
		g.text(p.TailAt.X, p.TailAt.Y, g.w, p.TailLabel, InkEdgeText, mark)
	}
}
