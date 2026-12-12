package editor

import (
	"testing"

	"mdoffice/internal/core/buffer"
	"mdoffice/internal/core/theme"
	"mdoffice/internal/plugin"
	"mdoffice/internal/ui/draw"
)

func TestTableHighlightsPreserveReadableContrast(t *testing.T) {
	table := "| **Item** | Amount |\n| --- | ---: |\n| Apples | 12 |\n"
	reg := theme.NewRegistry()
	themeIDs := []string{"gothic-girlz-dark", "solarized-dark", "rainbow-light", "high-contrast"}
	for _, id := range themeIDs {
		th := reg.GetOrDefault(id)
		r := newRig(t, table, 40, 6, func(c *Config) {
			c.LineNumbers = false
			c.Wrap = false
			c.HighlightCurrentLine = true
		})
		r.th = th
		brightBG := draw.Style{BG: draw.RGB(245, 240, 180)}
		darkBG := draw.Style{BG: draw.RGB(20, 20, 35)}
		r.e.SetHooks(Hooks{
			Decorate: func(line int) plugin.LineDecorations {
				if line == 2 {
					return plugin.LineDecorations{
						Spans: []plugin.SpanDecoration{
							{Start: 2, End: 8, Style: &brightBG},
							{Start: 11, End: 13, Style: &darkBG},
						},
					}
				}
				return plugin.LineDecorations{}
			},
		})

		checkRange := func(label string, row, from, to int, text string) {
			t.Helper()
			startX := r.e.metrics().textX
			for i := from; i < to && i < len(text); i++ {
				cell := r.frame.CellAt(startX+i, row)
				if cell.Text == "" || cell.Text == " " {
					continue
				}
				ratio := theme.Contrast(
					theme.RGB(cell.Style.FG.R, cell.Style.FG.G, cell.Style.FG.B),
					theme.RGB(cell.Style.BG.R, cell.Style.BG.G, cell.Style.BG.B),
				)
				if ratio < readableContrast {
					t.Fatalf("%s (%s) row %d col %d (%q): contrast %.2f < %.1f (fg=%+v bg=%+v)",
						id, label, row, i, cell.Text, ratio, readableContrast, cell.Style.FG, cell.Style.BG)
				}
			}
		}

		// Current line on header row (row 0) + background-only span decorations on row 2.
		r.buf.MoveTo(buffer.Pos{Line: 0, Col: 0}, false)
		r.draw()
		checkRange("current-line-header", 0, 0, len("| **Item** | Amount |"), "| **Item** | Amount |")
		checkRange("decorated-bright-cell", 2, 2, 8, "| Apples | 12 |")
		checkRange("decorated-dark-cell", 2, 11, 13, "| Apples | 12 |")

		// Selection across the entire table (header, delimiter pipes, and body).
		r.buf.SetSelection(buffer.Selection{Anchor: buffer.Pos{Line: 0, Col: 0}, Head: buffer.Pos{Line: 2, Col: 15}})
		r.draw()
		checkRange("selected-header", 0, 0, len("| **Item** | Amount |"), "| **Item** | Amount |")
		checkRange("selected-delim", 1, 0, len("| --- | ---: |"), "| --- | ---: |")
		checkRange("selected-body", 2, 0, len("| Apples | 12 |"), "| Apples | 12 |")
	}
}
