package imagecell

import (
	"bytes"
	"hash/fnv"
	"image"
	"image/color"
	"image/png"
	"math"
)

func (im *Image) PNG(w, h int, bg color.RGBA) []byte {
	if w <= 0 || h <= 0 || im.w <= 0 || im.h <= 0 {
		return nil
	}
	out := image.NewNRGBA(image.Rect(0, 0, w, h))
	pix := im.resample(w, h)
	for i, c := range pix {
		b := Blend(c, bg)
		out.Pix[i*4], out.Pix[i*4+1], out.Pix[i*4+2], out.Pix[i*4+3] = b.R, b.G, b.B, 0xFF
	}
	var buf bytes.Buffer
	if err := (&png.Encoder{CompressionLevel: png.BestSpeed}).Encode(&buf, out); err != nil {
		return nil
	}
	return buf.Bytes()
}

func (im *Image) resample(w, h int) []color.NRGBA {
	if w <= im.w && h <= im.h {
		return im.scaleTo(w, h)
	}
	if w >= im.w && h >= im.h {
		return im.bilinear(w, h)
	}
	if w < im.w {
		return FromImage(nrgbaPix(im.scaleTo(w, im.h), w, im.h)).bilinear(w, h)
	}
	return FromImage(nrgbaPix(im.scaleTo(im.w, h), im.w, h)).bilinear(w, h)
}

func nrgbaPix(pix []color.NRGBA, w, h int) *image.NRGBA {
	m := image.NewNRGBA(image.Rect(0, 0, w, h))
	for i, c := range pix {
		m.Pix[i*4], m.Pix[i*4+1], m.Pix[i*4+2], m.Pix[i*4+3] = c.R, c.G, c.B, c.A
	}
	return m
}

func (im *Image) bilinear(w, h int) []color.NRGBA {
	out := make([]color.NRGBA, w*h)
	sx := float64(im.w) / float64(w)
	sy := float64(im.h) / float64(h)
	for y := range h {
		fy := math.Max(0, (float64(y)+0.5)*sy-0.5)
		y0 := min(int(fy), im.h-1)
		y1 := min(y0+1, im.h-1)
		ty := fy - float64(y0)
		for x := range w {
			fx := math.Max(0, (float64(x)+0.5)*sx-0.5)
			x0 := min(int(fx), im.w-1)
			x1 := min(x0+1, im.w-1)
			tx := fx - float64(x0)
			out[y*w+x] = mix4(im.At(x0, y0), im.At(x1, y0), im.At(x0, y1), im.At(x1, y1), tx, ty)
		}
	}
	return out
}

func mix4(a, b, c, d color.NRGBA, tx, ty float64) color.NRGBA {
	weights := [4]float64{(1 - tx) * (1 - ty), tx * (1 - ty), (1 - tx) * ty, tx * ty}
	var r, g, bl, al float64
	for i, p := range [4]color.NRGBA{a, b, c, d} {
		pa := float64(p.A) * weights[i]
		r += float64(p.R) * pa
		g += float64(p.G) * pa
		bl += float64(p.B) * pa
		al += pa
	}
	if al == 0 {
		return color.NRGBA{}
	}
	return color.NRGBA{
		R: uint8(math.Round(r / al)), G: uint8(math.Round(g / al)), B: uint8(math.Round(bl / al)),
		A: uint8(math.Round(al)),
	}
}

func (im *Image) contentHash() uint64 {
	im.hashOnce.Do(func() {
		h := fnv.New64a()
		var size [8]byte
		size[0], size[1], size[2], size[3] = byte(im.w), byte(im.w>>8), byte(im.w>>16), byte(im.w>>24)
		size[4], size[5], size[6], size[7] = byte(im.h), byte(im.h>>8), byte(im.h>>16), byte(im.h>>24)
		h.Write(size[:])
		row := make([]byte, 0, im.w*4)
		for y := range im.h {
			row = row[:0]
			for _, c := range im.pix[y*im.w : (y+1)*im.w] {
				row = append(row, c.R, c.G, c.B, c.A)
			}
			h.Write(row)
		}
		im.hash = h.Sum64()
	})
	return im.hash
}

func (im *Image) ID(w, h int, bg color.RGBA) uint32 {
	x := im.contentHash()
	for _, v := range []uint64{uint64(uint32(w)), uint64(uint32(h)), uint64(bg.R)<<16 | uint64(bg.G)<<8 | uint64(bg.B)} {
		x ^= v + 0x9e3779b97f4a7c15 + x<<6 + x>>2
		x *= 0xff51afd7ed558ccd
		x ^= x >> 33
	}
	id := uint32(x) ^ uint32(x>>32)
	if id == 0 {
		id = 1
	}
	return id
}
