package draw

type Graphic struct {
	Rect    Rect
	ID      uint32
	Payload func() []byte
	Hidden  bool
}

func (c Canvas) Graphic(r Rect, id uint32, payload func() []byte) {
	want := r.Translate(c.clip.X, c.clip.Y)
	shown := want.Intersect(c.clip)
	if shown.Empty() || payload == nil {
		return
	}
	for y := shown.Y; y < shown.Bottom(); y++ {
		for x := shown.X; x < shown.Right(); x++ {
			c.clearWideAt(x, y)
			cell := c.cell(x, y)
			*cell = placeholder(cell.Style.BG)
		}
	}
	c.f.images = append(c.f.images, Graphic{Rect: shown, ID: id, Payload: payload, Hidden: shown != want})
}

func placeholder(bg Color) Cell {
	return Cell{Text: " ", Width: 1, Style: Style{BG: bg, Attr: Conceal}}
}

func (f *Frame) Graphics() []Graphic {
	if f.settled {
		return f.images
	}
	f.settled = true
	for i := range f.images {
		g := &f.images[i]
		if !g.Hidden && !f.untouched(g.Rect) {
			g.Hidden = true
		}
		if g.Hidden {
			f.unmark(g.Rect)
		}
	}
	return f.images
}

func (f *Frame) untouched(r Rect) bool {
	for y := r.Y; y < r.Bottom(); y++ {
		for x := r.X; x < r.Right(); x++ {
			c := f.cells[y*f.w+x]
			if c != placeholder(c.Style.BG) {
				return false
			}
		}
	}
	return true
}

func (f *Frame) unmark(r Rect) {
	for y := r.Y; y < r.Bottom(); y++ {
		for x := r.X; x < r.Right(); x++ {
			if c := &f.cells[y*f.w+x]; *c == placeholder(c.Style.BG) {
				c.Style.Attr &^= Conceal
			}
		}
	}
}
