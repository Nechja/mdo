package testplugin

import (
	"bytes"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"strings"

	"mdoffice/internal/plugin"
	"mdoffice/internal/ui/draw"
)

const (
	imageMarker = "IMAGE:"
	imageID     = 7
	imageCols   = 8
	imageRows   = 3
)

func testPicture() []byte {
	img := image.NewRGBA(image.Rect(0, 0, 16, 12))
	for y := range 12 {
		for x := range 16 {
			img.Set(x, y, color.RGBA{R: uint8(x * 16), G: uint8(y * 20), B: 200, A: 255})
		}
	}
	var b bytes.Buffer
	_ = png.Encode(&b, img)
	return b.Bytes()
}

func (p *Plugin) registerGraphics() {
	picture := testPicture()
	p.command("graphics-caps", "Report the Graphics Support", func() {
		g := p.h.Graphics()
		p.h.SetStatusMessage(fmt.Sprintf("graphics kitty %v sixel %v", g.Kitty, g.Sixel))
	})
	p.h.AddDecorator(func(d plugin.Document, line int) plugin.LineDecorations {
		if !strings.HasPrefix(d.Buffer().Line(line), imageMarker) {
			return plugin.LineDecorations{}
		}
		return plugin.LineDecorations{Blocks: []plugin.Block{{
			Height: imageRows,
			Draw: func(c draw.Canvas, first int) {
				c.Graphic(draw.Rect{Y: -first, W: imageCols, H: imageRows}, imageID, func() []byte { return picture })
			},
		}}}
	})
}
