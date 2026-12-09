package deck

import (
	"fmt"

	"mdoffice/internal/core/theme"
	"mdoffice/internal/plugin"
	"mdoffice/internal/plugins/deck/slide"
	"mdoffice/internal/ui/draw"
)

type overviewState struct {
	selected int
	top      int
	reveal   bool
	grid     overviewGrid
}

type overviewGrid struct {
	columns       int
	cellW, cellH  int
	thumbW        int
	thumbH        int
	originX       int
	originY       int
	visibleHeight int
	count         int
}

const overviewGap = 2

func layoutOverview(width, height, count int) overviewGrid {
	g := overviewGrid{count: count, originY: 2}
	g.columns = min(max((width-2)/36, 1), 6)
	if width >= 44 {
		g.columns = max(g.columns, 2)
	}
	g.cellW = (width - 2 - (g.columns-1)*overviewGap) / g.columns
	g.thumbW = max(g.cellW-2, 4)
	g.thumbH = min(max(g.thumbW*9/32, 3), 10)
	g.visibleHeight = max(height-g.originY, 1)
	if limit := g.visibleHeight - 3; g.thumbH > limit {
		g.thumbH = max(limit, 1)
	}
	g.cellH = g.thumbH + 3
	g.originX = max(0, (width-(g.columns*g.cellW+(g.columns-1)*overviewGap))/2)
	return g
}

func (g overviewGrid) rows() int { return (g.count + g.columns - 1) / g.columns }

func (g overviewGrid) rowHeight() int { return g.cellH + 1 }

func (g overviewGrid) cell(index, top int) draw.Rect {
	col, row := index%g.columns, index/g.columns
	return draw.Rect{
		X: g.originX + col*(g.cellW+overviewGap), Y: g.originY + row*g.rowHeight() - top,
		W: g.cellW, H: g.cellH,
	}
}

func (g overviewGrid) at(x, y, top int) (int, bool) {
	if y < g.originY {
		return 0, false
	}
	for i := 0; i < g.count; i++ {
		if g.cell(i, top).Contains(x, y) {
			return i, true
		}
	}
	return 0, false
}

func (g overviewGrid) visibleRows() int {
	return max(1, (g.visibleHeight+1)/g.rowHeight())
}

func (g overviewGrid) maxTop() int {
	return max(0, g.rows()-g.visibleRows()) * g.rowHeight()
}

func (g overviewGrid) snap(top int) int {
	return min(max(top/g.rowHeight()*g.rowHeight(), 0), g.maxTop())
}

func (g overviewGrid) reveal(index, top int) int {
	row := index / g.columns
	first := g.snap(top) / g.rowHeight()
	if row < first {
		first = row
	}
	if row >= first+g.visibleRows() {
		first = row - g.visibleRows() + 1
	}
	return first * g.rowHeight()
}

func (v *presenter) openOverview() {
	v.mode = modeOverview
	v.trans = nil
	v.overview.selected = v.index
	v.overview.top = 0
	v.overview.reveal = true
}

func (v *presenter) closeOverview(pick bool) {
	v.mode = modeSlides
	if pick {
		v.index, v.step, v.scroll, v.notesScroll = v.overview.selected, 0, 0, 0
		v.remember(v.state())
	}
}

func (v *presenter) overviewKey(e plugin.KeyEvent) bool {
	st := v.state()
	g := v.overview.grid
	columns := max(g.columns, 1)
	selected := v.overview.selected
	switch e.Key {
	case "left":
		selected--
	case "right":
		selected++
	case "up":
		if selected-columns >= 0 {
			selected -= columns
		}
	case "down":
		if selected+columns < st.count() {
			selected += columns
		} else if selected/columns < (st.count()-1)/columns {
			selected = st.count() - 1
		}
	case "home":
		selected = 0
	case "end":
		selected = st.count() - 1
	case "pgup":
		selected -= columns * max(1, g.visibleHeight/max(g.rowHeight(), 1))
	case "pgdown":
		selected += columns * max(1, g.visibleHeight/max(g.rowHeight(), 1))
	case "enter", "space":
		v.closeOverview(true)
		return true
	case "esc":
		v.closeOverview(false)
		return true
	default:
		return v.overviewText(e)
	}
	v.overview.selected = min(max(selected, 0), st.count()-1)
	v.overview.reveal = true
	return true
}

func (v *presenter) overviewText(e plugin.KeyEvent) bool {
	switch e.Text {
	case "o", "O":
		v.closeOverview(false)
	case "q", "Q":
		v.exit()
	case "?", "h", "H":
		v.openHelp()
	case "t", "T":
		v.cycleTheme(1)
	default:
		return e.Text != ""
	}
	return true
}

func (v *presenter) overviewMouse(e plugin.MouseEvent) bool {
	g := v.overview.grid
	switch e.Action {
	case draw.MousePress:
		index, ok := g.at(e.X, e.Y, v.overview.top)
		switch {
		case e.Button == draw.ButtonRight:
			v.closeOverview(false)
		case ok && e.Button == draw.ButtonLeft:
			v.overview.selected = index
			v.closeOverview(true)
			v.fromOverview = true
		}
	case draw.MouseHover:
		if index, ok := g.at(e.X, e.Y, v.overview.top); ok {
			v.overview.selected = index
		}
	case draw.MouseWheel:
		v.overview.top = g.snap(v.overview.top + e.WheelY*g.rowHeight())
	default:
		return false
	}
	return true
}

func (v *presenter) drawOverview(c draw.Canvas, st *docState) {
	width, height := c.Size()
	g := layoutOverview(width, height, st.count())
	v.overview.grid = g
	v.overview.selected = min(max(v.overview.selected, 0), st.count()-1)
	v.overview.top = g.snap(v.overview.top)
	if v.overview.reveal {
		v.overview.top = g.reveal(v.overview.selected, v.overview.top)
		v.overview.reveal = false
	}
	title := c.StyleOn(theme.MDHeading2, theme.EditorBG).With(draw.Bold)
	muted := c.StyleOn(theme.TextMuted, theme.EditorBG)
	used := c.Text(2, 0, "Overview", title)
	c.Text(2+used+2, 0, fmt.Sprintf("%d of %d", v.overview.selected+1, st.count()), muted)
	hint := c.Icons().Label("Enter open · Esc back")
	if width >= 2+used+2+12+draw.TextWidth(hint)+2 {
		c.TextRight(width-2, 0, hint, muted)
	}
	v.drawStripe(c, 1)
	body := c.Sub(draw.Rect{Y: g.originY, W: width, H: g.visibleHeight})
	for i := 0; i < st.count(); i++ {
		r := g.cell(i, v.overview.top).Translate(0, -g.originY)
		if r.Bottom() <= 0 || r.Y >= g.visibleHeight {
			continue
		}
		v.drawThumbnail(body, st, i, r, g)
	}
	bar := draw.Scrollbar{Total: g.rows() * g.rowHeight(), Visible: g.visibleHeight, Offset: v.overview.top, WheelStep: g.rowHeight()}
	if bar.Needed() {
		bar.Draw(c, draw.Rect{X: width - 1, Y: g.originY, W: 1, H: g.visibleHeight}, func(offset int) {
			v.overview.top = g.snap(offset + g.rowHeight()/2)
		})
	}
}

func (v *presenter) drawStripe(c draw.Canvas, y int) {
	glyphs := slide.GlyphsFor(c.Icons())
	bg := c.StyleOn(theme.Text, theme.EditorBG).BG
	for x, col := range c.Theme().StripeGradient(c.Width()) {
		c.Set(x, y, glyphs.Progress, 1, draw.Style{FG: draw.FromThemeColor(col), BG: bg})
	}
}

func drawFrame(c draw.Canvas, r draw.Rect, g slide.Glyphs, st draw.Style) {
	if r.W < 2 || r.H < 2 {
		return
	}
	for x := r.X + 1; x < r.Right()-1; x++ {
		c.Set(x, r.Y, g.Horizontal, 1, st)
		c.Set(x, r.Bottom()-1, g.Horizontal, 1, st)
	}
	for y := r.Y + 1; y < r.Bottom()-1; y++ {
		c.Set(r.X, y, g.Vertical, 1, st)
		c.Set(r.Right()-1, y, g.Vertical, 1, st)
	}
	c.Set(r.X, r.Y, g.RoundTopLeft, 1, st)
	c.Set(r.Right()-1, r.Y, g.RoundTopRight, 1, st)
	c.Set(r.X, r.Bottom()-1, g.RoundBottomLeft, 1, st)
	c.Set(r.Right()-1, r.Bottom()-1, g.RoundBottomRight, 1, st)
}

func (v *presenter) drawThumbnail(c draw.Canvas, st *docState, index int, r draw.Rect, g overviewGrid) {
	glyphs := slide.GlyphsFor(c.Icons())
	selected := index == v.overview.selected
	current := index == v.index
	border := c.StyleOn(theme.Border, theme.EditorBG)
	label := c.StyleOn(theme.TextMuted, theme.EditorBG)
	number := label
	switch {
	case selected:
		border = c.StyleOn(theme.BorderFocused, theme.EditorBG).With(draw.Bold)
		label = c.Style(theme.PickerItemSelected)
		number = label
	case current:
		number = c.StyleOn(theme.MDHeading2, theme.EditorBG).With(draw.Bold)
		label = c.StyleOn(theme.Text, theme.EditorBG)
	}
	frame := draw.Rect{X: r.X, Y: r.Y, W: r.W, H: g.thumbH + 2}
	drawFrame(c, frame, glyphs, border)
	if page := v.p.page(st, index, g.thumbW, g.thumbH, true); page != nil {
		page.Draw(c.Sub(frame.Inset(1, 1)), 1<<20, 0)
	}
	labelRow := draw.Rect{X: r.X, Y: frame.Bottom(), W: r.W, H: 1}
	if selected {
		c.Fill(labelRow, label)
	}
	n := fmt.Sprintf("%d", index+1)
	used := c.Text(r.X+1, labelRow.Y, n, number.With(draw.Bold))
	c.TextTruncated(r.X+2+used, labelRow.Y, r.W-used-3, v.p.slideTitle(st, index), label)
}
