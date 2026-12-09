package draw

import (
	"image/color"
	"math"
	"strconv"
	"strings"
	"sync"

	"github.com/charmbracelet/x/ansi"

	"mdoffice/internal/core/theme"
)

type Depth uint8

const (
	DepthTrue Depth = iota
	Depth256
	Depth16
)

type Mark struct {
	Attr      Attr
	Underline Underline
}

type OutputOptions struct {
	Monochrome bool
	Depth      Depth
	Marks      map[Color]Mark
	Surfaces   []Color
	Highlights []Color
	Dim        []Color
	Clear      []Color
}

type Output struct {
	mono   bool
	depth  Depth
	marks  map[Color]Mark
	bgs    map[Color]int
	dim    map[Color]bool
	clear  map[Color]bool
	mu     sync.Mutex
	styles map[outputKey]Style
}

type outputKey struct {
	style Style
	block bool
}

const (
	neutralChroma    = 0.04
	vividChroma      = 0.07
	hueStep          = 30.0
	bodyClarity      = 4.5
	dimClarity       = 3.0
	outputCacheLimit = 8192
)

func NewOutput(opts OutputOptions) *Output {
	o := &Output{mono: opts.Monochrome, depth: opts.Depth, marks: opts.Marks, dim: map[Color]bool{}, styles: map[outputKey]Style{}}
	if o.depth != DepthTrue {
		o.bgs = separateBackgrounds(o.depth, opts.Highlights, opts.Surfaces)
	}
	for _, c := range opts.Dim {
		o.dim[c] = true
	}
	if len(opts.Clear) > 0 {
		o.clear = map[Color]bool{}
		for _, c := range opts.Clear {
			o.clear[c] = c.Set
		}
	}
	return o
}

func (o *Output) Depth() Depth {
	if o == nil {
		return DepthTrue
	}
	return o.depth
}

func separateBackgrounds(depth Depth, distinct, surfaces []Color) map[Color]int {
	taken := map[int]bool{}
	for _, s := range surfaces {
		if s.Set {
			taken[nearestIndex(depth, s)] = true
		}
	}
	out := map[Color]int{}
	for _, c := range distinct {
		if !c.Set {
			continue
		}
		if _, done := out[c]; done {
			continue
		}
		if i := nearestIndex(depth, c); !taken[i] {
			out[c] = i
			continue
		}
		best, bestD := -1, math.Inf(1)
		for _, i := range candidates(depth) {
			if taken[i] {
				continue
			}
			if d := paletteDistance(c, indexColor(i)); d < bestD {
				best, bestD = i, d
			}
		}
		if best >= 0 {
			out[c] = best
		}
	}
	return out
}

func (o *Output) style(st Style, block bool) Style {
	if o == nil {
		return st
	}
	if m, ok := o.marks[st.BG]; ok && st.BG.Set {
		st.Attr |= m.Attr
		if m.Underline != UnderlineNone && st.Underline == UnderlineNone {
			st.Underline = m.Underline
		}
	}
	if o.clear[st.BG] {
		st.BG = Color{}
	}
	if o.depth == DepthTrue {
		return st
	}
	key := outputKey{st, block}
	o.mu.Lock()
	defer o.mu.Unlock()
	if out, ok := o.styles[key]; ok {
		return out
	}
	out := st
	bg := -1
	if st.BG.Set {
		if i, ok := o.bgs[st.BG]; ok {
			bg = i
		} else {
			bg = nearestIndex(o.depth, st.BG)
		}
		out.BG = indexed(bg)
	}
	if st.FG.Set {
		if bg >= 0 && !block {
			out.FG = indexed(fittedIndex(o.depth, st.FG, st.BG, indexColor(bg), o.dim[st.FG]))
		} else {
			out.FG = indexed(textIndex(o.depth, st.FG))
		}
	}
	if st.UL.Set {
		out.UL = indexed(nearestIndex(o.depth, st.UL))
	}
	if len(o.styles) >= outputCacheLimit {
		o.styles = map[outputKey]Style{}
	}
	o.styles[key] = out
	return out
}

func indexed(i int) Color { return Color{R: uint8(i), Set: true, index: true} }

func DownsamplePair(depth Depth, fg, bg Color) (Color, Color) {
	if depth == DepthTrue || !bg.Set || !fg.Set {
		return fg, bg
	}
	b := nearestIndex(depth, bg)
	f := fittedIndex(depth, fg, bg, indexColor(b), false)
	return indexColor(f), indexColor(b)
}

type distanceFunc func(c, cand Color) float64

func fittedIndex(depth Depth, fg, bg, onto Color, dim bool) int {
	want := clarityTier(contrast(fg, bg))
	if dim {
		want = math.Min(want, dimClarity)
	}
	for _, rank := range textRankings(depth, fg) {
		if i, ok := nearestBy(depth, fg, rank, func(cand Color) bool { return contrast(cand, onto) >= want }); ok {
			return i
		}
	}
	best, bestC := 0, 0.0
	for _, i := range candidates(depth) {
		if c := contrast(indexColor(i), onto); c > bestC {
			best, bestC = i, c
		}
	}
	return best
}

func textIndex(depth Depth, c Color) int {
	i, _ := nearestBy(depth, c, textRankings(depth, c)[0], nil)
	return i
}

func textRankings(depth Depth, c Color) []distanceFunc {
	switch {
	case isNeutral(c):
		return []distanceFunc{neutralDistance, paletteDistance}
	case depth == Depth16 && vivid(c):
		return []distanceFunc{hueDistance, paletteDistance}
	}
	return []distanceFunc{paletteDistance}
}

func nearestBy(depth Depth, c Color, dist distanceFunc, accept func(Color) bool) (int, bool) {
	best, bestD := -1, math.Inf(1)
	for _, i := range candidates(depth) {
		cand := indexColor(i)
		if accept != nil && !accept(cand) {
			continue
		}
		if d := dist(c, cand); d < bestD {
			best, bestD = i, d
		}
	}
	return best, best >= 0
}

func nearestIndex(depth Depth, c Color) int {
	dist := paletteDistance
	if isNeutral(c) {
		dist = neutralDistance
	}
	i, _ := nearestBy(depth, c, dist, nil)
	return i
}

var (
	candidates16  = func() []int { return seq(0, 16) }()
	candidates256 = func() []int { return seq(16, 256) }()
	paletteRGB    = func() [256]Color {
		var out [256]Color
		for i := range out {
			out[i] = fromColor(ansi.IndexedColor(i))
		}
		return out
	}()
)

func seq(from, to int) []int {
	out := make([]int, 0, to-from)
	for i := from; i < to; i++ {
		out = append(out, i)
	}
	return out
}

func candidates(depth Depth) []int {
	if depth == Depth16 {
		return candidates16
	}
	return candidates256
}

func indexColor(i int) Color { return paletteRGB[i] }

func fromColor(c color.Color) Color {
	r, g, b, _ := c.RGBA()
	return RGB(uint8(r>>8), uint8(g>>8), uint8(b>>8))
}

func toTheme(c Color) theme.Color { return theme.RGB(c.R, c.G, c.B) }

func contrast(a, b Color) float64 { return theme.Contrast(toTheme(a), toTheme(b)) }

func isNeutral(c Color) bool {
	_, ch, _ := toTheme(c).OKLCH()
	return ch < neutralChroma
}

func vivid(c Color) bool {
	_, ch, _ := toTheme(c).OKLCH()
	return ch >= vividChroma
}

func neutralDistance(c, cand Color) float64 {
	if !isNeutral(cand) {
		return math.Inf(1)
	}
	return paletteDistance(c, cand)
}

func hueDistance(c, cand Color) float64 {
	if !vivid(cand) {
		return math.Inf(1)
	}
	l1, _, h1 := toTheme(c).OKLCH()
	l2, _, h2 := toTheme(cand).OKLCH()
	return hueGap(h1, h2)/hueStep + 2*math.Abs(l1-l2)
}

func hueGap(a, b float64) float64 {
	d := math.Abs(a - b)
	if d > 180 {
		d = 360 - d
	}
	return d
}

func paletteDistance(a, b Color) float64 {
	l1, c1, h1 := toTheme(a).OKLCH()
	l2, c2, h2 := toTheme(b).OKLCH()
	hue := 2 * math.Sqrt(c1*c2) * math.Sin(hueGap(h1, h2)*math.Pi/360)
	dl, dc := 2*(l1-l2), c1-c2
	return math.Sqrt(dl*dl + dc*dc + hue*hue)
}

func writeIndexed(b *strings.Builder, base int, c Color) {
	i := int(c.R)
	switch {
	case base == 58:
		b.WriteString(";58:5:")
		b.WriteString(strconv.Itoa(i))
	case i < 8 && base != 0:
		b.WriteByte(';')
		b.WriteString(strconv.Itoa(base + i))
	case i < 16:
		b.WriteByte(';')
		b.WriteString(strconv.Itoa(base + 60 + i - 8))
	default:
		b.WriteByte(';')
		b.WriteString(strconv.Itoa(base + 8))
		b.WriteString(";5;")
		b.WriteString(strconv.Itoa(i))
	}
}

func blockElement(text string) bool {
	for _, r := range text {
		return r >= 0x2580 && r <= 0x259f
	}
	return false
}

func clarityTier(ratio float64) float64 {
	switch {
	case ratio >= bodyClarity:
		return bodyClarity
	case ratio >= dimClarity:
		return dimClarity
	}
	return ratio
}
