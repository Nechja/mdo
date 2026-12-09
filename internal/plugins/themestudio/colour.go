package themestudio

import (
	"math"
	"strconv"
	"strings"

	"mdoffice/internal/core/theme"
)

type colourModel int

const (
	modelHSL colourModel = iota
	modelOKLCH
	modelCount
)

func (m colourModel) String() string {
	if m == modelOKLCH {
		return "OKLCH"
	}
	return "HSL"
}

type channel struct {
	label    string
	max      float64
	step     float64
	bigStep  float64
	wraps    bool
	decimals int
}

func (ch channel) format(v float64) string {
	return strconv.FormatFloat(v, 'f', ch.decimals, 64)
}

func (ch channel) limit() float64 {
	if ch.wraps {
		return ch.max - ch.step
	}
	return ch.max
}

func (ch channel) adjust(v, delta float64) float64 {
	v += delta
	if ch.wraps {
		v = math.Mod(v, ch.max)
		if v < 0 {
			v += ch.max
		}
		return v
	}
	return math.Min(ch.max, math.Max(0, v))
}

var hue = channel{label: "H", max: 360, step: 1, bigStep: 15, wraps: true}

var modelChannels = [modelCount][3]channel{
	modelHSL: {
		hue,
		{label: "S", max: 100, step: 1, bigStep: 10},
		{label: "L", max: 100, step: 1, bigStep: 10},
	},
	modelOKLCH: {
		{label: "L", max: 100, step: 1, bigStep: 10},
		{label: "C", max: 40, step: 0.5, bigStep: 5, decimals: 1},
		hue,
	},
}

func rgbToHSL(c theme.Color) (h, s, l float64) {
	r8, g8, b8 := c.RGB8()
	r, g, b := float64(r8)/255, float64(g8)/255, float64(b8)/255
	hi, lo := math.Max(r, math.Max(g, b)), math.Min(r, math.Min(g, b))
	l = (hi + lo) / 2
	d := hi - lo
	if d == 0 {
		return 0, 0, l * 100
	}
	s = d / (1 - math.Abs(2*l-1))
	switch hi {
	case r:
		h = math.Mod((g-b)/d, 6)
	case g:
		h = (b-r)/d + 2
	default:
		h = (r-g)/d + 4
	}
	h *= 60
	if h < 0 {
		h += 360
	}
	return h, s * 100, l * 100
}

func hslToRGB(h, s, l float64) theme.Color {
	s, l = s/100, l/100
	chroma := (1 - math.Abs(2*l-1)) * s
	sector := math.Mod(h, 360) / 60
	x := chroma * (1 - math.Abs(math.Mod(sector, 2)-1))
	var r, g, b float64
	switch int(sector) {
	case 0:
		r, g = chroma, x
	case 1:
		r, g = x, chroma
	case 2:
		g, b = chroma, x
	case 3:
		g, b = x, chroma
	case 4:
		r, b = x, chroma
	default:
		r, b = chroma, x
	}
	m := l - chroma/2
	to8 := func(v float64) uint8 { return uint8(math.Round(math.Min(1, math.Max(0, v+m)) * 255)) }
	return theme.RGB(to8(r), to8(g), to8(b))
}

func toChannels(m colourModel, c theme.Color) [3]float64 {
	var v [3]float64
	if m == modelOKLCH {
		l, ch, h := c.OKLCH()
		v = [3]float64{l * 100, ch * 100, h}
	} else {
		v[0], v[1], v[2] = rgbToHSL(c)
	}
	for i, ch := range modelChannels[m] {
		if ch.wraps {
			v[i] = ch.adjust(v[i], 0)
			continue
		}
		v[i] = math.Min(ch.max, math.Max(0, v[i]))
	}
	return v
}

func fromChannels(m colourModel, v [3]float64) theme.Color {
	if m == modelOKLCH {
		return theme.FromOKLCH(v[0]/100, v[1]/100, v[2])
	}
	return hslToRGB(v[0], v[1], v[2])
}

func readableOn(bg theme.Color) theme.Color {
	black, white := theme.RGB(0, 0, 0), theme.RGB(255, 255, 255)
	if theme.Contrast(black, bg) >= theme.Contrast(white, bg) {
		return black
	}
	return white
}

func flagColours() []theme.Color {
	seen := map[string]bool{}
	families := map[string]int{}
	for _, t := range theme.Builtins() {
		families[t.Family]++
	}
	var out []theme.Color
	for _, t := range theme.Builtins() {
		if families[t.Family] != 2 || !t.Dark || t.Collection != theme.CollectionPride {
			continue
		}
		for _, c := range t.Stripes() {
			if !seen[c.Hex()] {
				seen[c.Hex()] = true
				out = append(out, c)
			}
		}
	}
	return out
}

func minBodyContrast(t *theme.Theme) (ratio float64, ok bool) {
	ratio = math.Inf(1)
	for _, p := range theme.Pairings() {
		if p.Tier != theme.TierBody {
			continue
		}
		fg := t.Style(p.Role).FG
		if p.Underline {
			fg = t.Style(p.Role).UnderlineColor
		}
		bg := t.Style(p.On).BG
		if !fg.IsSet() || !bg.IsSet() {
			continue
		}
		ratio, ok = math.Min(ratio, theme.Contrast(fg, bg)), true
	}
	return ratio, ok
}

func parseColour(text string) (theme.Color, bool) {
	text = strings.TrimSpace(text)
	if c, err := theme.Hex(text); err == nil {
		return c, true
	}
	lower := strings.ToLower(text)
	open, shut := strings.IndexByte(lower, '('), strings.LastIndexByte(lower, ')')
	if open < 0 || shut < open || (lower[:open] != "rgb" && lower[:open] != "rgba") {
		return theme.Color{}, false
	}
	parts := strings.FieldsFunc(lower[open+1:shut], func(r rune) bool { return r == ',' || r == ' ' || r == '/' })
	if len(parts) < 3 || len(parts) > 4 {
		return theme.Color{}, false
	}
	var rgb [3]uint8
	for i := range rgb {
		part, percent := strings.CutSuffix(parts[i], "%")
		v, err := strconv.ParseFloat(part, 64)
		if percent {
			v = v * 255 / 100
		}
		if err != nil || v < 0 || v >= 255.5 {
			return theme.Color{}, false
		}
		rgb[i] = uint8(math.Round(v))
	}
	return theme.RGB(rgb[0], rgb[1], rgb[2]), true
}
