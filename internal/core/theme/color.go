package theme

import (
	"fmt"
	"math"
	"strings"
)

type Color struct {
	R, G, B uint8
	Set     bool
}

func RGB(r, g, b uint8) Color { return Color{R: r, G: g, B: b, Set: true} }

func Hex(s string) (Color, error) {
	h := strings.TrimPrefix(strings.TrimSpace(s), "#")
	if len(h) == 3 {
		h = string([]byte{h[0], h[0], h[1], h[1], h[2], h[2]})
	}
	if len(h) != 6 {
		return Color{}, fmt.Errorf("invalid color %q: want #rrggbb or #rgb", s)
	}
	var v [3]uint8
	for i := range 3 {
		hi, ok1 := hexDigit(h[2*i])
		lo, ok2 := hexDigit(h[2*i+1])
		if !ok1 || !ok2 {
			return Color{}, fmt.Errorf("invalid color %q: want #rrggbb or #rgb", s)
		}
		v[i] = hi<<4 | lo
	}
	return RGB(v[0], v[1], v[2]), nil
}

func MustHex(s string) Color {
	c, err := Hex(s)
	if err != nil {
		panic(err)
	}
	return c
}

func hexDigit(b byte) (uint8, bool) {
	switch {
	case b >= '0' && b <= '9':
		return b - '0', true
	case b >= 'a' && b <= 'f':
		return b - 'a' + 10, true
	case b >= 'A' && b <= 'F':
		return b - 'A' + 10, true
	}
	return 0, false
}

func (c Color) IsSet() bool { return c.Set }

func (c Color) RGB8() (r, g, b uint8) { return c.R, c.G, c.B }

func (c Color) RGBA() (r, g, b, a uint32) {
	if !c.Set {
		return 0, 0, 0, 0
	}
	return uint32(c.R) * 0x101, uint32(c.G) * 0x101, uint32(c.B) * 0x101, 0xffff
}

func (c Color) Hex() string {
	if !c.Set {
		return ""
	}
	return fmt.Sprintf("#%02x%02x%02x", c.R, c.G, c.B)
}

func (c Color) String() string {
	if !c.Set {
		return "none"
	}
	return c.Hex()
}

var srgbToLinearLUT [256]float64

func init() {
	for i := range srgbToLinearLUT {
		f := float64(i) / 255
		if f <= 0.04045 {
			srgbToLinearLUT[i] = f / 12.92
		} else {
			srgbToLinearLUT[i] = math.Pow((f+0.055)/1.055, 2.4)
		}
	}
}

func srgbToLinear(v uint8) float64 {
	return srgbToLinearLUT[v]
}

func linearToSRGB(f float64) uint8 {
	f = math.Min(1, math.Max(0, f))
	if f <= 0.0031308 {
		f *= 12.92
	} else {
		f = 1.055*math.Pow(f, 1/2.4) - 0.055
	}
	return uint8(math.Round(f * 255))
}

func (c Color) Luminance() float64 {
	return 0.2126*srgbToLinear(c.R) + 0.7152*srgbToLinear(c.G) + 0.0722*srgbToLinear(c.B)
}

func Contrast(a, b Color) float64 {
	la, lb := a.Luminance(), b.Luminance()
	if la < lb {
		la, lb = lb, la
	}
	return (la + 0.05) / (lb + 0.05)
}

func (c Color) oklab() (l, a, b float64) {
	r, g, bl := srgbToLinear(c.R), srgbToLinear(c.G), srgbToLinear(c.B)
	lc := math.Cbrt(0.4122214708*r + 0.5363325363*g + 0.0514459929*bl)
	mc := math.Cbrt(0.2119034982*r + 0.6806995451*g + 0.1073969566*bl)
	sc := math.Cbrt(0.0883024619*r + 0.2817188376*g + 0.6299787005*bl)
	return 0.2104542553*lc + 0.7936177850*mc - 0.0040720468*sc,
		1.9779984951*lc - 2.4285922050*mc + 0.4505937099*sc,
		0.0259040371*lc + 0.7827717662*mc - 0.8086757660*sc
}

func oklabToLinear(l, a, b float64) (r, g, bl float64) {
	lc := l + 0.3963377774*a + 0.2158037573*b
	mc := l - 0.1055613458*a - 0.0638541728*b
	sc := l - 0.0894841775*a - 1.2914855480*b
	lc, mc, sc = lc*lc*lc, mc*mc*mc, sc*sc*sc
	return 4.0767416621*lc - 3.3077115913*mc + 0.2309699292*sc,
		-1.2684380046*lc + 2.6097574011*mc - 0.3413193965*sc,
		-0.0041960863*lc - 0.7034186147*mc + 1.7076147010*sc
}

func (c Color) OKLCH() (l, ch, h float64) {
	l, a, b := c.oklab()
	ch = math.Hypot(a, b)
	if ch < 1e-4 {
		return l, 0, 0
	}
	h = math.Atan2(b, a) * 180 / math.Pi
	if h < 0 {
		h += 360
	}
	return l, ch, h
}

func FromOKLCH(l, ch, h float64) Color {
	l = math.Min(1, math.Max(0, l))
	if ch < 0 {
		ch = 0
	}
	rad := h * math.Pi / 180
	cos, sin := math.Cos(rad), math.Sin(rad)
	at := func(c float64) (r, g, b float64, ok bool) {
		r, g, b = oklabToLinear(l, c*cos, c*sin)
		const eps = 1e-4
		ok = r >= -eps && r <= 1+eps && g >= -eps && g <= 1+eps && b >= -eps && b <= 1+eps
		return
	}
	r, g, b, ok := at(ch)
	if !ok {
		lo, hi := 0.0, ch
		for range 22 {
			mid := (lo + hi) / 2
			if _, _, _, in := at(mid); in {
				lo = mid
			} else {
				hi = mid
			}
		}
		r, g, b, _ = at(lo)
	}
	return RGB(linearToSRGB(r), linearToSRGB(g), linearToSRGB(b))
}

func (c Color) Lighten(amount float64) Color {
	l, ch, h := c.OKLCH()
	return FromOKLCH(l+amount, ch, h)
}

func (c Color) Mix(o Color, t float64) Color {
	l1, a1, b1 := c.oklab()
	l2, a2, b2 := o.oklab()
	r, g, b := oklabToLinear(l1+(l2-l1)*t, a1+(a2-a1)*t, b1+(b2-b1)*t)
	return RGB(linearToSRGB(r), linearToSRGB(g), linearToSRGB(b))
}

func Distance(a, b Color) float64 {
	l1, a1, b1 := a.oklab()
	l2, a2, b2 := b.oklab()
	return math.Sqrt((l1-l2)*(l1-l2) + (a1-a2)*(a1-a2) + (b1-b2)*(b1-b2))
}

func (c Color) WithContrast(target float64, bgs ...Color) Color {
	if len(bgs) == 0 {
		return c
	}
	if len(bgs) == 1 {
		if Contrast(c, bgs[0]) >= target {
			return c
		}
		reqs := [1]contrastReq{{bgs[0], target}}
		return fitContrast(c, reqs[:])
	}
	reqs := make([]contrastReq, len(bgs))
	for i, bg := range bgs {
		reqs[i] = contrastReq{bg, target}
	}
	return fitContrast(c, reqs)
}

type contrastReq struct {
	bg  Color
	min float64
}

func fitContrast(c Color, reqs []contrastReq) Color {
	ok := func(x Color) bool {
		for _, r := range reqs {
			if Contrast(x, r.bg) < r.min {
				return false
			}
		}
		return true
	}
	if ok(c) {
		return c
	}
	l, ch, h := c.OKLCH()

	toward := func(end float64) (Color, float64, bool) {
		if !ok(FromOKLCH(end, 0, h)) {
			return Color{}, 0, false
		}
		lo, hi := 0.0, 1.0
		for range 20 {
			mid := (lo + hi) / 2
			if ok(FromOKLCH(l+(end-l)*mid, ch, h)) {
				hi = mid
			} else {
				lo = mid
			}
		}
		res := FromOKLCH(l+(end-l)*hi, ch, h)
		if !ok(res) {
			res = FromOKLCH(end, 0, h)
		}
		return res, hi * math.Abs(end-l), true
	}
	up, dUp, okUp := toward(1)
	down, dDown, okDown := toward(0)
	switch {
	case okUp && okDown:
		if dUp <= dDown {
			return up
		}
		return down
	case okUp:
		return up
	case okDown:
		return down
	}
	score := func(x Color) float64 {
		worst := math.Inf(1)
		for _, r := range reqs {
			worst = math.Min(worst, Contrast(x, r.bg)/r.min)
		}
		return worst
	}
	black, white := RGB(0, 0, 0), RGB(255, 255, 255)
	if score(white) >= score(black) {
		return white
	}
	return black
}
