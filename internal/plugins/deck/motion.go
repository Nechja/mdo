package deck

import (
	"math"

	"mdoffice/internal/plugins/deck/slide"
	"mdoffice/internal/ui/draw"
)

type cellSource func(x, y int) draw.Cell

type motion struct {
	spec    slide.Transition
	forward bool
	seed    uint64
	bg      draw.Color
	neon    []draw.Color
	blocks  bool
}

const (
	rainGlyphs  = "0123456789ABCDEF$#@%&*+=<>?/\\|{}[]"
	noiseGlyphs = "░▒▓"
)

func hash3(a, b, c, seed uint64) float64 {
	h := seed ^ 0x9e3779b97f4a7c15
	for _, v := range [3]uint64{a, b, c} {
		h ^= v + 0x9e3779b97f4a7c15 + (h << 6) + (h >> 2)
		h *= 0xbf58476d1ce4e5b9
		h ^= h >> 31
	}
	return float64(h>>11) / float64(1<<53)
}

func (m motion) hash(x, y, z int) float64 {
	return hash3(uint64(x), uint64(y), uint64(z), m.seed)
}

func blankCell(bg draw.Color) draw.Cell {
	return draw.Cell{Text: " ", Width: 1, Style: draw.Style{BG: bg}}
}

func glyphCell(c draw.Cell) bool {
	if c.Width == 0 || c.Text == " " || c.Text == "" {
		return false
	}
	return colorGap(c.Style.FG, c.Style.BG) > 40
}

func colorGap(a, b draw.Color) int {
	d := func(x, y uint8) int { return max(int(x)-int(y), int(y)-int(x)) }
	return d(a.R, b.R) + d(a.G, b.G) + d(a.B, b.B)
}

func fadeCell(c draw.Cell, amount float64) draw.Cell {
	if c.Style.BG.Set {
		c.Style.FG = c.Style.FG.Mix(c.Style.BG, amount)
	}
	return c
}

func (m motion) glyph(set string, a, b, z int) string {
	runes := []rune(set)
	return string(runes[int(m.hash(a, b, z)*float64(len(runes)))%len(runes)])
}

func (m motion) neonColor(i int) draw.Color {
	if len(m.neon) == 0 {
		return draw.RGB(0x39, 0xff, 0x88)
	}
	return m.neon[((i%len(m.neon))+len(m.neon))%len(m.neon)]
}

func (m motion) frame(w, h int, t float64, from, to cellSource, set func(x, y int, c draw.Cell)) {
	t = min(max(t, 0), 1)
	e := m.spec.Ease(t)
	set = keepWide(set)
	switch m.spec.Name {
	case "fade":
		m.crossfade(w, h, e, from, to, set)
	case "slide-left", "slide-right", "slide-up":
		m.slideFrame(w, h, e, from, to, set)
	case "dissolve":
		m.dissolve(w, h, e, from, to, set)
	case "zoom":
		m.zoom(w, h, e, from, to, set)
	case "typewriter":
		m.typewriter(w, h, t, from, to, set)
	case "matrix":
		m.matrix(w, h, t, from, to, set)
	case "hack":
		m.hack(w, h, t, from, to, set)
	case "glitch":
		m.glitch(w, h, t, from, to, set)
	default:
		m.wipe(w, h, e, from, to, set)
	}
}

func keepWide(set func(x, y int, c draw.Cell)) func(x, y int, c draw.Cell) {
	lastX, lastY, wide := -1, -1, false
	var bg draw.Color
	return func(x, y int, c draw.Cell) {
		follows := y == lastY && x == lastX+1 && wide
		lastX, lastY, wide = x, y, c.Width == 2
		switch {
		case follows:
			wide = false
			return
		case c.Width == 0:
			c = blankCell(bg)
		}
		bg = c.Style.BG
		set(x, y, c)
	}
}

func words(w, h int, src cellSource) func(x, y int) int {
	mid := make([]int, w*h)
	for y := 0; y < h; y++ {
		x := 0
		for x < w {
			end := x + 1
			if glyphCell(src(x, y)) {
				for end < w && (glyphCell(src(end, y)) || src(end, y).Width == 0 || end+1 < w && src(end, y).Text == " " && glyphCell(src(end+1, y))) {
					end++
				}
			}
			for i := x; i < end; i++ {
				mid[y*w+i] = (x + end - 1) / 2
			}
			x = end
		}
	}
	return func(x, y int) int {
		if x < 0 || y < 0 || x >= w || y >= h {
			return x
		}
		return mid[y*w+x]
	}
}

func each(w, h int, fn func(x, y int)) {
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			fn(x, y)
		}
	}
}

func (m motion) wipe(w, h int, e float64, from, to cellSource, set func(int, int, draw.Cell)) {
	band := float64(max(8, w/3))
	front := e * (float64(w) + band)
	each(w, h, func(x, y int) {
		position := float64(x)
		if !m.forward {
			position = float64(w - 1 - x)
		}
		local := min(1, max(0, (front-position)/band))
		if local < 0.5 {
			set(x, y, fadeCell(from(x, y), local*2))
			return
		}
		set(x, y, fadeCell(to(x, y), 2-local*2))
	})
}

func (m motion) crossfade(w, h int, e float64, from, to cellSource, set func(int, int, draw.Cell)) {
	each(w, h, func(x, y int) {
		a, b := from(x, y), to(x, y)
		bg := a.Style.BG.Mix(b.Style.BG, e)
		var c draw.Cell
		if e < 0.5 {
			c = a
			c.Style.FG = a.Style.FG.Mix(bg, e*2)
		} else {
			c = b
			c.Style.FG = b.Style.FG.Mix(bg, 2-e*2)
		}
		c.Style.BG = bg
		set(x, y, c)
	})
}

func (m motion) slideFrame(w, h int, e float64, from, to cellSource, set func(int, int, draw.Cell)) {
	if m.spec.Name == "slide-up" {
		shift := int(e * float64(h))
		each(w, h, func(x, y int) {
			sy := y + shift
			if !m.forward {
				sy = y - shift
			}
			switch {
			case sy >= 0 && sy < h:
				set(x, y, from(x, sy))
			case sy >= h:
				set(x, y, to(x, sy-h))
			default:
				set(x, y, to(x, sy+h))
			}
		})
		return
	}
	shift := int(e * float64(w))
	left := (m.spec.Name == "slide-left") == m.forward
	each(w, h, func(x, y int) {
		sx := x + shift
		if !left {
			sx = x - shift
		}
		switch {
		case sx >= 0 && sx < w:
			set(x, y, from(sx, y))
		case sx >= w:
			set(x, y, to(sx-w, y))
		default:
			set(x, y, to(sx+w, y))
		}
	})
}

func (m motion) dissolve(w, h int, e float64, from, to cellSource, set func(int, int, draw.Cell)) {
	const soft = 0.12
	reach := e * (1 + soft)
	word := words(w, h, to)
	each(w, h, func(x, y int) {
		r := m.hash(word(x, y), y, 1)
		switch {
		case r < reach-soft:
			set(x, y, to(x, y))
		case r < reach:
			set(x, y, fadeCell(to(x, y), 1-(reach-r)/soft))
		default:
			set(x, y, from(x, y))
		}
	})
}

func (m motion) zoom(w, h int, e float64, from, to cellSource, set func(int, int, draw.Cell)) {
	cx, cy := float64(w-1)/2, float64(h-1)/2
	radius := e * 1.15
	word := words(w, h, to)
	each(w, h, func(x, y int) {
		dx, dy := (float64(word(x, y))-cx)/max(cx, 1), (float64(y)-cy)/max(cy, 1)
		d := math.Hypot(dx, dy) / math.Sqrt2
		if d >= radius {
			set(x, y, fadeCell(from(x, y), min(1, e*0.8)))
			return
		}
		c := to(x, y)
		if edge := radius - d; edge < 0.08 {
			c = fadeCell(c, 1-edge/0.08)
		}
		set(x, y, c)
	})
}

func (m motion) typewriter(w, h int, t float64, from, to cellSource, set func(int, int, draw.Cell)) {
	const lead = 0.15
	if t < lead {
		each(w, h, func(x, y int) {
			a, b := from(x, y), to(x, y)
			k := t / lead
			c := fadeCell(a, k)
			c.Style.BG = a.Style.BG.Mix(b.Style.BG, k)
			set(x, y, c)
		})
		return
	}
	total := 0
	each(w, h, func(x, y int) {
		if glyphCell(to(x, y)) {
			total++
		}
	})
	shown := int((t - lead) / (1 - lead) * float64(total))
	n := 0
	cursor := false
	each(w, h, func(x, y int) {
		c := to(x, y)
		if !glyphCell(c) {
			set(x, y, c)
			return
		}
		switch {
		case n < shown:
			set(x, y, c)
		case n == shown && !cursor:
			cursor = true
			cur := blankCell(c.Style.BG)
			cur.Text = "▌"
			if !m.blocks {
				cur.Text = "_"
			}
			cur.Style.FG = m.neonColor(0)
			set(x, y, cur)
		default:
			set(x, y, blankCell(c.Style.BG))
		}
		n++
	})
}

func (m motion) matrix(w, h int, t float64, from, to cellSource, set func(int, int, draw.Cell)) {
	trail := float64(h/3 + 4)
	tick := int(t * 40)
	head0 := m.neonColor(0)
	white := draw.RGB(0xe8, 0xff, 0xf0)
	each(w, h, func(x, y int) {
		offset := m.hash(x, 0, 7) * 0.45
		speed := 0.8 + m.hash(x, 0, 9)*0.5
		head := (t - offset) / (1 - 0.45) * speed * (float64(h) + trail)
		fy := float64(y)
		switch {
		case fy < head-trail:
			set(x, y, to(x, y))
		case fy <= head:
			b := to(x, y)
			base := from(x, y).Style.BG.Mix(b.Style.BG, 0.5).Mix(draw.RGB(0, 0, 0), 0.4)
			k := (head - fy) / trail
			c := blankCell(base)
			if k > 0.8 && glyphCell(b) {
				c.Text, c.Width = b.Text, b.Width
			} else {
				c.Text = m.glyph(rainGlyphs, x, y, tick)
			}
			switch {
			case k < 0.06:
				c.Style.FG = white
				c.Style.Attr = draw.Bold
			default:
				c.Style.FG = head0.Mix(base, min(0.85, k*0.9))
			}
			set(x, y, c)
		default:
			set(x, y, fadeCell(from(x, y), min(0.7, t*0.9)))
		}
	})
}

func (m motion) hack(w, h int, t float64, from, to cellSource, set func(int, int, draw.Cell)) {
	tick := int(t * 30)
	each(w, h, func(x, y int) {
		lock := float64(x)/float64(max(w, 1))*0.62 + m.hash(x, y, 3)*0.3
		start := lock - 0.32
		a, b := from(x, y), to(x, y)
		switch {
		case t >= lock:
			set(x, y, b)
		case t < start:
			set(x, y, a)
		default:
			k := (t - start) / (lock - start)
			bg := a.Style.BG.Mix(b.Style.BG, k)
			if !glyphCell(a) && !glyphCell(b) {
				set(x, y, blankCell(bg))
				return
			}
			c := blankCell(bg)
			c.Text = m.glyph(rainGlyphs, x, y, tick)
			shade := m.neonColor(0)
			if m.hash(x, y, tick+1) < 0.12 {
				shade = m.neonColor(1)
			}
			c.Style.FG = shade.Mix(bg, (1-k)*0.55)
			if k > 0.8 {
				c.Style.FG, c.Style.Attr = shade.Mix(draw.RGB(0xff, 0xff, 0xff), 0.5), draw.Bold
			}
			set(x, y, c)
		}
	})
}

func (m motion) glitch(w, h int, t float64, from, to cellSource, set func(int, int, draw.Cell)) {
	src := from
	if t >= 0.5 {
		src = to
	}
	k := 1 - math.Abs(2*t-1)
	bucket := int(t * 14)
	cyan, magenta := m.neonColor(1), m.neonColor(2)
	for y := 0; y < h; y++ {
		tear := 0
		if m.hash(y, bucket, 11) < 0.3*k+0.05 {
			tear = int((m.hash(y, bucket, 12) - 0.5) * float64(w) * 0.16 * k)
		}
		noise := m.blocks && m.hash(y/2, bucket, 13) < 0.1*k
		for x := 0; x < w; x++ {
			sx := min(max(x+tear, 0), w-1)
			c := src(sx, y)
			if noise {
				n := blankCell(c.Style.BG)
				n.Text = m.glyph(noiseGlyphs, x, y, bucket)
				n.Style.FG = magenta.Mix(c.Style.BG, 0.35+0.4*m.hash(x, y, bucket))
				set(x, y, n)
				continue
			}
			if glyphCell(c) && m.hash(x, y, bucket+50) < 0.35*k {
				shade := cyan
				if m.hash(x, y, bucket+51) < 0.5 {
					shade = magenta
				}
				c.Style.FG = c.Style.FG.Mix(shade, 0.75)
			}
			set(x, y, c)
		}
	}
}
