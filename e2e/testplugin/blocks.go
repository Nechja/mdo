package testplugin

import (
	"strconv"
	"strings"

	"mdoffice/internal/core/theme"
	"mdoffice/internal/plugin"
	"mdoffice/internal/ui/draw"
)

const blockMarker = "BLOCK:"

func (p *Plugin) registerBlocks() {
	p.h.AddDecorator(func(d plugin.Document, line int) plugin.LineDecorations {
		if !strings.HasPrefix(d.Buffer().Line(line), blockMarker) {
			return plugin.LineDecorations{}
		}
		return plugin.LineDecorations{Blocks: []plugin.Block{{
			Height: 2,
			Draw: func(c draw.Canvas, first int) {
				st := c.Style(theme.TextMuted)
				for y := 0; y < c.Height(); y++ {
					c.Text(2, y, "preview row "+strconv.Itoa(first+y), st)
				}
			},
			Mouse: func(e draw.MouseEvent, row int) bool {
				if e.Action == draw.MousePress {
					p.h.SetStatusMessage("block clicked row " + strconv.Itoa(row))
				}
				return true
			},
		}}}
	})
}
