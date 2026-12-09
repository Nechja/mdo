package render

import (
	"mdoffice/internal/core/diagram/graph"
	"mdoffice/internal/core/diagram/layout"
)

type borders struct {
	tl, tr, bl, br, h, v, hb string
}

var (
	squareU  = borders{"┌", "┐", "└", "┘", "─", "│", "─"}
	roundU   = borders{"╭", "╮", "╰", "╯", "─", "│", "─"}
	doubleU  = borders{"╔", "╗", "╚", "╝", "═", "║", "═"}
	dashedU  = borders{"┌", "┐", "└", "┘", "┄", "┆", "┄"}
	squareA  = borders{"+", "+", "+", "+", "-", "|", "-"}
	roundA   = borders{".", ".", "'", "'", "-", "|", "-"}
	doubleA  = borders{"#", "#", "#", "#", "=", "#", "="}
	dashedA  = borders{"+", "+", "+", "+", ".", ":", "."}
	actorU   = [3]string{"○", "╱│╲", "╱ ╲"}
	actorA   = [3]string{"o", "/|\\", "/ \\"}
	dividerU = [3]string{"├", "─", "┤"}
	dividerA = [3]string{"+", "-", "+"}
)

func (g *grid) borderSet(shape graph.Shape, role graph.BoxRole) borders {
	switch {
	case role == graph.RoleNote || shape == graph.ShapeNote:
		if g.ascii {
			return dashedA
		}
		return dashedU
	case shape == graph.ShapeDoubleCircle:
		if g.ascii {
			return doubleA
		}
		return doubleU
	case shape == graph.ShapeRect || shape == graph.ShapeSubroutine || shape == graph.ShapeActor || role == graph.RoleParticipant:
		if g.ascii {
			return squareA
		}
		return squareU
	}
	if g.ascii {
		return roundA
	}
	return roundU
}

func (g *grid) box(b graph.Box, index int) {
	r := b.Rect
	if r.W <= 0 || r.H <= 0 {
		return
	}
	borderInk, textInk := InkBorder, InkText
	if b.Role == graph.RoleNote || b.Shape == graph.ShapeNote {
		borderInk, textInk = InkNoteBorder, InkNoteText
	}
	filled := b.Style.Fill != ""
	for y := r.Y; y < r.Bottom(); y++ {
		for x := r.X; x < r.Right(); x++ {
			if c := g.put(x, y, " ", InkNone); c != nil {
				c.Box, c.Path, c.Frame = index, -1, -1
				c.Style = b.Style
				c.Filled = filled && x > r.X && x < r.Right()-1 && y > r.Y && y < r.Bottom()-1
			}
		}
	}
	put := func(x, y int, glyph string, ink Ink) {
		if c := g.put(x, y, glyph, ink); c != nil {
			c.Box = index
		}
	}
	if b.Role == graph.RoleActivation {
		glyph := "┃"
		if g.ascii {
			glyph = "#"
		}
		for y := r.Y; y < r.Bottom(); y++ {
			for x := r.X; x < r.Right(); x++ {
				put(x, y, glyph, InkActivation)
			}
		}
		return
	}
	switch b.Shape {
	case graph.ShapeStart:
		put(r.X, r.Y, pickASCII(g.ascii, "●", "*"), InkBorder)
		return
	case graph.ShapeEnd:
		put(r.X, r.Y, pickASCII(g.ascii, "◉", "@"), InkBorder)
		return
	case graph.ShapeFork:
		glyph := pickASCII(g.ascii, "━", "=")
		if r.H > r.W {
			glyph = pickASCII(g.ascii, "┃", "#")
		}
		for y := r.Y; y < r.Bottom(); y++ {
			for x := r.X; x < r.Right(); x++ {
				put(x, y, glyph, InkBorder)
			}
		}
		return
	case graph.ShapeActor:
		g.actor(b, index)
		return
	case graph.ShapeText:
		g.labelRows(b, index, r.Y, r.X, r.Right(), textInk)
		return
	}
	set := g.borderSet(b.Shape, b.Role)
	left, right, top, bottom := r.X, r.Right()-1, r.Y, r.Bottom()-1
	for x := left + 1; x < right; x++ {
		put(x, top, set.h, borderInk)
		put(x, bottom, set.hb, borderInk)
	}
	for y := top + 1; y < bottom; y++ {
		put(left, y, set.v, borderInk)
		put(right, y, set.v, borderInk)
	}
	put(left, top, set.tl, borderInk)
	put(right, top, set.tr, borderInk)
	put(left, bottom, set.bl, borderInk)
	put(right, bottom, set.br, borderInk)
	textTop, textLeft, textRight := top+1, left+1, right
	mid := top + (r.H-1)/2
	switch b.Shape {
	case graph.ShapeStadium, graph.ShapeCircle:
		for y := top + 1; y < bottom; y++ {
			put(left, y, "(", borderInk)
			put(right, y, ")", borderInk)
		}
	case graph.ShapeSubroutine:
		in := pickASCII(g.ascii, "│", "|")
		put(left+1, top, pickASCII(g.ascii, "┬", "+"), borderInk)
		put(right-1, top, pickASCII(g.ascii, "┬", "+"), borderInk)
		put(left+1, bottom, pickASCII(g.ascii, "┴", "+"), borderInk)
		put(right-1, bottom, pickASCII(g.ascii, "┴", "+"), borderInk)
		for y := top + 1; y < bottom; y++ {
			put(left+1, y, in, borderInk)
			put(right-1, y, in, borderInk)
		}
		textLeft, textRight = left+2, right-1
	case graph.ShapeDatabase:
		lid := [4]string{"│", "╰", "─", "╯"}
		if g.ascii {
			lid = [4]string{"|", "'", "-", "'"}
		}
		put(left+1, top+1, lid[1], borderInk)
		put(right-1, top+1, lid[3], borderInk)
		for x := left + 2; x < right-1; x++ {
			put(x, top+1, lid[2], borderInk)
		}
		textTop = top + 2
	case graph.ShapeDiamond:
		g.slanted(b, index, borderInk, 1, 1, true)
	case graph.ShapeHexagon:
		g.slanted(b, index, borderInk, 0, 0, true)
	case graph.ShapeParallelogram, graph.ShapeParallelogramAlt:
		g.parallelogram(b, index, borderInk, b.Shape == graph.ShapeParallelogramAlt)
		textLeft, textRight = left+2, right-1
	case graph.ShapeTrapezoid:
		put(left, top, " ", InkNone)
		put(right, top, " ", InkNone)
		put(left+1, top, pickASCII(g.ascii, "╱", "/"), borderInk)
		put(right-1, top, pickASCII(g.ascii, "╲", "\\"), borderInk)
	case graph.ShapeTrapezoidAlt:
		put(left, bottom, " ", InkNone)
		put(right, bottom, " ", InkNone)
		put(left+1, bottom, pickASCII(g.ascii, "╲", "\\"), borderInk)
		put(right-1, bottom, pickASCII(g.ascii, "╱", "/"), borderInk)
	case graph.ShapeAsymmetric:
		put(left, top, pickASCII(g.ascii, "╲", "\\"), borderInk)
		put(left, bottom, pickASCII(g.ascii, "╱", "/"), borderInk)
		for y := top + 1; y < bottom; y++ {
			put(left, y, " ", InkNone)
		}
		put(left, mid, ">", borderInk)
	}
	y := g.labelRows(b, index, textTop, textLeft, textRight, textInk)
	for _, section := range b.Sections {
		if y >= bottom {
			break
		}
		d := dividerU
		if g.ascii {
			d = dividerA
		}
		put(left, y, d[0], borderInk)
		put(right, y, d[2], borderInk)
		for x := left + 1; x < right; x++ {
			put(x, y, d[1], borderInk)
		}
		y++
		for _, row := range section {
			if y >= bottom {
				break
			}
			g.text(left+2, y, right, row, textInk, func(c *Cell) { c.Box = index; c.Style = b.Style })
			y++
		}
	}
}

func (g *grid) labelRows(b graph.Box, index, y, left, right int, ink Ink) int {
	inner := right - left
	rows := len(b.Label)
	if len(b.Sections) == 0 {
		free := b.Rect.Bottom() - 1 - y
		if b.Shape == graph.ShapeText {
			free = b.Rect.Bottom() - y
		}
		y += max(0, (free-rows)/2)
	}
	for _, line := range b.Label {
		w := layout.Width(line)
		x := left + max(0, (inner-w)/2)
		if (inner-w)%2 == 1 && b.Shape != graph.ShapeText {
			x = left + (inner-w+1)/2
		}
		g.text(x, y, right, line, ink, func(c *Cell) {
			c.Box = index
			c.Style = b.Style
			c.Filled = b.Style.Fill != "" && b.Shape != graph.ShapeText
		})
		y++
	}
	return y
}

func pickASCII(ascii bool, u, a string) string {
	if ascii {
		return a
	}
	return u
}

func (g *grid) slanted(b graph.Box, index int, ink Ink, inset, _ int, points bool) {
	r := b.Rect
	left, right, top, bottom := r.X, r.Right()-1, r.Y, r.Bottom()-1
	mid := top + (r.H-1)/2
	put := func(x, y int, glyph string, ink Ink) {
		if c := g.put(x, y, glyph, ink); c != nil {
			c.Box = index
		}
	}
	h := pickASCII(g.ascii, "─", "-")
	for x := left; x <= right; x++ {
		glyph := h
		if x < left+inset || x > right-inset {
			glyph = " "
		}
		put(x, top, glyph, ink)
		put(x, bottom, glyph, ink)
	}
	put(left+inset, top, pickASCII(g.ascii, "╱", "/"), ink)
	put(right-inset, top, pickASCII(g.ascii, "╲", "\\"), ink)
	put(left+inset, bottom, pickASCII(g.ascii, "╲", "\\"), ink)
	put(right-inset, bottom, pickASCII(g.ascii, "╱", "/"), ink)
	v := pickASCII(g.ascii, "│", "|")
	for y := top + 1; y < bottom; y++ {
		put(left, y, " ", InkNone)
		put(right, y, " ", InkNone)
		if y == mid {
			put(left, y, "<", ink)
			put(right, y, ">", ink)
			continue
		}
		put(left+inset, y, v, ink)
		put(right-inset, y, v, ink)
	}
}

func (g *grid) parallelogram(b graph.Box, index int, ink Ink, alt bool) {
	r := b.Rect
	left, right, top, bottom := r.X, r.Right()-1, r.Y, r.Bottom()-1
	put := func(x, y int, glyph string, ink Ink) {
		if c := g.put(x, y, glyph, ink); c != nil {
			c.Box = index
		}
	}
	slash := pickASCII(g.ascii, "╱", "/")
	if alt {
		slash = pickASCII(g.ascii, "╲", "\\")
	}
	h := pickASCII(g.ascii, "─", "-")
	for y := top; y <= bottom; y++ {
		for x := left; x <= right; x++ {
			put(x, y, " ", InkNone)
		}
	}
	shift := func(y int) int {
		switch {
		case y == top:
			return 2
		case y == bottom:
			return 0
		}
		return 1
	}
	for y := top; y <= bottom; y++ {
		s := shift(y)
		if alt {
			s = 2 - s
		}
		l, rr := left+s, right-2+s
		put(l, y, slash, ink)
		put(rr, y, slash, ink)
		if y == top || y == bottom {
			for x := l + 1; x < rr; x++ {
				put(x, y, h, ink)
			}
		}
	}
}

func (g *grid) actor(b graph.Box, index int) {
	r := b.Rect
	figure := actorU
	if g.ascii {
		figure = actorA
	}
	cx := r.X + r.W/2
	for k, row := range figure {
		w := layout.Width(row)
		g.text(cx-w/2, r.Y+k, r.Right(), row, InkBorder, func(c *Cell) { c.Box = index; c.Style = b.Style })
	}
	if len(b.Label) > 0 {
		w := layout.Width(b.Label[0])
		g.text(r.X+max(0, (r.W-w)/2), r.Y+3, r.Right(), b.Label[0], InkText, func(c *Cell) { c.Box = index; c.Style = b.Style })
	}
}

func (g *grid) frame(f graph.Frame, index int) {
	r := f.Rect
	if r.W < 2 || r.H < 2 {
		return
	}
	set := squareU
	div := "┄"
	if g.ascii {
		set, div = squareA, "-"
	}
	put := func(x, y int, glyph string, ink Ink) {
		if c := g.put(x, y, glyph, ink); c != nil {
			c.Frame = index
			c.Style = f.Style
		}
	}
	left, right, top, bottom := r.X, r.Right()-1, r.Y, r.Bottom()-1
	for x := left + 1; x < right; x++ {
		put(x, top, set.h, InkFrame)
		put(x, bottom, set.h, InkFrame)
	}
	for y := top + 1; y < bottom; y++ {
		put(left, y, set.v, InkFrame)
		put(right, y, set.v, InkFrame)
	}
	put(left, top, set.tl, InkFrame)
	put(right, top, set.tr, InkFrame)
	put(left, bottom, set.bl, InkFrame)
	put(right, bottom, set.br, InkFrame)
	if f.Title != "" {
		title := " " + f.Title + " "
		g.text(left+2, top, right-1, title, InkFrameTitle, func(c *Cell) { c.Frame = index })
	}
	for _, d := range f.Dividers {
		if d.Y <= top || d.Y >= bottom {
			continue
		}
		put(left, d.Y, pickASCII(g.ascii, "├", "+"), InkFrame)
		put(right, d.Y, pickASCII(g.ascii, "┤", "+"), InkFrame)
		for x := left + 1; x < right; x++ {
			put(x, d.Y, div, InkFrame)
		}
		if d.Label != "" {
			g.text(left+2, d.Y, right-1, " "+d.Label+" ", InkFrameTitle, func(c *Cell) { c.Frame = index })
		}
	}
}

func (g *grid) joints(s *graph.Scene) {
	if g.ascii || s.Kind == graph.Sequence {
		return
	}
	for _, p := range s.Paths {
		if p.Stroke == graph.StrokeInvisible || len(p.Points) == 0 {
			continue
		}
		cells := cellsOf(p.Points)
		ends := []graph.Point{cells[0]}
		heads := []graph.Head{p.Tail}
		if len(cells) > 1 {
			ends = append(ends, cells[len(cells)-1])
			heads = append(heads, p.Head)
		}
		for k, pt := range ends {
			if heads[k] != graph.HeadNone {
				continue
			}
			b, ok := boxSideBit(pt, s.Boxes)
			if !ok {
				continue
			}
			bx, by := pt.X, pt.Y
			switch b {
			case bitDown:
				by++
			case bitUp:
				by--
			case bitRight:
				bx++
			default:
				bx--
			}
			c := g.at(bx, by)
			if c == nil || c.Ink != InkBorder {
				continue
			}
			switch {
			case c.Text == "─" && b == bitDown:
				c.Text = "┴"
			case c.Text == "─" && b == bitUp:
				c.Text = "┬"
			case c.Text == "│" && b == bitRight:
				c.Text = "┤"
			case c.Text == "│" && b == bitLeft:
				c.Text = "├"
			}
		}
	}
}
