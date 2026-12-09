package pixels

import (
	"errors"
	"math"
	"strings"

	"mdoffice/internal/core/theme"
)

type RGB = theme.Color

var ErrInvalidHex = errors.New("pixels: colour must look like #RGB or #RRGGBB")

func ParseHex(text string) (RGB, error) {
	digits := strings.TrimPrefix(strings.TrimSpace(text), "#")
	values := make([]uint8, 0, 6)
	for _, r := range digits {
		v, ok := hexDigit(r)
		if !ok || len(values) == 6 {
			return RGB{}, ErrInvalidHex
		}
		values = append(values, v)
	}
	switch len(values) {
	case 3:
		return theme.RGB(values[0]*17, values[1]*17, values[2]*17), nil
	case 6:
		return theme.RGB(values[0]<<4|values[1], values[2]<<4|values[3], values[4]<<4|values[5]), nil
	}
	return RGB{}, ErrInvalidHex
}

func hexDigit(r rune) (uint8, bool) {
	switch {
	case r >= '0' && r <= '9':
		return uint8(r - '0'), true
	case r >= 'a' && r <= 'f':
		return uint8(r-'a') + 10, true
	case r >= 'A' && r <= 'F':
		return uint8(r-'A') + 10, true
	}
	return 0, false
}

func Hex(c RGB) string {
	const digits = "0123456789ABCDEF"
	return string([]byte{
		'#',
		digits[c.R>>4], digits[c.R&15],
		digits[c.G>>4], digits[c.G&15],
		digits[c.B>>4], digits[c.B&15],
	})
}

func Blend(c, other RGB, amount float64) RGB {
	amount = math.Max(0, math.Min(1, amount))
	mix := func(a, b uint8) uint8 {
		return uint8(math.Round(float64(a) + (float64(b)-float64(a))*amount))
	}
	return theme.RGB(mix(c.R, other.R), mix(c.G, other.G), mix(c.B, other.B))
}

type oklab struct{ l, a, b float64 }

func linearChannel(v uint8) float64 {
	f := float64(v) / 255
	if f <= 0.04045 {
		return f / 12.92
	}
	return math.Pow((f+0.055)/1.055, 2.4)
}

func oklabOf(c RGB) oklab {
	r, g, b := linearChannel(c.R), linearChannel(c.G), linearChannel(c.B)
	l := math.Cbrt(0.4122214708*r + 0.5363325363*g + 0.0514459929*b)
	m := math.Cbrt(0.2119034982*r + 0.6806995451*g + 0.1073969566*b)
	s := math.Cbrt(0.0883024619*r + 0.2817188376*g + 0.6299787005*b)
	return oklab{
		0.2104542553*l + 0.7936177850*m - 0.0040720468*s,
		1.9779984951*l - 2.4285922050*m + 0.4505937099*s,
		0.0259040371*l + 0.7827717662*m - 0.8086757660*s,
	}
}

func Distance(c, other RGB) float64 {
	p, q := oklabOf(c), oklabOf(other)
	dl, da, db := p.l-q.l, p.a-q.a, p.b-q.b
	return math.Sqrt(dl*dl + da*da + db*db)
}

func NearestColour(target RGB, candidates []RGB) int {
	best, bestDistance := -1, math.Inf(1)
	for i, candidate := range candidates {
		if candidate == target {
			return i
		}
		if d := Distance(target, candidate); d < bestDistance {
			best, bestDistance = i, d
		}
	}
	return best
}
