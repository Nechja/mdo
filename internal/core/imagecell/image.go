package imagecell

import (
	"bytes"
	"errors"
	"fmt"
	"image"
	"image/color"
	_ "image/gif"
	_ "image/jpeg"
	_ "image/png"
	"io"
	"sync"
)

const (
	MaxFileBytes    = 64 << 20
	MaxSourcePixels = 64_000_000
	MaxSide         = 640
)

var (
	ErrTooLarge = errors.New("image is too large")
	ErrEmpty    = errors.New("image has no pixels")
)

type Image struct {
	w, h         int
	srcW, srcH   int
	format       string
	pix          []color.NRGBA
	transparency bool
	hashOnce     sync.Once
	hash         uint64
}

func Decode(r io.Reader) (*Image, error) {
	data, err := io.ReadAll(io.LimitReader(r, MaxFileBytes+1))
	if err != nil {
		return nil, err
	}
	if len(data) > MaxFileBytes {
		return nil, ErrTooLarge
	}
	return decodeBytes(data)
}

func DecodeConfig(r io.Reader) (w, h int, format string, err error) {
	cfg, format, err := image.DecodeConfig(r)
	return cfg.Width, cfg.Height, format, err
}

func decodeBytes(data []byte) (*Image, error) {
	cfg, _, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil {
		return nil, err
	}
	if cfg.Width <= 0 || cfg.Height <= 0 {
		return nil, ErrEmpty
	}
	if int64(cfg.Width)*int64(cfg.Height) > MaxSourcePixels {
		return nil, fmt.Errorf("%w: %d×%d", ErrTooLarge, cfg.Width, cfg.Height)
	}
	src, format, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, err
	}
	im := FromImage(src)
	im.format = format
	return im, nil
}

func FromImage(src image.Image) *Image {
	b := src.Bounds()
	sw, sh := b.Dx(), b.Dy()
	tw, th := shrink(sw, sh, MaxSide)
	im := &Image{w: tw, h: th, srcW: sw, srcH: sh, pix: boxScale(src, tw, th)}
	for _, p := range im.pix {
		if p.A != 0xFF {
			im.transparency = true
			break
		}
	}
	return im
}

func shrink(w, h, side int) (int, int) {
	if w <= side && h <= side {
		return w, h
	}
	if w >= h {
		return side, max(1, (h*side+w/2)/w)
	}
	return max(1, (w*side+h/2)/h), side
}

func (im *Image) Size() (w, h int) { return im.w, im.h }

func (im *Image) SourceSize() (w, h int) { return im.srcW, im.srcH }

func (im *Image) Format() string { return im.format }

func (im *Image) At(x, y int) color.NRGBA {
	if x < 0 || y < 0 || x >= im.w || y >= im.h {
		return color.NRGBA{}
	}
	return im.pix[y*im.w+x]
}

func (im *Image) scaleTo(tw, th int) []color.NRGBA {
	if tw == im.w && th == im.h {
		return im.pix
	}
	return boxScale(nrgbaView{im}, tw, th)
}

type nrgbaView struct{ im *Image }

func (v nrgbaView) ColorModel() color.Model { return color.NRGBAModel }

func (v nrgbaView) Bounds() image.Rectangle { return image.Rect(0, 0, v.im.w, v.im.h) }

func (v nrgbaView) At(x, y int) color.Color { return v.im.At(x, y) }
