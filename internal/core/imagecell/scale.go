package imagecell

import (
	"image"
	"image/color"
)

type premul struct{ r, g, b, a uint32 }

func boxScale(src image.Image, tw, th int) []color.NRGBA {
	b := src.Bounds()
	sw, sh := b.Dx(), b.Dy()
	out := make([]color.NRGBA, tw*th)
	if sw <= 0 || sh <= 0 || tw <= 0 || th <= 0 {
		return out
	}
	fetch := rowFetcher(src)
	row := make([]premul, sw)
	sums := make([]premul, tw)
	counts := make([]uint32, tw)
	xs := spans(sw, tw)
	ys := spans(sh, th)
	for ty := range th {
		clear(sums)
		clear(counts)
		for sy := ys[ty]; sy < ys[ty+1] || sy == ys[ty]; sy++ {
			fetch(row, b.Min.Y+sy)
			for tx := range tw {
				for sx := xs[tx]; sx < xs[tx+1] || sx == xs[tx]; sx++ {
					p := row[sx]
					s := &sums[tx]
					s.r += p.r
					s.g += p.g
					s.b += p.b
					s.a += p.a
					counts[tx]++
				}
			}
		}
		for tx := range tw {
			out[ty*tw+tx] = unpremul(sums[tx], counts[tx])
		}
	}
	return out
}

func spans(source, target int) []int {
	edges := make([]int, target+1)
	for i := range edges {
		edges[i] = min(source-1, i*source/target)
	}
	edges[target] = source
	for i := 1; i < target; i++ {
		edges[i] = max(edges[i], edges[i-1])
	}
	return edges
}

func unpremul(s premul, n uint32) color.NRGBA {
	if n == 0 || s.a == 0 {
		return color.NRGBA{}
	}
	a := (s.a + n/2) / n
	return color.NRGBA{
		R: uint8(min(255, (s.r*255+s.a/2)/s.a)),
		G: uint8(min(255, (s.g*255+s.a/2)/s.a)),
		B: uint8(min(255, (s.b*255+s.a/2)/s.a)),
		A: uint8(a),
	}
}

func rowFetcher(src image.Image) func(row []premul, y int) {
	b := src.Bounds()
	switch m := src.(type) {
	case *image.NRGBA:
		return func(row []premul, y int) {
			off := m.PixOffset(b.Min.X, y)
			for x := range row {
				p := m.Pix[off+x*4 : off+x*4+4 : off+x*4+4]
				a := uint32(p[3])
				row[x] = premul{uint32(p[0]) * a / 255, uint32(p[1]) * a / 255, uint32(p[2]) * a / 255, a}
			}
		}
	case *image.RGBA:
		return func(row []premul, y int) {
			off := m.PixOffset(b.Min.X, y)
			for x := range row {
				p := m.Pix[off+x*4 : off+x*4+4 : off+x*4+4]
				row[x] = premul{uint32(p[0]), uint32(p[1]), uint32(p[2]), uint32(p[3])}
			}
		}
	case *image.YCbCr:
		return func(row []premul, y int) {
			for x := range row {
				yi, ci := m.YOffset(b.Min.X+x, y), m.COffset(b.Min.X+x, y)
				r, g, bl := color.YCbCrToRGB(m.Y[yi], m.Cb[ci], m.Cr[ci])
				row[x] = premul{uint32(r), uint32(g), uint32(bl), 255}
			}
		}
	case *image.Paletted:
		palette := make([]premul, len(m.Palette))
		for i, c := range m.Palette {
			palette[i] = premulOf(c)
		}
		return func(row []premul, y int) {
			off := m.PixOffset(b.Min.X, y)
			for x := range row {
				if i := int(m.Pix[off+x]); i < len(palette) {
					row[x] = palette[i]
				} else {
					row[x] = premul{}
				}
			}
		}
	}
	return func(row []premul, y int) {
		for x := range row {
			row[x] = premulOf(src.At(b.Min.X+x, y))
		}
	}
}

func premulOf(c color.Color) premul {
	r, g, b, a := c.RGBA()
	return premul{r >> 8, g >> 8, b >> 8, a >> 8}
}
