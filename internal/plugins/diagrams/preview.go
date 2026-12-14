package diagrams

import (
	"mdoffice/internal/core/diagram/graph"
	"mdoffice/internal/core/diagram/render"
	"mdoffice/internal/core/theme"
	"mdoffice/internal/plugin"
	"mdoffice/internal/ui/draw"
)

func (p *Plugin) previewPicture(doc, start int, body []string, width int) *picture {
	shown, _ := p.previewFor(doc, start, body, max(1, width-previewIndent), previewMaxRows)
	return shown.fitted
}

func previewLayout(pic *picture) (rows, more int) {
	if pic == nil || len(pic.cells) == 0 {
		return 1, 0
	}
	rows = len(pic.cells)
	if rows > previewMaxRows {
		return previewMaxRows - 1, rows - (previewMaxRows - 1)
	}
	return rows, 0
}

func (p *Plugin) previewBlock(d plugin.Document, start int, body []string) plugin.Block {
	doc := d.ID()
	return plugin.Block{
		Rows: func(width int) int {
			rows, more := previewLayout(p.previewPicture(doc, start, body, width))
			if more > 0 {
				rows++
			}
			return rows
		},
		Draw: func(c draw.Canvas, first int) {
			pic := p.previewPicture(doc, start, body, c.Width())
			p.drawPreview(c, first, pic)
		},
		Mouse: func(e draw.MouseEvent, row int) bool {
			if e.Action == draw.MouseWheel {
				return false
			}
			if e.Action == draw.MousePress && e.Button == draw.ButtonLeft {
				if e.Clicks >= 2 {
					p.report(AppName, p.h.OpenView(d, viewID, start))
				} else if key := p.h.CommandKeys(editCommand); key != "" {
					p.h.SetStatusMessage("Double-click or " + key + " to edit diagram")
				} else {
					p.h.SetStatusMessage("Double-click to edit diagram")
				}
			}
			return true
		},
	}
}

func (p *Plugin) errorPreviewBlock(d plugin.Document, start int, problem graph.Problem) plugin.Block {
	message := formatProblem(problem)
	return plugin.Block{
		Rows: func(int) int { return 1 },
		Draw: func(c draw.Canvas, first int) {
			if first != 0 {
				return
			}
			st := c.Style(theme.DiagError)
			st.Underline = draw.UnderlineNone
			c.TextTruncated(previewIndent, 0, max(0, c.Width()-previewIndent), message, st)
		},
		Mouse: func(e draw.MouseEvent, row int) bool {
			if e.Action == draw.MouseWheel {
				return false
			}
			if e.Action == draw.MousePress && e.Button == draw.ButtonLeft && e.Clicks >= 2 {
				p.report(AppName, p.h.OpenView(d, viewID, start))
			}
			return true
		},
	}
}

func (p *Plugin) drawPreview(c draw.Canvas, first int, pic *picture) {
	muted := c.Style(theme.TextMuted)
	if pic == nil || len(pic.cells) == 0 {
		text := "drawing" + p.ellipsis()
		if pic != nil {
			text = "Nothing to draw"
			if notes := pic.scene.Notes; len(notes) > 0 {
				text = notes[0]
			}
		}
		if first == 0 {
			c.Text(previewIndent, 0, text, muted)
		}
		return
	}
	rows, more := previewLayout(pic)
	pal := newPalette(c.Theme(), theme.EditorBG, c.Monochrome())
	for y := 0; y < c.Height(); y++ {
		row := first + y
		if row == rows && more > 0 {
			c.Text(previewIndent, y, p.morePreview(more), muted)
			continue
		}
		if row >= rows {
			continue
		}
		x := previewIndent
		for _, cell := range trimRow(pic.cells[row], c.Width()-previewIndent) {
			if cell.Width == 0 && cell.Text == "" {
				continue
			}
			text, width := cell.Text, max(cell.Width, 1)
			if text == "" {
				text = " "
			}
			if cell.Ink != render.InkNone || cell.Filled {
				c.Set(x, y, text, width, pal.style(cell))
			}
			x += width
		}
	}
}
