package slide

import (
	"mdoffice/internal/core/texmath"
	"strings"

	"mdoffice/internal/core/buffer"
	"mdoffice/internal/core/markdown"
	"mdoffice/internal/core/theme"
	"mdoffice/internal/icons"
	"mdoffice/internal/ui/draw"
	"mdoffice/internal/ui/editor"
)

type glyph struct {
	text  string
	width int
	style draw.Style
	space bool
	brk   bool
}

type look struct {
	th     *theme.Theme
	icons  icons.Set
	g      Glyphs
	pal    Palette
	bg     draw.Color
	paper  draw.Color
	text   draw.Style
	muted  draw.Style
	codeBG draw.Color
}

func newLook(th *theme.Theme, set icons.Set, pal Palette) *look {
	k := &look{th: th, icons: set, g: GlyphsFor(set), pal: pal}
	k.paper = draw.FromThemeColor(paperOf(th))
	k.bg = draw.FromThemeColor(pal.Base())
	k.text = k.on(theme.Text)
	k.muted = k.on(theme.TextMuted)
	k.codeBG = draw.FromThemeColor(th.Style(theme.MDCodeBlock).BG)
	if !k.codeBG.Set || k.codeBG == k.bg || pal.Flipped() {
		k.codeBG = k.bg.Mix(k.text.FG, 0.08)
	}
	return k
}

func (k *look) on(r theme.Role) draw.Style {
	st := draw.FromTheme(k.th.On(r, theme.EditorBG))
	if !k.pal.Custom {
		return st
	}
	st.FG = draw.FromThemeColor(k.pal.Role(r))
	if !st.BG.Set || st.BG == k.paper {
		st.BG = k.bg
	}
	return st
}

func (k *look) fit(c draw.Color, target float64) draw.Color {
	if !k.pal.Custom || !c.Set {
		return c
	}
	return draw.FromThemeColor(k.pal.Fit(theme.RGB(c.R, c.G, c.B), target))
}

func (k *look) fg(r theme.Role) draw.Style {
	return draw.Style{FG: k.on(r).FG, BG: k.bg}
}

func (k *look) runStyle(r Run, base draw.Style) draw.Style {
	st := editor.SpanStyle(k.th, markdown.Span{Kind: r.Kind, Flags: r.Flags}, markdown.Info{}, base)
	if !st.BG.Set || k.pal.Custom && st.BG == k.paper {
		st.BG = base.BG
	}
	if k.pal.Custom && st.BG == base.BG && st.FG != base.FG {
		st.FG = k.fit(st.FG, 4.5)
	}
	if st.UL.Set && k.pal.Custom {
		st.UL = k.fit(st.UL, 3)
	}
	return st
}

var superscripts = map[rune]string{'0': "⁰", '1': "¹", '2': "²", '3': "³", '4': "⁴", '5': "⁵", '6': "⁶", '7': "⁷", '8': "⁸", '9': "⁹"}

func (k *look) footnoteMark(label string) string {
	if k.g.Blocks {
		var b strings.Builder
		for _, r := range label {
			s, ok := superscripts[r]
			if !ok {
				return "[" + label + "]"
			}
			b.WriteString(s)
		}
		return b.String()
	}
	return "[" + label + "]"
}

func textGlyphs(text string, st draw.Style) []glyph {
	var out []glyph
	buffer.EachCluster(text, func(start, end, width int) bool {
		cluster := text[start:end]
		switch {
		case cluster == "\t" || cluster == "\n" || cluster == "\r":
			cluster, width = " ", 1
		case !buffer.Renderable(cluster) || width == 0:
			return true
		}
		out = append(out, glyph{text: cluster, width: width, style: st, space: cluster == " "})
		return true
	})
	return out
}

func (k *look) runGlyphs(runs []Run, base draw.Style) []glyph {
	var out []glyph
	for _, r := range runs {
		if r.Break {
			out = append(out, glyph{brk: true})
			continue
		}
		st := k.runStyle(r, base)
		switch {
		case r.Image():
			out = append(out, textGlyphs(k.icons.Glyph(icons.Image)+" ", st)...)
			out = append(out, textGlyphs(r.Text, st)...)
		case r.Kind == markdown.KindFootnote:
			out = append(out, textGlyphs(k.footnoteMark(r.Text), st)...)
		case r.Kind == markdown.KindMath:
			out = append(out, textGlyphs(texmath.Unicode(r.Text), st)...)
		default:
			out = append(out, textGlyphs(r.Text, st)...)
		}
	}
	return out
}

func glyphsWidth(gs []glyph) int {
	w := 0
	for _, g := range gs {
		w += g.width
	}
	return w
}

func trimGlyphs(gs []glyph) []glyph {
	for len(gs) > 0 && gs[0].space {
		gs = gs[1:]
	}
	for len(gs) > 0 && gs[len(gs)-1].space {
		gs = gs[:len(gs)-1]
	}
	return gs
}

func wrapGlyphs(gs []glyph, width int) [][]glyph {
	width = max(width, 2)
	var lines [][]glyph
	var cur []glyph
	curW, lastBreak := 0, -1
	push := func(line []glyph) {
		lines = append(lines, trimGlyphs(line))
	}
	for _, g := range gs {
		if g.brk {
			push(cur)
			cur, curW, lastBreak = nil, 0, -1
			continue
		}
		if g.space && len(cur) == 0 {
			continue
		}
		for curW+g.width > width && len(cur) > 0 {
			if lastBreak > 0 {
				rest := append([]glyph(nil), cur[lastBreak:]...)
				push(cur[:lastBreak])
				cur = trimGlyphs(rest)
			} else {
				push(cur)
				cur = nil
			}
			curW, lastBreak = glyphsWidth(cur), -1
		}
		if g.space && len(cur) == 0 {
			continue
		}
		if len(cur) > 0 && !g.space && (g.width == 2 || cur[len(cur)-1].width == 2) {
			lastBreak = len(cur)
		}
		cur = append(cur, g)
		curW += g.width
		if g.space {
			lastBreak = len(cur)
		}
	}
	if len(trimGlyphs(cur)) > 0 {
		push(cur)
	}
	return lines
}

func truncateGlyphs(gs []glyph, width int, ellipsis string, st draw.Style) []glyph {
	if glyphsWidth(gs) <= width {
		return gs
	}
	tail := textGlyphs(ellipsis, st)
	budget := width - glyphsWidth(tail)
	var out []glyph
	used := 0
	for _, g := range gs {
		if used+g.width > budget {
			break
		}
		out = append(out, g)
		used += g.width
	}
	if len(out) > 0 {
		tail[0].style = draw.Style{FG: st.FG, BG: out[len(out)-1].style.BG}
	}
	if budget < 0 {
		return nil
	}
	return append(out, tail...)
}

type Row struct {
	Cells    []draw.Cell
	Step     int
	Split    int
	Step2    int
	Splits   []ColumnStep
	Fill     draw.Color
	FullFlag bool
	rule     bool
	focus    *focus
}

func (r Row) Shows(step int) bool {
	if r.Step <= step || r.Split > 0 && r.Step2 <= step {
		return true
	}
	for _, s := range r.Splits {
		if s.Step <= step {
			return true
		}
	}
	return false
}

func (r Row) Reveals(step int) bool {
	if r.Step == step || r.Split > 0 && r.Step2 == step {
		return true
	}
	for _, s := range r.Splits {
		if s.Step == step {
			return true
		}
	}
	return false
}

type ColumnStep struct {
	X    int
	Step int
}

func blankRow(width, step int) Row {
	return Row{Cells: make([]draw.Cell, width), Step: step, Step2: step}
}

func putGlyphs(cells []draw.Cell, x int, gs []glyph) int {
	for _, g := range gs {
		if x < 0 || x+g.width > len(cells) {
			break
		}
		cells[x] = draw.Cell{Text: g.text, Width: uint8(g.width), Style: g.style}
		if g.width == 2 {
			cells[x+1] = draw.Cell{}
		}
		x += g.width
	}
	return x
}

func alignOffset(width, used int, align Align) int {
	switch align {
	case AlignCenter:
		return max(0, (width-used)/2)
	case AlignRight:
		return max(0, width-used)
	}
	return 0
}

func lineRow(gs []glyph, width, indent int, align Align, step int) Row {
	row := blankRow(width, step)
	putGlyphs(row.Cells, indent+alignOffset(width-indent, glyphsWidth(gs), align), gs)
	return row
}

func rowExtent(cells []draw.Cell) (left, right int, ok bool) {
	left, right = -1, -1
	for x, c := range cells {
		if c.Width == 0 {
			continue
		}
		if left < 0 {
			left = x
		}
		right = x + int(c.Width)
	}
	return left, right, left >= 0
}

func rowsExtent(rows []Row) (left, right int, ok bool) {
	for _, r := range rows {
		l, rt, has := rowExtent(r.Cells)
		if !has {
			continue
		}
		if !ok || l < left {
			left = l
		}
		if !ok || rt > right {
			right = rt
		}
		ok = true
	}
	return left, right, ok
}
