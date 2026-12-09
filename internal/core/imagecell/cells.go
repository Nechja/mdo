package imagecell

import (
	"image/color"
	"math"
)

type Mode int

const (
	ModeTrueColor Mode = iota
	Mode256
	Mode16
	ModeText
)

const UpperHalf = "▀"

type Cell struct {
	Text         string
	FG, BG       color.RGBA
	HasFG, HasBG bool
}

func (im *Image) Fit(cols, rows int) (w, h int) { return Fit(im.w, im.h, cols, rows) }

func Fit(pw, ph, cols, rows int) (w, h int) {
	w, h, _ = fitPixels(pw, ph, cols, rows)
	return w, h
}

func fitPixels(pw, ph, cols, rows int) (w, h, pixelRows int) {
	if pw <= 0 || ph <= 0 || cols <= 0 || rows <= 0 {
		return 0, 0, 0
	}
	scale := math.Min(1, math.Min(float64(cols)/float64(pw), float64(2*rows)/float64(ph)))
	w = min(cols, max(1, int(math.Round(float64(pw)*scale))))
	pixelRows = min(2*rows, max(1, int(math.Round(float64(ph)*scale))))
	return w, (pixelRows + 1) / 2, pixelRows
}

func (im *Image) Cells(cols, rows int, mode Mode, bg color.RGBA) [][]Cell {
	w, h, pixelRows := fitPixels(im.w, im.h, cols, rows)
	if w == 0 {
		return nil
	}
	if mode == ModeText {
		return Placeholder("", "", w, h, false)
	}
	pix := im.scaleTo(w, pixelRows)
	out := make([][]Cell, h)
	for y := range h {
		row := make([]Cell, w)
		for x := range w {
			top := quantize(Blend(pix[2*y*w+x], bg), mode)
			bottom := bg
			if 2*y+1 < pixelRows {
				bottom = Blend(pix[(2*y+1)*w+x], bg)
			}
			bottom = quantize(bottom, mode)
			row[x] = Cell{Text: UpperHalf, FG: top, BG: bottom, HasFG: true, HasBG: true}
		}
		out[y] = row
	}
	return out
}

func Blend(c color.NRGBA, bg color.RGBA) color.RGBA {
	a := uint32(c.A)
	mix := func(f, b uint8) uint8 { return uint8((uint32(f)*a + uint32(b)*(255-a) + 127) / 255) }
	return color.RGBA{R: mix(c.R, bg.R), G: mix(c.G, bg.G), B: mix(c.B, bg.B), A: 255}
}

func quantize(c color.RGBA, mode Mode) color.RGBA {
	switch mode {
	case Mode256:
		return Palette256[Index256(c)]
	case Mode16:
		return Palette16[Index16(c)]
	}
	return c
}
