package pixels

import "mdoffice/internal/core/theme"

const (
	MaxZoom         = 16
	GridMinZoom     = 4
	maxViewportSide = 2000
	upperHalfBlock  = '▀'
	lowerHalfBlock  = '▄'
)

type CellColour struct {
	RGB RGB
	Set bool
}

type Cell struct {
	Rune rune
	FG   CellColour
	BG   CellColour
}

type Half int

const (
	TopHalf Half = iota
	BottomHalf
)

type Viewport struct {
	X, Y          int
	Width, Height int
}

type RenderOptions struct {
	CheckerLight  RGB
	CheckerDark   RGB
	CheckerSize   int
	NoChecker     bool
	Grid          bool
	GridColour    RGB
	Selection     Rect
	MarqueeLight  RGB
	MarqueeDark   RGB
	MarqueePhase  int
	Preview       *Mask
	PreviewColour uint8
	ShowHover     bool
	Hover         Point
	Crosshair     bool
	CursorColour  RGB
	Symmetry      Symmetry
	AxisColour    RGB
}

func DefaultRenderOptions() RenderOptions {
	return RenderOptions{
		CheckerLight: theme.RGB(0x9A, 0x9A, 0x9A),
		CheckerDark:  theme.RGB(0x66, 0x66, 0x66),
		CheckerSize:  1,
		GridColour:   theme.RGB(0x20, 0x20, 0x20),
		MarqueeLight: theme.RGB(0xFF, 0xFF, 0xFF),
		MarqueeDark:  theme.RGB(0x00, 0x00, 0x00),
		CursorColour: theme.RGB(0xFF, 0xFF, 0xFF),
		AxisColour:   theme.RGB(0xFF, 0x21, 0x8C),
	}
}

func clampZoom(zoom int) int { return clampInt(zoom, 1, MaxZoom) }

func ZoomedSize(width, height, zoom int) (columns, rows int) {
	zoom = clampZoom(zoom)
	return max(0, width) * zoom, (max(0, height)*zoom + 1) / 2
}

func CentredViewport(c *Canvas, columns, rows, zoom int) Viewport {
	zoom = clampZoom(zoom)
	visibleWidth, visibleHeight := columns/zoom, rows*2/zoom
	return Viewport{
		X:      floorDiv(c.width-visibleWidth, 2),
		Y:      floorDiv(c.height-visibleHeight, 2),
		Width:  columns,
		Height: rows,
	}
}

func CellToPixel(v Viewport, zoom, cellX, cellY int, half Half) Point {
	zoom = clampZoom(zoom)
	halfRow := 2 * cellY
	if half == BottomHalf {
		halfRow++
	}
	return Point{v.X + floorDiv(cellX, zoom), v.Y + floorDiv(halfRow, zoom)}
}

func PixelToCell(v Viewport, zoom int, p Point) (cellX, cellY int, half Half) {
	zoom = clampZoom(zoom)
	halfRow := (p.Y - v.Y) * zoom
	if floorMod(halfRow, 2) == 1 {
		half = BottomHalf
	}
	return (p.X - v.X) * zoom, floorDiv(halfRow, 2), half
}

func PixelCells(v Viewport, zoom int, p Point) Rect {
	zoom = clampZoom(zoom)
	firstHalfRow := (p.Y - v.Y) * zoom
	top := floorDiv(firstHalfRow, 2)
	bottom := floorDiv(firstHalfRow+zoom-1, 2)
	return Rect{(p.X - v.X) * zoom, top, zoom, bottom - top + 1}
}

type renderer struct {
	canvas   *Canvas
	zoom     int
	options  RenderOptions
	colours  []CellColour
	marquee  Rect
	gridOn   bool
	checker  int
	axisCols [2]int
	axisRows [2]int
}

func newRenderer(c *Canvas, zoom int, options RenderOptions) *renderer {
	r := &renderer{canvas: c, zoom: zoom, options: options, checker: max(1, options.CheckerSize)}
	r.colours = make([]CellColour, len(c.palette))
	for i, entry := range c.palette {
		r.colours[i] = CellColour{entry.Colour, !entry.Transparent}
	}
	selection := limitRect(options.Selection)
	r.marquee = Rect{selection.X * zoom, selection.Y * zoom, selection.W * zoom, selection.H * zoom}
	r.gridOn = options.Grid && zoom >= GridMinZoom
	r.axisCols = [2]int{(c.width*zoom - 1) / 2, c.width * zoom / 2}
	r.axisRows = [2]int{(c.height*zoom - 1) / 2, c.height * zoom / 2}
	return r
}

func (r *renderer) onMarquee(u, v int) bool {
	m := r.marquee
	if m.Empty() || !m.Contains(Point{u, v}) {
		return false
	}
	return u == m.X || u == m.Right()-1 || v == m.Y || v == m.Bottom()-1
}

func (r *renderer) sample(u, v int) CellColour {
	if r.onMarquee(u, v) {
		if floorMod(floorDiv(u+v-r.options.MarqueePhase, r.zoom), 2) == 0 {
			return CellColour{r.options.MarqueeLight, true}
		}
		return CellColour{r.options.MarqueeDark, true}
	}
	c := r.canvas
	x, y := floorDiv(u, r.zoom), floorDiv(v, r.zoom)
	if x < 0 || y < 0 || x >= c.width || y >= c.height {
		return CellColour{}
	}
	index := c.pixels[y*c.width+x]
	if r.options.Preview.Has(Point{x, y}) {
		index = r.options.PreviewColour
	}
	colour := CellColour{}
	if int(index) < len(r.colours) {
		colour = r.colours[index]
	}
	if !colour.Set {
		if r.options.NoChecker {
			return CellColour{}
		}
		colour = CellColour{r.options.CheckerLight, true}
		if floorMod(x/r.checker+y/r.checker, 2) == 1 {
			colour.RGB = r.options.CheckerDark
		}
	}
	if r.gridOn && (u%r.zoom == 0 || v%r.zoom == 0) {
		colour.RGB = Blend(colour.RGB, r.options.GridColour, 0.35)
	}
	if r.options.Symmetry.Horizontal && (u == r.axisCols[0] || u == r.axisCols[1]) {
		colour.RGB = Blend(colour.RGB, r.options.AxisColour, 0.6)
	}
	if r.options.Symmetry.Vertical && (v == r.axisRows[0] || v == r.axisRows[1]) {
		colour.RGB = Blend(colour.RGB, r.options.AxisColour, 0.6)
	}
	if r.options.ShowHover {
		hover := r.options.Hover
		switch {
		case x == hover.X && y == hover.Y:
			colour.RGB = Blend(colour.RGB, r.options.CursorColour, 0.5)
		case r.options.Crosshair && (x == hover.X || y == hover.Y):
			colour.RGB = Blend(colour.RGB, r.options.CursorColour, 0.2)
		}
	}
	return colour
}

func halfBlockCell(top, bottom CellColour) Cell {
	switch {
	case !top.Set && !bottom.Set:
		return Cell{Rune: ' '}
	case !bottom.Set:
		return Cell{Rune: upperHalfBlock, FG: top}
	case !top.Set:
		return Cell{Rune: lowerHalfBlock, FG: bottom}
	case top == bottom:
		return Cell{Rune: ' ', BG: top}
	}
	return Cell{Rune: upperHalfBlock, FG: top, BG: bottom}
}

func Render(c *Canvas, v Viewport, zoom int, options RenderOptions) [][]Cell {
	return RenderInto(nil, c, v, zoom, options)
}

func RenderInto(cells [][]Cell, c *Canvas, v Viewport, zoom int, options RenderOptions) [][]Cell {
	zoom = clampZoom(zoom)
	columns := clampInt(v.Width, 0, maxViewportSide)
	rows := clampInt(v.Height, 0, maxViewportSide)
	originX := clampInt(v.X, -coordinateLimit, coordinateLimit) * zoom
	originY := clampInt(v.Y, -coordinateLimit, coordinateLimit) * zoom
	r := newRenderer(c, zoom, options)
	if cap(cells) < rows {
		cells = make([][]Cell, rows)
	}
	cells = cells[:rows]
	for cellY := range cells {
		row := cells[cellY]
		if cap(row) < columns {
			row = make([]Cell, columns)
		}
		row = row[:columns]
		for cellX := range row {
			u, top := originX+cellX, originY+2*cellY
			row[cellX] = halfBlockCell(r.sample(u, top), r.sample(u, top+1))
		}
		cells[cellY] = row
	}
	return cells
}

func Thumbnail(c *Canvas, columns, rows int) [][]Cell {
	columns, rows = clampInt(columns, 0, maxViewportSide), clampInt(rows, 0, maxViewportSide)
	if columns == 0 || rows == 0 {
		return nil
	}
	budgetWidth, budgetHeight := columns, rows*2
	if c.width <= budgetWidth && c.height <= budgetHeight {
		zoom := clampZoom(min(budgetWidth/c.width, budgetHeight/c.height))
		width, height := ZoomedSize(c.width, c.height, zoom)
		return Render(c, Viewport{Width: width, Height: height}, zoom, RenderOptions{NoChecker: true})
	}
	width, height := budgetWidth, budgetHeight
	if c.width*budgetHeight >= c.height*budgetWidth {
		height = clampInt((c.height*budgetWidth+c.width/2)/c.width, 1, budgetHeight)
	} else {
		width = clampInt((c.width*budgetHeight+c.height/2)/c.height, 1, budgetWidth)
	}
	cells := make([][]Cell, (height+1)/2)
	for cellY := range cells {
		row := make([]Cell, width)
		for cellX := range row {
			top := c.averaged(cellX, 2*cellY, width, height)
			bottom := CellColour{}
			if 2*cellY+1 < height {
				bottom = c.averaged(cellX, 2*cellY+1, width, height)
			}
			row[cellX] = halfBlockCell(top, bottom)
		}
		cells[cellY] = row
	}
	return cells
}

func (c *Canvas) averaged(x, y, width, height int) CellColour {
	x0, y0 := x*c.width/width, y*c.height/height
	x1, y1 := max(x0+1, (x+1)*c.width/width), max(y0+1, (y+1)*c.height/height)
	var red, green, blue, opaque, total int
	for sy := y0; sy < y1; sy++ {
		for sx := x0; sx < x1; sx++ {
			total++
			entry := c.palette[c.pixels[sy*c.width+sx]]
			if entry.Transparent {
				continue
			}
			opaque++
			red += int(entry.Colour.R)
			green += int(entry.Colour.G)
			blue += int(entry.Colour.B)
		}
	}
	if opaque == 0 || opaque*2 < total {
		return CellColour{}
	}
	return CellColour{theme.RGB(uint8(red/opaque), uint8(green/opaque), uint8(blue/opaque)), true}
}
