package draw

import (
	"strings"

	"mdoffice/internal/core/buffer"
	"mdoffice/internal/core/layout"
	"mdoffice/internal/core/theme"
	"mdoffice/internal/icons"
)

type Cell struct {
	Text  string
	Width uint8
	Style Style
}

type CursorShape uint8

const (
	CursorBar CursorShape = iota
	CursorBlock
	CursorUnderline
)

type Cursor struct {
	X, Y    int
	Shape   CursorShape
	Visible bool
}

type Frame struct {
	w, h    int
	cells   []Cell
	zones   []zone
	cursor  Cursor
	theme   *theme.Theme
	icons   icons.Set
	output  *Output
	images  []Graphic
	settled bool
}

func (f *Frame) SetOutput(o *Output) { f.output = o }

func NewFrame(w, h int, th *theme.Theme, ic icons.Set) *Frame {
	f := &Frame{}
	f.Reset(w, h, th, ic, Style{})
	return f
}

func (f *Frame) Reset(w, h int, th *theme.Theme, ic icons.Set, bg Style) {
	w, h = max(0, w), max(0, h)
	n := w * h
	if cap(f.cells) >= n {
		f.cells = f.cells[:n]
	} else {
		f.cells = make([]Cell, n)
	}
	fillCells(f.cells, Cell{Text: " ", Width: 1, Style: bg})
	clear(f.images)
	f.w, f.h = w, h
	clear(f.zones)
	f.zones = f.zones[:0]
	f.images = f.images[:0]
	f.cursor = Cursor{}
	f.theme, f.icons = th, ic
	f.output = nil
	f.settled = false
}

func fillCells(cells []Cell, c Cell) {
	if len(cells) == 0 {
		return
	}
	cells[0] = c
	for filled := 1; filled < len(cells); filled *= 2 {
		copy(cells[filled:], cells[:filled])
	}
}

func (f *Frame) Size() (w, h int) { return f.w, f.h }

func (f *Frame) Bounds() Rect { return Rect{W: f.w, H: f.h} }

func (f *Frame) Canvas() Canvas {
	return Canvas{f: f, clip: f.Bounds()}
}

func (f *Frame) Cursor() Cursor { return f.cursor }

func (f *Frame) HideCursor() { f.cursor = Cursor{} }

func (f *Frame) CommitZones(z *Zones) { z.reset(f.zones) }

func (f *Frame) CellAt(x, y int) Cell {
	if x < 0 || y < 0 || x >= f.w || y >= f.h {
		return Cell{}
	}
	return f.cells[y*f.w+x]
}

func (f *Frame) String() string {
	f.Graphics()
	var b strings.Builder
	b.Grow(f.w * f.h * 4)
	for y := 0; y < f.h; y++ {
		if y > 0 {
			b.WriteString("\x1b[0m\n")
		}
		var last Style
		lastBlock, first := false, true
		for x := 0; x < f.w; x++ {
			c := f.cells[y*f.w+x]
			if c.Width == 0 {
				continue
			}
			block := f.output.Depth() != DepthTrue && blockElement(c.Text)
			if first || c.Style != last || block != lastBlock {
				f.output.style(c.Style, block).writeSGR(&b)
				last, lastBlock, first = c.Style, block, false
			}
			b.WriteString(c.Text)
		}
	}
	b.WriteString("\x1b[0m")
	return b.String()
}

func (f *Frame) PlainText() string {
	return f.PlainTextRect(f.Bounds())
}

func (f *Frame) PlainTextRect(r Rect) string {
	if f == nil {
		return ""
	}
	clip := r.Intersect(f.Bounds())
	if clip.Empty() {
		return ""
	}
	var b strings.Builder
	for y := clip.Y; y < clip.Bottom(); y++ {
		if y > clip.Y {
			b.WriteByte('\n')
		}
		var row strings.Builder
		for x := clip.X; x < clip.Right(); x++ {
			if c := f.cells[y*f.w+x]; c.Width > 0 {
				row.WriteString(c.Text)
			}
		}
		b.WriteString(strings.TrimRight(row.String(), " "))
	}
	return b.String()
}

type Canvas struct {
	f    *Frame
	clip Rect
}

func (c Canvas) Theme() *theme.Theme { return c.f.theme }

func (c Canvas) Icons() icons.Set { return c.f.icons }

func (c Canvas) Monochrome() bool { return c.f.output != nil && c.f.output.mono }

func (c Canvas) Icon(n icons.Name) string { return c.f.icons.Glyph(n) }

func (c Canvas) Style(r theme.Role) Style { return FromTheme(c.f.theme.Style(r)) }

func (c Canvas) StyleOn(r, surface theme.Role) Style { return FromTheme(c.f.theme.On(r, surface)) }

func (c Canvas) Size() (w, h int) { return c.clip.W, c.clip.H }

func (c Canvas) Width() int { return c.clip.W }

func (c Canvas) Height() int { return c.clip.H }

func (c Canvas) Bounds() Rect { return Rect{W: c.clip.W, H: c.clip.H} }

func (c Canvas) ScreenRect() Rect { return c.clip }

func (c Canvas) Sub(r Rect) Canvas {
	abs := r.Translate(c.clip.X, c.clip.Y).Intersect(c.clip)
	return Canvas{f: c.f, clip: abs}
}

func (c Canvas) abs(x, y int) (int, int) { return x + c.clip.X, y + c.clip.Y }

func (c Canvas) inside(ax, ay int) bool { return c.clip.Contains(ax, ay) }

func (c Canvas) cell(ax, ay int) *Cell { return &c.f.cells[ay*c.f.w+ax] }

func (c Canvas) clearWideAt(ax, ay int) {
	cur := c.cell(ax, ay)
	if cur.Width == 0 && ax > 0 {
		left := c.cell(ax-1, ay)
		left.Text, left.Width = " ", 1
	}
	if cur.Width == 2 && ax+1 < c.f.w {
		right := c.cell(ax+1, ay)
		right.Text, right.Width = " ", 1
	}
}

func (c Canvas) Set(x, y int, text string, width int, st Style) {
	ax, ay := c.abs(x, y)
	if !c.inside(ax, ay) {
		if width == 2 && c.inside(ax+1, ay) {
			c.Set(x+1, y, " ", 1, st)
		}
		return
	}
	if width == 2 && !c.inside(ax+1, ay) {
		text, width = " ", 1
	}
	c.clearWideAt(ax, ay)
	*c.cell(ax, ay) = Cell{Text: text, Width: uint8(width), Style: st}
	if width == 2 {
		c.clearWideAt(ax+1, ay)
		*c.cell(ax+1, ay) = Cell{Width: 0, Style: st}
	}
}

func (c Canvas) Get(x, y int) Cell {
	ax, ay := c.abs(x, y)
	if !c.inside(ax, ay) {
		return Cell{}
	}
	return *c.cell(ax, ay)
}

func (c Canvas) Fill(r Rect, st Style) {
	c.FillWith(r, " ", st)
}

func (c Canvas) FillWith(r Rect, glyph string, st Style) {
	abs := r.Translate(c.clip.X, c.clip.Y).Intersect(c.clip)
	if abs.Empty() {
		return
	}
	f := c.f
	fill := Cell{Text: glyph, Width: 1, Style: st}
	for ay := abs.Y; ay < abs.Bottom(); ay++ {
		start := ay*f.w + abs.X
		row := f.cells[start : start+abs.W]
		if row[0].Width == 0 && abs.X > 0 {
			left := &f.cells[start-1]
			left.Text, left.Width = " ", 1
		}
		if row[len(row)-1].Width == 2 && abs.Right() < f.w {
			right := &f.cells[start+abs.W]
			right.Text, right.Width = " ", 1
		}
		fillCells(row, fill)
	}
}

func (c Canvas) Clear(st Style) { c.Fill(c.Bounds(), st) }

func (c Canvas) Restyle(r Rect, fn func(Style) Style) {
	for y := r.Y; y < r.Y+r.H; y++ {
		for x := r.X; x < r.X+r.W; x++ {
			ax, ay := c.abs(x, y)
			if c.inside(ax, ay) {
				cell := c.cell(ax, ay)
				cell.Style = fn(cell.Style)
			}
		}
	}
}

func (c Canvas) Text(x, y int, s string, st Style) int {
	return c.TextMax(x, y, 1<<30, s, st)
}

func (c Canvas) TextMax(x, y, maxWidth int, s string, st Style) int {
	used := 0
	buffer.EachCluster(s, func(start, end, width int) bool {
		if used+width > maxWidth {
			return false
		}
		cluster := s[start:end]
		switch {
		case cluster == "\t" || cluster == "\n" || cluster == "\r":
			cluster, width = " ", 1
		case !buffer.Renderable(cluster):
			cluster, width = c.Icon(icons.MiddleDot), 1
		}
		c.Set(x+used, y, cluster, width, st)
		used += width
		return true
	})
	return used
}

func (c Canvas) TextTruncated(x, y, maxWidth int, s string, st Style) int {
	if maxWidth <= 0 {
		return 0
	}
	if TextWidth(s) <= maxWidth {
		return c.Text(x, y, s, st)
	}
	ellipsis := c.Icon(icons.Ellipsis)
	kept := strings.TrimRight(Truncate(s, maxWidth-TextWidth(ellipsis), ""), " \t")
	used := c.Text(x, y, kept, st)
	return used + c.Text(x+used, y, ellipsis, st)
}

func (c Canvas) TextRight(right, y int, s string, st Style) int {
	w := TextWidth(s)
	c.Text(right-w, y, s, st)
	return w
}

func (c Canvas) TextCentered(r Rect, s string, st Style) {
	w := min(TextWidth(s), r.W)
	c.TextTruncated(r.X+(r.W-w)/2, r.Y+r.H/2, r.W, s, st)
}

func (c Canvas) OnMouse(r Rect, handler MouseHandler) {
	abs := r.Translate(c.clip.X, c.clip.Y).Intersect(c.clip)
	if abs.Empty() {
		return
	}
	origin := Rect{X: r.X + c.clip.X, Y: r.Y + c.clip.Y, W: abs.W, H: abs.H}
	c.f.zones = append(c.f.zones, zone{rect: abs, handler: offsetHandler(handler, abs.X-origin.X, abs.Y-origin.Y)})
}

func offsetHandler(handler MouseHandler, dx, dy int) MouseHandler {
	if handler == nil || (dx == 0 && dy == 0) {
		return handler
	}
	return func(e MouseEvent) {
		e.X += dx
		e.Y += dy
		handler(e)
	}
}

func (c Canvas) BlockMouse(r Rect) {
	c.OnMouse(r, func(MouseEvent) {})
}

func (c Canvas) ShowCursor(x, y int, shape CursorShape) {
	ax, ay := c.abs(x, y)
	if c.inside(ax, ay) {
		c.f.cursor = Cursor{X: ax, Y: ay, Shape: shape, Visible: true}
	}
}

func (c Canvas) Box(r Rect, st Style) {
	if r.W < 2 || r.H < 2 {
		return
	}
	horizontal, vertical := c.Icon(icons.BorderHorizontal), c.Icon(icons.BorderVertical)
	for x := r.X + 1; x < r.Right()-1; x++ {
		c.Set(x, r.Y, horizontal, 1, st)
		c.Set(x, r.Bottom()-1, horizontal, 1, st)
	}
	for y := r.Y + 1; y < r.Bottom()-1; y++ {
		c.Set(r.X, y, vertical, 1, st)
		c.Set(r.Right()-1, y, vertical, 1, st)
	}
	c.Set(r.X, r.Y, c.Icon(icons.CornerTopLeft), 1, st)
	c.Set(r.Right()-1, r.Y, c.Icon(icons.CornerTopRight), 1, st)
	c.Set(r.X, r.Bottom()-1, c.Icon(icons.CornerBottomLeft), 1, st)
	c.Set(r.Right()-1, r.Bottom()-1, c.Icon(icons.CornerBottomRight), 1, st)
}

func (c Canvas) Shadow(r Rect, st Style) {
	shade := func(under Style) Style {
		return Style{FG: under.FG.Mix(st.BG, 0.65), BG: st.BG}
	}
	c.Restyle(Rect{X: r.Right(), Y: r.Y + 1, W: 2, H: r.H - 1}, shade)
	c.Restyle(Rect{X: r.X + 2, Y: r.Bottom(), W: r.W, H: 1}, shade)
}

func TextWidth(s string) int { return layout.TextWidth(s) }

func Truncate(s string, maxWidth int, ellipsis string) string {
	if TextWidth(s) <= maxWidth {
		return s
	}
	budget := maxWidth - TextWidth(ellipsis)
	if budget <= 0 {
		return ""
	}
	cut, used := 0, 0
	buffer.EachCluster(s, func(_, end, width int) bool {
		if used+width > budget {
			return false
		}
		used += width
		cut = end
		return true
	})
	return s[:cut] + ellipsis
}
