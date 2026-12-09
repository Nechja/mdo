package slide

import (
	"mdoffice/internal/core/theme"
	"mdoffice/internal/ui/draw"
)

type insets struct {
	top, bottom, left, right int
}

type layer struct {
	k      *look
	pal    Palette
	width  int
	height int
	half   bool
	rows   []draw.Color
	halves []draw.Color
	decor  [][]draw.Cell
	under  [][]bool
	flag   []draw.Color
}

func stripeCount(pal Palette) int { return min(max(len(pal.BandColors), 1), 12) }

func edgeBandRows(pal Palette, g Glyphs, o Options) int {
	if !g.Blocks || o.Thumbnail || o.Height < 20 {
		return 1
	}
	return (stripeCount(pal) + 1) / 2
}

func sideWidth(pal Palette, o Options) int {
	n := stripeCount(pal)
	w := min(max(o.Width/4, n), 48)
	return max(n, w/n*n)
}

func insetsFor(pal Palette, g Glyphs, o Options) insets {
	var in insets
	gap := 1
	if o.Thumbnail {
		gap = 0
	}
	if pal.Bands&BandTop != 0 {
		in.top = edgeBandRows(pal, g, o) + gap
	}
	if pal.Bands&BandBottom != 0 {
		in.bottom = edgeBandRows(pal, g, o) + gap
	}
	n := stripeCount(pal)
	if o.Thumbnail {
		n = min(n, max(1, o.Width/12))
	}
	if pal.Bands&BandLeft != 0 {
		in.left = n + 2*gap
	}
	if pal.Bands&BandRight != 0 {
		in.right = n + 2*gap
	}
	if pal.Bands&BandSide != 0 {
		in.left = max(in.left, sideWidth(pal, o)+2*gap+1)
	}
	if in.left+in.right > o.Width/2 {
		in.left, in.right = min(in.left, o.Width/4), min(in.right, o.Width/4)
	}
	if in.top+in.bottom > o.Height/2 {
		in.top, in.bottom = min(in.top, o.Height/4), min(in.bottom, o.Height/4)
	}
	return in
}

func newLayer(k *look, pal Palette, o Options, in insets) *layer {
	if !pal.Custom && pal.Bands == 0 {
		return nil
	}
	l := &layer{k: k, pal: pal, width: o.Width, height: o.Height, half: k.g.Blocks && len(pal.Paper) > 1}
	for _, c := range k.th.StripeGradient(o.Width) {
		l.flag = append(l.flag, draw.FromThemeColor(c))
	}
	l.rows = make([]draw.Color, o.Height)
	l.halves = make([]draw.Color, 2*o.Height)
	for y := range l.rows {
		l.rows[y] = draw.FromThemeColor(pal.At((float64(y) + 0.5) / float64(o.Height)))
	}
	for y := range l.halves {
		l.halves[y] = draw.FromThemeColor(pal.At((float64(y) + 0.5) / float64(2*o.Height)))
	}
	if pal.Bands&^BandBanner != 0 {
		l.decor = make([][]draw.Cell, o.Height)
		l.under = make([][]bool, o.Height)
		for y := range l.decor {
			l.decor[y] = make([]draw.Cell, o.Width)
			l.under[y] = make([]bool, o.Width)
		}
		l.drawBands(o, in)
	}
	return l
}

func (l *layer) colorAt(y int) draw.Color {
	return l.rows[min(max(y, 0), len(l.rows)-1)]
}

func (l *layer) surface(y int) draw.Style {
	bg := l.colorAt(y)
	return draw.Style{FG: l.k.muted.FG, BG: bg}
}

func (l *layer) background(y int) draw.Cell {
	if l.half {
		top, bottom := l.halves[2*y], l.halves[2*y+1]
		if top != bottom {
			return draw.Cell{Text: halfBlocks[halfTop], Width: 1, Style: draw.Style{FG: top, BG: bottom}}
		}
	}
	return draw.Cell{Text: " ", Width: 1, Style: draw.Style{FG: l.k.text.FG, BG: l.colorAt(y)}}
}

func (l *layer) compose(x, y int, cell draw.Cell, row *Row, ok bool) draw.Cell {
	if l.decor != nil {
		if d := l.decor[y][x]; d.Width > 0 && (!ok || !l.under[y][x]) {
			return d
		}
	}
	fill := l.colorAt(y)
	if row != nil && row.FullFlag && x < len(l.flag) {
		text := halfBlocks[halfTop]
		if !l.k.g.Blocks {
			text = l.k.g.Rule
		}
		return draw.Cell{Text: text, Width: 1, Style: draw.Style{FG: l.flag[x], BG: fill}}
	}
	if row != nil && row.Fill.Set {
		fill = row.Fill
	}
	if ok {
		if cell.Style.BG == l.k.bg || !cell.Style.BG.Set {
			cell.Style.BG = fill
		}
		return cell
	}
	if row != nil && row.Fill.Set {
		return draw.Cell{Text: " ", Width: 1, Style: draw.Style{FG: l.k.text.FG, BG: row.Fill}}
	}
	return l.background(y)
}

func (l *layer) stripe(i int) draw.Color { return draw.FromThemeColor(l.pal.BandColor(i)) }

func (l *layer) put(x, y int, cell draw.Cell, under bool) {
	if y < 0 || y >= l.height || x < 0 || x >= l.width {
		return
	}
	l.decor[y][x] = cell
	l.under[y][x] = under
}

func (l *layer) solid(x, y int, c draw.Color, under bool) {
	l.put(x, y, draw.Cell{Text: " ", Width: 1, Style: draw.Style{FG: c, BG: c}}, under)
}

func (l *layer) drawBands(o Options, in insets) {
	n := stripeCount(l.pal)
	if l.pal.Bands&BandTop != 0 {
		l.edgeBand(0, edgeBandRows(l.pal, l.k.g, o), n)
	}
	if l.pal.Bands&BandBottom != 0 {
		rows := edgeBandRows(l.pal, l.k.g, o)
		l.edgeBand(l.height-rows, rows, n)
	}
	cols := n
	if o.Thumbnail {
		cols = min(n, max(1, o.Width/12))
	}
	if l.pal.Bands&BandLeft != 0 {
		l.verticalStripes(0, cols, n)
	}
	if l.pal.Bands&BandRight != 0 {
		l.verticalStripes(l.width-cols, cols, n)
	}
	if l.pal.Bands&BandSide != 0 {
		l.verticalStripes(0, min(sideWidth(l.pal, o), max(1, in.left-1)), n)
	}
	if l.pal.Bands&BandDiagonal != 0 {
		l.diagonal(o, n)
	}
}

func (l *layer) edgeBand(y0, rows, n int) {
	if rows == 1 && n > 1 && (!l.k.g.Blocks || l.height < 20) {
		for x := 0; x < l.width; x++ {
			l.horizontalCell(x, y0, x*n/max(l.width, 1))
		}
		return
	}
	for r := 0; r < rows; r++ {
		top, bottom := 2*r, 2*r+1
		for x := 0; x < l.width; x++ {
			st := draw.Style{FG: l.stripe(top), BG: l.stripe(bottom)}
			if bottom >= n {
				st.BG = l.colorAt(y0 + r)
			}
			l.put(x, y0+r, draw.Cell{Text: halfBlocks[halfTop], Width: 1, Style: st}, false)
		}
	}
}

func (l *layer) horizontalCell(x, y, i int) {
	if l.k.g.Blocks {
		l.put(x, y, draw.Cell{Text: halfBlocks[halfBoth], Width: 1, Style: draw.Style{FG: l.stripe(i), BG: l.colorAt(y)}}, false)
		return
	}
	l.solid(x, y, l.stripe(i), false)
}

func (l *layer) verticalStripes(x0, width, n int) {
	for y := 0; y < l.height; y++ {
		for x := 0; x < width; x++ {
			l.solid(x0+x, y, l.stripe(x*n/max(width, 1)), false)
		}
	}
}

func (l *layer) diagonal(o Options, n int) {
	start := max(3, min(l.height, l.width/2)/3)
	if o.Thumbnail {
		start = max(1, l.height/4)
	}
	for y := 0; y < l.height; y++ {
		for x := 0; x < l.width; x++ {
			u := (l.width-1-x)/2 + (l.height - 1 - y)
			if u < start || u >= start+n {
				continue
			}
			l.solid(x, y, l.stripe(u-start), true)
		}
	}
}

type focus struct {
	first int
	lit   []bool
	dim   draw.Color
	mark  draw.Color
	panel draw.Color
}

func (f *focus) restyle(st draw.Style, step int) draw.Style {
	g := step - f.first
	if g < 0 || len(f.lit) == 0 {
		return st
	}
	if g >= len(f.lit) {
		g = len(f.lit) - 1
	}
	if f.lit[g] {
		if st.BG == f.panel {
			st.BG = f.mark
		}
		return st
	}
	st.FG = st.FG.Mix(f.dim, 0.6)
	return st
}

func mixTheme(a, b draw.Color, t float64) draw.Color {
	return draw.FromThemeColor(theme.RGB(a.R, a.G, a.B).Mix(theme.RGB(b.R, b.G, b.B), t))
}
