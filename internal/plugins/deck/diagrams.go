package deck

import (
	"fmt"
	"strings"

	"mdoffice/internal/core/diagram"
)

const (
	diagramsLimit = 64
	drawingLimit  = 2
)

type drawnDiagram struct {
	cells   [][]diagram.Cell
	ok      bool
	pending bool
}

func diagramKey(body []string, width, height int, o diagram.CellOptions) string {
	return fmt.Sprintf("%d\x00%d\x00%v\x00%v\x00%s", width, height, o.ASCII, o.Colours, strings.Join(body, "\n"))
}

func (p *Plugin) drawDiagram(body []string, width, height int, o diagram.CellOptions) ([][]diagram.Cell, bool) {
	key := diagramKey(body, width, height, o)
	if d, ok := p.diagrams[key]; ok {
		return d.cells, d.ok
	}
	if len(p.diagrams) >= diagramsLimit {
		for k, d := range p.diagrams {
			if !d.pending {
				delete(p.diagrams, k)
			}
		}
	}
	if diagram.Cheap(body) {
		cells, ok := diagram.FitCells(body, width, height, o)
		p.diagrams[key] = &drawnDiagram{cells: cells, ok: ok}
		return cells, ok
	}
	if p.drawing >= drawingLimit {
		return nil, false
	}
	p.drawing++
	entry := &drawnDiagram{pending: true}
	p.diagrams[key] = entry
	lines := append([]string(nil), body...)
	p.h.Go(func() any {
		cells, ok := diagram.FitCells(lines, width, height, o)
		return drawnDiagram{cells: cells, ok: ok}
	}, func(result any) {
		p.drawing--
		done := result.(drawnDiagram)
		entry.cells, entry.ok, entry.pending = done.cells, done.ok, false
		if p.diagrams[key] == nil {
			p.diagrams[key] = entry
		}
		p.pictureEpoch++
		p.h.Redraw()
	})
	return nil, false
}
