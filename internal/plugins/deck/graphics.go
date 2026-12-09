package deck

import (
	"image/color"

	"mdoffice/internal/plugins/deck/slide"
	"mdoffice/internal/ui/draw"
)

const (
	fallbackCellWidth  = 10
	fallbackCellHeight = 20
	maxPayloads        = 24
)

func (p *Plugin) graphicsOn() bool {
	if _, mono := p.h.ColorDepth(); mono {
		return false
	}
	caps := p.h.Graphics()
	return caps.Kitty || caps.Sixel
}

func (p *Plugin) cellPixels() (int, int) {
	caps := p.h.Graphics()
	w, h := caps.CellWidth, caps.CellHeight
	if w <= 0 || h <= 0 {
		return fallbackCellWidth, fallbackCellHeight
	}
	return w, h
}

func (v *presenter) drawPictures(c draw.Canvas, page *slide.Page, top int) {
	if page == nil || v.trans != nil || v.reveal != nil || !v.p.graphicsOn() {
		return
	}
	for _, pic := range page.PlacedPictures(v.step, v.scroll) {
		v.p.placePicture(c, pic, top)
	}
}

func (p *Plugin) placePicture(c draw.Canvas, pic slide.PlacedPicture, top int) {
	cw, ch := p.cellPixels()
	pw, ph := pic.Rect.W*cw, pic.Rect.H*ch
	bg := color.RGBA{R: pic.Background.R, G: pic.Background.G, B: pic.Background.B, A: 255}
	im := pic.Image
	id := im.ID(pw, ph, bg)
	r := pic.Rect
	r.Y += top
	c.Graphic(r, id, func() []byte {
		if data, ok := p.payloads[id]; ok {
			return data
		}
		data := im.PNG(pw, ph, bg)
		if len(p.payloads) >= maxPayloads {
			p.payloads = map[uint32][]byte{}
		}
		p.payloads[id] = data
		return data
	})
}
