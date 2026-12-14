package pixels

import (
	"fmt"
	"strconv"

	px "mdoffice/internal/core/pixels"
	"mdoffice/internal/core/theme"
	"mdoffice/internal/icons"
	"mdoffice/internal/plugin"
	"mdoffice/internal/ui/draw"
)

const (
	railWidth             = 16
	rulerWidth            = 4
	compactWidth          = 64
	compactHeight         = 16
	swatchWidth           = 3
	swatchPitch           = 4
	swatchOutlineContrast = 1.5
	minThumbHeight        = 3
	currentSwatchX        = 7
	currentLabelX         = 11
	compactDetailWidth    = 24
)

type viewLayout struct {
	compact   bool
	header    draw.Rect
	options   draw.Rect
	rail      draw.Rect
	rulerTop  draw.Rect
	rulerLeft draw.Rect
	canvas    draw.Rect
	palette   draw.Rect
}

type hit struct {
	rect draw.Rect
	run  func(e plugin.MouseEvent)
	tip  string
}

func positive(r draw.Rect) draw.Rect {
	r.W, r.H = max(0, r.W), max(0, r.H)
	return r
}

func computeLayout(w, h int) viewLayout {
	l := viewLayout{compact: w < compactWidth || h < compactHeight}
	l.header = positive(draw.Rect{W: w, H: min(1, h)})
	l.options = positive(draw.Rect{Y: 1, W: w, H: min(1, h-1)})
	if l.compact {
		l.palette = positive(draw.Rect{Y: h - 1, W: w, H: min(1, h-2)})
		l.canvas = positive(draw.Rect{Y: 2, W: w, H: h - 3})
		return l
	}
	l.palette = draw.Rect{Y: h - 2, W: w, H: 2}
	l.rail = draw.Rect{Y: 2, W: railWidth, H: h - 4}
	left := railWidth + rulerWidth
	l.rulerTop = draw.Rect{X: left, Y: 2, W: w - left, H: 1}
	l.rulerLeft = draw.Rect{X: railWidth, Y: 3, W: rulerWidth, H: h - 5}
	l.canvas = draw.Rect{X: left, Y: 3, W: w - left, H: h - 5}
	return l
}

type chrome struct {
	surface, text, muted, selected draw.Style
	button, buttonOn, accent       draw.Style
	workspace                      draw.Style
}

func chromeOf(c draw.Canvas) chrome {
	surface := c.Style(theme.Sidebar)
	return chrome{
		surface:   surface,
		text:      c.StyleOn(theme.Text, theme.Sidebar),
		muted:     c.StyleOn(theme.TextMuted, theme.Sidebar),
		selected:  c.Style(theme.SidebarItemSelected),
		button:    c.Style(theme.Button),
		buttonOn:  c.Style(theme.ButtonFocused),
		accent:    c.Style(theme.StatusAccent),
		workspace: c.Style(theme.AppBG),
	}
}

func (v *canvasView) viewport() px.Viewport {
	return px.Viewport{X: v.origin.X, Y: v.origin.Y, Width: v.layout.canvas.W, Height: v.layout.canvas.H}
}

func (v *canvasView) visiblePixels() (width, height int) {
	zoom := max(1, v.zoom)
	return v.layout.canvas.W / zoom, v.layout.canvas.H * 2 / zoom
}

func (v *canvasView) settleViewport() {
	area := v.layout.canvas
	if area.Empty() {
		return
	}
	c := v.shown()
	if v.zoom == 0 {
		v.zoom = openingZoom(c.Width(), c.Height(), area.W, area.H)
		v.p.h.Redraw()
	}
	width, height := v.visiblePixels()
	v.origin.X = settleAxis(v.origin.X, c.Width(), max(1, width))
	v.origin.Y = settleAxis(v.origin.Y, c.Height(), max(1, height))
	if v.zoom == 1 {
		v.origin.Y &^= 1
	}
}

func (v *canvasView) Draw(c draw.Canvas, focused bool) {
	v.hits = v.hits[:0]
	v.layout = computeLayout(c.Width(), c.Height())
	v.screen = c.ScreenRect()
	v.settleViewport()
	ch := chromeOf(c)
	v.drawWorkspace(c, ch)
	v.drawRulers(c, ch)
	v.drawHeader(c, ch)
	v.drawOptions(c, ch)
	v.drawRail(c, ch)
	v.drawPalette(c, ch)
	v.drawFocus(c)
}

func (v *canvasView) onClick(r draw.Rect, run func(e plugin.MouseEvent)) {
	v.hits = append(v.hits, hit{rect: r, run: run})
}

func (v *canvasView) explainLast(tip string) {
	if len(v.hits) > 0 {
		v.hits[len(v.hits)-1].tip = tip
	}
}

func (v *canvasView) tipAt(x, y int) string {
	for i := len(v.hits) - 1; i >= 0; i-- {
		if v.hits[i].rect.Contains(x, y) {
			return v.hits[i].tip
		}
	}
	return ""
}

func themeRGB(c draw.Color) px.RGB { return theme.RGB(c.R, c.G, c.B) }

const (
	checkerEdge = 1.2
	checkerStep = 1.28
)

func drawContrast(a, b draw.Color) float64 {
	return theme.Contrast(theme.RGB(a.R, a.G, a.B), theme.RGB(b.R, b.G, b.B))
}

func mixUntil(from, ink, against draw.Color, ratio float64) draw.Color {
	for amount := 0.02; amount < 1; amount += 0.01 {
		if mixed := from.Mix(ink, amount); drawContrast(mixed, against) >= ratio {
			return mixed
		}
	}
	return ink
}

func checkerColours(c draw.Canvas) (light, dark px.RGB) {
	workspace := c.Style(theme.AppBG).BG
	ink := c.StyleOn(theme.Text, theme.EditorBG).FG
	near := mixUntil(workspace, ink, workspace, checkerEdge)
	far := mixUntil(near, ink, near, checkerStep)
	return themeRGB(far), themeRGB(near)
}

func checkerSize(zoom int) int {
	switch {
	case zoom >= 4:
		return 1
	case zoom >= 2:
		return 2
	}
	return 4
}

func (v *canvasView) previewMask() (*px.Mask, uint8) {
	bounds := v.composite().Bounds()
	colour := v.primary
	if v.tool == toolEraser {
		colour = v.composite().TransparentIndex()
	}
	if kind, ok := v.tool.shape(); ok {
		switch {
		case v.drag.kind == dragShape:
			return v.shapeOf(kind, v.drag.start, v.drag.last).Mask(bounds), v.drag.colour
		case v.anchor != nil:
			return v.shapeOf(kind, *v.anchor, v.anchoredEnd()).Mask(bounds), colour
		}
		return nil, 0
	}
	if v.tool.paints() && v.cursorShown && v.drag.kind == dragNone && !v.penDown {
		dab := px.Shape{Kind: px.LineShape, From: v.cursor, To: v.cursor, Brush: v.brush, Symmetry: v.symmetry}
		return dab.Mask(bounds), colour
	}
	return nil, 0
}

func (v *canvasView) cursorColour(c draw.Canvas, canvas *px.Canvas) px.RGB {
	under := themeRGB(c.Style(theme.EditorBG).BG)
	if entry, ok := canvas.Entry(canvas.At(v.cursor.X, v.cursor.Y)); ok && !entry.Transparent {
		under = entry.Colour
	}
	if luminance(under) > 0.5 {
		return px.RGB{}
	}
	return theme.RGB(0xFF, 0xFF, 0xFF)
}

func (v *canvasView) renderOptions(c draw.Canvas, canvas *px.Canvas) px.RenderOptions {
	light, dark := checkerColours(c)
	text := c.StyleOn(theme.Text, theme.EditorBG)
	o := px.RenderOptions{
		CheckerLight: light, CheckerDark: dark, CheckerSize: checkerSize(v.zoom),
		Grid: v.grid, GridColour: themeRGB(c.Style(theme.AppBG).BG),
		Selection:    v.selectionShown(),
		MarqueeLight: themeRGB(text.FG), MarqueeDark: themeRGB(text.BG), MarqueePhase: v.antsPhase,
		ShowHover: v.cursorShown, Hover: v.cursor, Crosshair: v.keyboardCursor && v.cursorShown && v.steered,
		CursorColour: v.cursorColour(c, canvas),
		AxisColour:   themeRGB(draw.FromThemeColor(c.Theme().Accent(0))),
	}
	if v.tool.usesBrush() {
		o.Symmetry = v.symmetry
	}
	if v.preview == nil {
		o.Preview, o.PreviewColour = v.previewMask()
	}
	return o
}

func (v *canvasView) drawWorkspace(c draw.Canvas, ch chrome) {
	area := v.layout.canvas
	if area.Empty() {
		return
	}
	c.Fill(area, ch.workspace)
	canvas := v.shown()
	options := v.renderOptions(c, canvas)
	if !options.Selection.Empty() {
		v.animateAnts()
	}
	sub := c.Sub(area)
	v.cells = px.RenderInto(v.cells, canvas, v.viewport(), v.zoom, options)
	for y, row := range v.cells {
		for x, cell := range row {
			if !cell.FG.Set && !cell.BG.Set {
				continue
			}
			st := ch.workspace
			if cell.BG.Set {
				st.BG = rgb(cell.BG.RGB)
			}
			if cell.FG.Set {
				st.FG = rgb(cell.FG.RGB)
			}
			sub.Set(x, y, string(cell.Rune), 1, st)
		}
	}
}

func rulerStep(zoom int) int {
	for _, step := range []int{1, 2, 4, 8, 16, 32} {
		if step*zoom >= 4 {
			return step
		}
	}
	return 32
}

func (v *canvasView) drawRulers(c draw.Canvas, ch chrome) {
	if v.layout.compact || v.layout.rulerTop.Empty() || v.layout.rulerLeft.Empty() {
		return
	}
	canvas := v.shown()
	step := rulerStep(v.zoom)
	marked := ch.selected
	c.Fill(draw.Rect{X: v.layout.rail.W, Y: v.layout.rulerTop.Y, W: rulerWidth, H: 1}, ch.surface)
	top := c.Sub(v.layout.rulerTop)
	top.Fill(top.Bounds(), ch.surface)
	width, _ := v.visiblePixels()
	for x := max(0, v.origin.X); x < canvas.Width() && x <= v.origin.X+width; x++ {
		cellX := (x - v.origin.X) * v.zoom
		if v.cursorShown && x == v.cursor.X {
			label := strconv.Itoa(x)
			top.Fill(draw.Rect{X: cellX, W: v.zoom, H: 1}, marked)
			top.Text(max(0, min(cellX, top.Width()-len(label))), 0, label, marked)
			continue
		}
		if x%step == 0 && !(v.cursorShown && absolute(x-v.cursor.X)*v.zoom < 4) {
			top.Text(cellX, 0, strconv.Itoa(x), ch.muted)
		}
	}
	left := c.Sub(v.layout.rulerLeft)
	left.Fill(left.Bounds(), ch.surface)
	previous := -1
	for row := 0; row < left.Height(); row++ {
		y := px.CellToPixel(v.viewport(), v.zoom, 0, row, px.TopHalf).Y
		if y < 0 || y >= canvas.Height() {
			continue
		}
		onCursor := v.cursorShown && v.cursor.Y >= y && v.cursor.Y < y+max(1, 2/v.zoom)
		switch {
		case onCursor:
			left.Fill(draw.Rect{Y: row, W: rulerWidth, H: 1}, marked)
			if y != previous {
				left.TextRight(rulerWidth-1, row, strconv.Itoa(v.cursor.Y), marked)
			}
		case y != previous && y%step == 0:
			left.TextRight(rulerWidth-1, row, strconv.Itoa(y), ch.muted)
		}
		previous = y
	}
}

func (v *canvasView) chip(c draw.Canvas, ch chrome, x, y, limit int, label string, on bool, run func()) int {
	width := draw.TextWidth(label) + 2
	if x+width > limit {
		return x
	}
	st := ch.button
	if on {
		st = ch.buttonOn
	}
	c.Fill(draw.Rect{X: x, Y: y, W: width, H: 1}, st)
	c.Text(x+1, y, label, st)
	if run != nil {
		v.onClick(draw.Rect{X: x, Y: y, W: width, H: 1}, func(e plugin.MouseEvent) {
			if e.Button == draw.ButtonLeft {
				run()
			}
		})
	}
	return x + width + 1
}

func (v *canvasView) label(c draw.Canvas, st draw.Style, x, y, limit int, text string) int {
	width := draw.TextWidth(text)
	if x+width > limit {
		return x
	}
	c.Text(x, y, text, st)
	return x + width + 1
}

func (v *canvasView) title() string {
	name := v.doc.Name()
	if v.siblings > 1 {
		name += fmt.Sprintf(" %s drawing %d of %d", v.p.h.Icons().Glyph(icons.Separator), v.ordinal+1, v.siblings)
	}
	return name
}

func (v *canvasView) drawHeader(c draw.Canvas, ch chrome) {
	bar := v.layout.header
	if bar.Empty() {
		return
	}
	c.Fill(bar, ch.surface)
	back := c.Icon(icons.ScrollLeft) + " Write"
	if v.layout.compact {
		back = c.Icon(icons.ScrollLeft)
	}
	x := v.chip(c, ch, 1, bar.Y, bar.W, back, false, v.backToWrite)
	right := v.drawZoomCluster(c, ch, v.layout.compact && x+v.toolBarWidth(c) > bar.W-v.zoomClusterWidth(false))
	if v.layout.compact {
		v.drawToolBar(c, ch, x, right)
		return
	}
	x += c.Text(x+1, bar.Y, c.Icon(icons.Pixels), ch.accent.WithBG(ch.surface.BG).WithFG(ch.selected.FG)) + 2
	drawn := c.TextTruncated(x, bar.Y, right-x-1, v.title(), ch.text.With(draw.Bold))
	if v.siblings > 1 && drawn > 0 {
		v.onClick(draw.Rect{X: x, Y: bar.Y, W: drawn, H: 1}, func(e plugin.MouseEvent) {
			if e.Button == draw.ButtonLeft {
				v.switchDrawing()
			}
		})
	}
}

func (v *canvasView) zoomLabels(minimal bool) ([]string, []func()) {
	if minimal {
		return []string{"-", "+"}, []func(){v.zoomOut, v.zoomIn}
	}
	return []string{"-", fmt.Sprintf("%s%d", v.times(), v.zoom), "+", "Fit"}, []func(){v.zoomOut, nil, v.zoomIn, v.zoomFit}
}

func (v *canvasView) zoomClusterWidth(minimal bool) int {
	labels, _ := v.zoomLabels(minimal)
	width := 0
	for _, label := range labels {
		width += draw.TextWidth(label) + 3
	}
	return width
}

func (v *canvasView) toolBarWidth(c draw.Canvas) int {
	width := 0
	for t := tool(0); t < toolCount; t++ {
		width += draw.TextWidth(toolGlyph(c.Icons(), t)) + 2
	}
	return width
}

func (v *canvasView) drawZoomCluster(c draw.Canvas, ch chrome, minimal bool) int {
	bar := v.layout.header
	labels, actions := v.zoomLabels(minimal)
	x := bar.W - v.zoomClusterWidth(minimal)
	if x < 6 {
		return bar.W
	}
	start := x
	for i, label := range labels {
		if actions[i] == nil {
			c.Text(x+1, bar.Y, label, ch.text)
			x += draw.TextWidth(label) + 3
			continue
		}
		x = v.chip(c, ch, x, bar.Y, bar.W, label, false, actions[i])
	}
	return start
}

func (v *canvasView) drawToolBar(c draw.Canvas, ch chrome, x, limit int) {
	y := v.layout.header.Y
	set := c.Icons()
	for t := tool(0); t < toolCount; t++ {
		glyph := toolGlyph(set, t)
		width := draw.TextWidth(glyph) + 2
		if x+width > limit {
			return
		}
		st := ch.text
		if t == v.tool {
			st = ch.selected
		}
		target := t
		c.Fill(draw.Rect{X: x, Y: y, W: width, H: 1}, st)
		c.Text(x+1, y, glyph, st)
		v.onClick(draw.Rect{X: x, Y: y, W: width, H: 1}, func(plugin.MouseEvent) { v.setTool(target) })
		x += width
	}
}

func (v *canvasView) drawRail(c draw.Canvas, ch chrome) {
	rail := v.layout.rail
	if rail.Empty() {
		return
	}
	c.Fill(rail, ch.surface)
	set := c.Icons()
	for t := tool(0); t < toolCount && int(t) < rail.H; t++ {
		y := rail.Y + int(t)
		st, hint := ch.text, ch.muted
		if t == v.tool {
			st = ch.selected
			hint = ch.selected
			c.Fill(draw.Rect{X: rail.X, Y: y, W: rail.W, H: 1}, st)
		}
		x := rail.X + 1 + c.Text(rail.X+1, y, toolGlyph(set, t), st) + 1
		c.TextTruncated(x, y, rail.W-x-3, toolSpecs[t].name, st)
		c.TextRight(rail.X+rail.W-1, y, toolSpecs[t].key, hint)
		target := t
		v.onClick(draw.Rect{X: rail.X, Y: y, W: rail.W, H: 1}, func(plugin.MouseEvent) { v.setTool(target) })
	}
	v.drawThumbnail(c, ch)
}

func (v *canvasView) drawThumbnail(c draw.Canvas, ch chrome) {
	rail := v.layout.rail
	top := int(toolCount) + 1
	rows := rail.H - top - 1
	if rows < minThumbHeight {
		return
	}
	c.Text(rail.X+1, rail.Y+top, "Preview", ch.muted)
	cells := v.thumbnail(rail.W-2, rows-1)
	if len(cells) == 0 {
		return
	}
	x0 := rail.X + (rail.W-len(cells[0]))/2
	for y, row := range cells {
		for x, cell := range row {
			st := ch.surface
			if cell.BG.Set {
				st.BG = rgb(cell.BG.RGB)
			}
			if cell.FG.Set {
				st.FG = rgb(cell.FG.RGB)
			}
			c.Set(x0+x, rail.Y+top+1+y, string(cell.Rune), 1, st)
		}
	}
}

func (v *canvasView) thumbnail(columns, rows int) [][]px.Cell {
	key := thumbKey{print: v.shown().Fingerprint(), columns: columns, rows: rows}
	if v.thumb == nil || key != v.thumbKey {
		v.thumb, v.thumbKey = px.Thumbnail(v.shown(), columns, rows), key
	}
	return v.thumb
}

func (v *canvasView) entryLabel(index uint8) string {
	entry, ok := v.shown().Entry(index)
	switch {
	case !ok:
		return ""
	case entry.Transparent:
		return string(entry.Key) + " erases"
	case entry.Name != "":
		return string(entry.Key) + " " + entry.Name
	}
	return string(entry.Key) + " " + hexLabel(entry.Colour)
}

func (v *canvasView) entryDetail(index uint8) string {
	entry, ok := v.shown().Entry(index)
	if !ok || entry.Transparent || entry.Name == "" {
		return v.entryLabel(index)
	}
	return string(entry.Key) + " " + entry.Name + " " + hexLabel(entry.Colour)
}

func (v *canvasView) needsOutline(index uint8, against draw.Color) bool {
	entry, ok := v.shown().Entry(index)
	return ok && !entry.Transparent && drawContrast(rgb(entry.Colour), against) < swatchOutlineContrast
}

func (v *canvasView) outlineSwatch(c draw.Canvas, ch chrome, x, y, width int, joined bool) {
	edge := draw.Style{FG: ch.muted.FG, BG: ch.surface.BG}
	left := "▕"
	if joined {
		left = "│"
	}
	if x > 0 {
		c.Set(x-1, y, left, 1, edge)
	}
	if x+width < c.Width() {
		c.Set(x+width, y, "▏", 1, edge)
	}
}

func (v *canvasView) swatchStyle(c draw.Canvas, index uint8, column int) draw.Style {
	entry, ok := v.shown().Entry(index)
	if !ok || entry.Transparent {
		light, dark := checkerColours(c)
		tone := light
		if column%2 == 1 {
			tone = dark
		}
		return draw.Style{FG: c.StyleOn(theme.Text, theme.EditorBG).FG, BG: rgb(tone)}
	}
	return draw.Style{FG: rgb(contrastOn(entry.Colour, c.Theme().MinContrast(theme.TierBody))), BG: rgb(entry.Colour)}
}

func (v *canvasView) drawSwatch(c draw.Canvas, x, y, width int, index uint8, text string) {
	for i := 0; i < width; i++ {
		c.Set(x+i, y, " ", 1, v.swatchStyle(c, index, i))
	}
	if text != "" {
		offset := (width - draw.TextWidth(text)) / 2
		for i, r := range []rune(text) {
			if r != ' ' {
				c.Set(x+offset+i, y, string(r), 1, v.swatchStyle(c, index, offset+i).With(draw.Bold))
			}
		}
	}
}

func (v *canvasView) swatchText(index uint8) string {
	entry, _ := v.shown().Entry(index)
	key := string(entry.Key)
	switch index {
	case v.primary:
		return "[" + key + "]"
	case v.secondary:
		return "(" + key + ")"
	}
	return " " + key + " "
}

func (v *canvasView) drawPalette(c draw.Canvas, ch chrome) {
	strip := v.layout.palette
	if strip.Empty() {
		return
	}
	c.Fill(strip, ch.surface)
	right := v.drawPaletteButtons(c, ch)
	count := v.shown().PaletteSize()
	left := 1
	if !v.layout.compact {
		left = v.paletteLeft(right, count)
	}
	visible := max(1, (right-left-2)/swatchPitch)
	if v.layout.compact && count > visible {
		left += 2
		visible = max(1, (right-left-2)/swatchPitch)
	}
	detail := ""
	if v.layout.compact {
		detail = v.entryDetail(v.primary)
		want := min(draw.TextWidth(detail), compactDetailWidth) + 1
		if spare := right - 2 - left - min(count, visible)*swatchPitch; spare < want {
			visible = max(min(3, visible), visible-(want-spare+swatchPitch-1)/swatchPitch)
		}
	}
	v.paletteVisible = visible
	v.paletteScroll = max(0, min(v.paletteScroll, count-visible))
	if !v.layout.compact {
		v.drawCurrentColours(c, ch, left, v.paletteScroll > 0)
	}
	if v.paletteScroll > 0 {
		c.Text(left-2, strip.Y, c.Icon(icons.ScrollLeft), ch.text)
		v.onClick(draw.Rect{X: left - 2, Y: strip.Y, W: 2, H: strip.H}, func(plugin.MouseEvent) { v.paletteScroll-- })
	}
	if v.paletteScroll+visible < count {
		c.Text(left+visible*swatchPitch, strip.Y, c.Icon(icons.ScrollRight), ch.text)
		v.onClick(draw.Rect{X: left + visible*swatchPitch, Y: strip.Y, W: 2, H: strip.H}, func(plugin.MouseEvent) { v.paletteScroll++ })
	}
	end := left + min(count-v.paletteScroll, visible)*swatchPitch
	if v.paletteScroll+visible < count {
		end += 2
	}
	if detail != "" && right-1-end > 0 {
		c.TextTruncated(end, strip.Y, right-1-end, detail, ch.text)
		v.onClick(draw.Rect{X: end, Y: strip.Y, W: right - 1 - end, H: 1}, func(plugin.MouseEvent) { v.swapColours() })
		v.explainLast("Current colour " + v.entryDetail(v.primary) + "; right button paints " + v.entryDetail(v.secondary) + ". Click to swap them")
	}
	previousOutlined := false
	for slot := 0; slot < visible && v.paletteScroll+slot < count; slot++ {
		index := uint8(v.paletteScroll + slot)
		x := left + slot*swatchPitch
		v.drawSwatch(c, x, strip.Y, swatchWidth, index, v.swatchText(index))
		outlined := v.needsOutline(index, ch.surface.BG)
		if outlined {
			v.outlineSwatch(c, ch, x, strip.Y, swatchWidth, previousOutlined && slot > 0)
		}
		previousOutlined = outlined
		if strip.H > 1 && index < 9 {
			c.Text(x+1, strip.Y+1, strconv.Itoa(int(index)+1), ch.muted)
		}
		v.onClick(draw.Rect{X: x, Y: strip.Y, W: swatchPitch, H: strip.H}, func(e plugin.MouseEvent) { v.clickSwatch(index, e) })
	}
}

func (v *canvasView) paletteLeft(right, count int) int {
	label := max(draw.TextWidth(v.entryLabel(v.primary)), draw.TextWidth(v.entryLabel(v.secondary)))
	need := currentLabelX + label + 3
	room := right - 2 - count*swatchPitch
	return max(railWidth+rulerWidth, min(need, room))
}

func (v *canvasView) drawCurrentColours(c draw.Canvas, ch chrome, left int, scrolled bool) {
	strip := v.layout.palette
	buttons := []string{"Left", "Right"}
	for row, index := range []uint8{v.primary, v.secondary} {
		if row >= strip.H {
			break
		}
		width := left - currentLabelX - 1
		if row == 0 && scrolled {
			width -= 2
		}
		c.Text(1, strip.Y+row, buttons[row], ch.muted)
		v.drawSwatch(c, currentSwatchX, strip.Y+row, swatchWidth, index, "")
		if v.needsOutline(index, ch.surface.BG) {
			v.outlineSwatch(c, ch, currentSwatchX, strip.Y+row, swatchWidth, false)
		}
		c.TextTruncated(currentLabelX, strip.Y+row, width, v.entryLabel(index), ch.text)
	}
	v.onClick(draw.Rect{Y: strip.Y, W: left - 2, H: strip.H}, func(plugin.MouseEvent) { v.swapColours() })
}

func (v *canvasView) drawPaletteButtons(c draw.Canvas, ch chrome) int {
	strip := v.layout.palette
	labels := []string{"+", "Flag colours"}
	actions := []func(){v.promptAddColour, v.pickFlagPalette}
	tips := []string{"Add a colour to the palette", "Recolour the drawing with the colours of a pride flag or the theme"}
	if strip.W < 50 {
		labels, actions = labels[:1], actions[:1]
	}
	width := 0
	for _, label := range labels {
		width += draw.TextWidth(label) + 3
	}
	x := strip.W - width
	start := x
	for i, label := range labels {
		x = v.chip(c, ch, x, strip.Y, strip.W, label, false, actions[i])
		v.explainLast(tips[i])
	}
	return start
}

func (v *canvasView) drawOptions(c draw.Canvas, ch chrome) {
	bar := v.layout.options
	if bar.Empty() {
		return
	}
	c.Fill(bar, ch.surface)
	y, limit := bar.Y, bar.W-1
	x := 1
	if !v.layout.compact {
		x = v.label(c, ch.text.With(draw.Bold), x, y, limit, fmt.Sprintf("%-9s", toolSpecs[v.tool].name)) + 1
	}
	x = v.toolOptions(c, ch, x, y, limit)
	if v.zoom == 1 {
		x = v.chip(c, ch, x, y, limit, v.halfLabel(c.Icons()), v.lowerHalf, v.toggleHalf)
		v.explainLast(halfTip)
	}
	v.chip(c, ch, x, y, limit, "Grid", v.grid, v.toggleGrid)
}

func (v *canvasView) toolOptions(c draw.Canvas, ch chrome, x, y, limit int) int {
	switch {
	case v.tool.usesBrush():
		x = v.label(c, ch.muted, x, y, limit, "Size")
		x = v.chip(c, ch, x, y, limit, "-", false, func() { v.resizeBrush(-1) }) - 1
		x = v.label(c, ch.text, x+1, y, limit, strconv.Itoa(v.brush.Size))
		x = v.chip(c, ch, x, y, limit, "+", false, func() { v.resizeBrush(1) })
		shape := "Square"
		if v.brush.Shape == px.RoundBrush {
			shape = "Round"
		}
		x = v.chip(c, ch, x, y, limit, shape, v.brush.Shape == px.RoundBrush, v.toggleBrushShape)
		if v.tool == toolRectangle || v.tool == toolEllipse {
			fill := "Outline"
			if v.filled {
				fill = "Filled"
			}
			x = v.chip(c, ch, x, y, limit, fill, v.filled, v.toggleFilled)
		}
		if _, shape := v.tool.shape(); shape {
			x = v.chip(c, ch, x, y, limit, "Constrain", v.constrained, v.toggleConstrained)
		}
		x = v.label(c, ch.muted, x, y, limit, "Mirror")
		x = v.chip(c, ch, x, y, limit, "H", v.symmetry.Horizontal, func() { v.symmetry.Horizontal = !v.symmetry.Horizontal }) - 1
		x = v.chip(c, ch, x, y, limit, "V", v.symmetry.Vertical, func() { v.symmetry.Vertical = !v.symmetry.Vertical })
		if v.penDown {
			x = v.label(c, ch.accent.WithBG(ch.surface.BG).WithFG(ch.text.FG).With(draw.Bold), x, y, limit, c.Icons().Glyph(icons.PenDown)+" pen down")
		}
	case v.tool == toolFill:
		mode := "Contiguous"
		if v.globalFill {
			mode = "Global"
		}
		x = v.chip(c, ch, x, y, limit, mode, v.globalFill, v.toggleFillMode)
	case v.tool == toolPicker:
		x = v.label(c, ch.muted, x, y, limit, "Left click picks the primary colour, right click the secondary")
	case v.tool == toolSelect:
		x = v.chip(c, ch, x, y, limit, "Transparent paste", v.ed.TransparentPaste(), v.toggleTransparentPaste)
		if v.ed.HasSelection() {
			x = v.chip(c, ch, x, y, limit, "Flip H", false, func() { v.flip(true) })
			x = v.chip(c, ch, x, y, limit, "Flip V", false, func() { v.flip(false) })
			x = v.chip(c, ch, x, y, limit, "Rotate", false, func() { v.rotate(true) })
			x = v.chip(c, ch, x, y, limit, "Crop", false, v.cropToSelection)
		}
	case v.tool == toolPan:
		x = v.label(c, ch.muted, x, y, limit, "Drag or use the arrows to pan")
	}
	return x
}

const halfTip = "At ×1 every screen cell shows two pixels, one above the other. This picks which one the keyboard paints; Tab switches"

func (v *canvasView) halfLabel(set icons.Set) string {
	if v.lowerHalf {
		return "Bottom pixel " + set.Glyph(icons.LowerHalf)
	}
	return "Top pixel " + set.Glyph(icons.UpperHalf)
}
