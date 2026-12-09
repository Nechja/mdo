package mathlines

import (
	"fmt"
	"strings"

	"mdoffice/internal/core/sheet"
	"mdoffice/internal/plugin"
	"mdoffice/internal/ui/draw"
	"mdoffice/internal/ui/widget"
)

type gridFind struct {
	input *widget.Input
	hits  []sheet.Ref
	at    int
}

func (g *gridView) openFind() {
	g.commitEdit()
	g.nameBox = nil
	input := widget.NewInput()
	input.SetValue(g.p.lastFind)
	input.SelectAll()
	g.finder = &gridFind{input: input, at: -1}
	g.findHits()
}

func (g *gridView) findHits() {
	f := g.finder
	f.hits, f.at = nil, -1
	query := strings.ToLower(strings.TrimSpace(f.input.Value()))
	if query == "" {
		return
	}
	for row := 0; row < g.sh.Rows(); row++ {
		for col := 0; col < g.sh.Columns(); col++ {
			ref := sheet.Ref{Col: col, Row: row}
			if strings.Contains(strings.ToLower(shownText(g.sh, ref)), query) {
				f.hits = append(f.hits, ref)
			}
		}
	}
}

func (g *gridView) findStep(step int) {
	f := g.finder
	if len(f.hits) == 0 {
		return
	}
	here := g.cur.Row*g.sh.Columns() + g.cur.Col
	order := func(i int) int { return f.hits[i].Row*g.sh.Columns() + f.hits[i].Col }
	pick := -1
	switch step {
	case 0:
		for i := range f.hits {
			if order(i) >= here {
				pick = i
				break
			}
		}
	case 1:
		for i := range f.hits {
			if order(i) > here {
				pick = i
				break
			}
		}
	default:
		for i := len(f.hits) - 1; i >= 0; i-- {
			if order(i) < here {
				pick = i
				break
			}
		}
		if pick < 0 {
			pick = len(f.hits) - 1
		}
	}
	if pick < 0 {
		pick = 0
	}
	f.at = pick
	g.moveTo(f.hits[pick], false)
}

func (g *gridView) findKey(e plugin.KeyEvent) bool {
	f := g.finder
	switch e.Key {
	case "esc":
		g.finder = nil
	case "enter", "down", "f3":
		g.findStep(1)
	case "shift+enter", "up", "shift+f3":
		g.findStep(-1)
	case "tab", "shift+tab":
	default:
		before := f.input.Value()
		if !f.input.HandleKey(e) {
			return e.Text != ""
		}
		if f.input.Value() != before {
			g.p.lastFind = f.input.Value()
			g.findHits()
			g.findStep(0)
		}
	}
	return true
}

func (g *gridView) findCount() string {
	f := g.finder
	switch {
	case strings.TrimSpace(f.input.Value()) == "":
		return "Enter: next · Esc: close"
	case len(f.hits) == 0:
		return "No matches"
	case f.at < 0:
		return fmt.Sprintf("%d matches", len(f.hits))
	}
	return fmt.Sprintf("%d of %d", f.at+1, len(f.hits))
}

func (g *gridView) drawFind(c draw.Canvas, st gridStyles, focused bool) {
	width := c.Width()
	label := "Find "
	x := c.Text(0, 0, label, st.barMuted.With(draw.Italic))
	count := g.findCount()
	room := width - x - draw.TextWidth(count) - 2
	if room < minHintWidth {
		room = width - x
	} else {
		c.TextRight(width, 0, count, st.barMuted)
	}
	g.finder.input.Draw(c.Sub(draw.Rect{X: x, W: max(0, room), H: 1}), focused)
}
