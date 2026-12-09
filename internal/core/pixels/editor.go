package pixels

type Editor struct {
	canvas           *Canvas
	selection        Rect
	floating         *Canvas
	transparentPaste bool
	turnedFrom       Rect
	turnedTo         Rect
	composite        *Canvas
	depth            int
	origin           snapshot
	undo, redo       []step
	historyBytes     int
	maxSteps         int
	maxBytes         int
}

func NewEditor(canvas *Canvas) *Editor {
	if canvas == nil {
		canvas = New(DefaultSide, DefaultSide)
	}
	return &Editor{canvas: canvas, maxSteps: DefaultHistorySteps, maxBytes: DefaultHistoryBytes}
}

func (e *Editor) Canvas() *Canvas { return e.canvas }

func (e *Editor) Composite() *Canvas {
	if e.floating == nil {
		return e.canvas
	}
	if e.composite == nil {
		e.composite = e.canvas.Clone()
		e.composite.Blit(e.floating, Point{e.selection.X, e.selection.Y}, e.transparentPaste)
	}
	return e.composite
}

func (e *Editor) TransparentPaste() bool { return e.transparentPaste }

func (e *Editor) SetTransparentPaste(enabled bool) {
	e.transparentPaste = enabled
	e.composite = nil
}

func (e *Editor) Selection() Rect { return e.selection }

func (e *Editor) HasSelection() bool { return !e.selection.Empty() }

func (e *Editor) IsFloating() bool { return e.floating != nil }

func (e *Editor) selectionState() selectionState { return selectionState{e.selection, e.floating} }

func (e *Editor) change(operation func() Rect) Rect {
	e.BeginStroke()
	changed := operation()
	e.composite = nil
	e.EndStroke()
	return changed
}

func (e *Editor) dropFloating() Rect {
	if e.floating == nil {
		return Rect{}
	}
	changed := e.canvas.Blit(e.floating, Point{e.selection.X, e.selection.Y}, e.transparentPaste)
	changed = changed.Union(e.selection)
	e.floating = nil
	e.selection = e.selection.Intersect(e.canvas.Bounds())
	return changed
}

func (e *Editor) lift() {
	if e.floating != nil || e.selection.Empty() {
		return
	}
	e.floating = e.canvas.Region(e.selection)
	e.canvas.ClearRegion(e.selection)
}

func (e *Editor) Apply(operation func(*Canvas) Rect) Rect {
	if operation == nil {
		return Rect{}
	}
	return e.change(func() Rect {
		changed := e.dropFloating()
		changed = changed.Union(operation(e.canvas))
		e.selection = e.selection.Intersect(e.canvas.Bounds())
		return changed
	})
}

func (e *Editor) Stroke(from, to Point, brush Brush, symmetry Symmetry, colour uint8) Rect {
	return e.Apply(func(c *Canvas) Rect { return c.DrawStroke(from, to, brush, symmetry, colour) })
}

func (e *Editor) Erase(from, to Point, brush Brush, symmetry Symmetry) Rect {
	return e.Apply(func(c *Canvas) Rect { return c.EraseStroke(from, to, brush, symmetry) })
}

func (e *Editor) DrawShape(shape Shape, colour uint8) Rect {
	return e.Apply(func(c *Canvas) Rect { return c.DrawShape(shape, colour) })
}

func (e *Editor) FloodFill(at Point, colour uint8, options FillOptions) Rect {
	return e.Apply(func(c *Canvas) Rect { return c.FloodFill(at, colour, options) })
}

func (e *Editor) Select(region Rect) Rect {
	return e.change(func() Rect {
		changed := e.dropFloating().Union(e.selection)
		e.selection = region.Intersect(e.canvas.Bounds())
		return changed.Union(e.selection)
	})
}

func (e *Editor) SelectAll() Rect { return e.Select(e.canvas.Bounds()) }

func (e *Editor) Deselect() Rect { return e.Select(Rect{}) }

func (e *Editor) MoveSelection(dx, dy int) Rect {
	if e.selection.Empty() || (dx == 0 && dy == 0) {
		return Rect{}
	}
	return e.change(func() Rect {
		previous := e.selection
		e.lift()
		e.selection.X = clampInt(e.selection.X+clampInt(dx, -coordinateLimit, coordinateLimit), -e.selection.W, e.canvas.width)
		e.selection.Y = clampInt(e.selection.Y+clampInt(dy, -coordinateLimit, coordinateLimit), -e.selection.H, e.canvas.height)
		return previous.Union(e.selection)
	})
}

func (e *Editor) transformSelection(whole func(*Canvas) Rect, turned bool) Rect {
	if e.selection.Empty() {
		return e.Apply(whole)
	}
	return e.change(func() Rect {
		previous := e.selection
		e.lift()
		transformed := e.floating.Clone()
		whole(transformed)
		e.floating = transformed
		if turned {
			e.selection = e.turn(previous)
		}
		return previous.Union(e.selection)
	})
}

func (e *Editor) turn(previous Rect) Rect {
	base := previous
	if previous == e.turnedTo && !e.turnedFrom.Empty() {
		base = e.turnedFrom
	}
	ideal := Rect{base.X + (base.W-base.H)/2, base.Y + (base.H-base.W)/2, base.H, base.W}
	placed := ideal
	bounds := e.canvas.Bounds()
	if previous.Intersect(bounds) == previous && placed.W <= bounds.W && placed.H <= bounds.H {
		placed.X = clampInt(placed.X, 0, bounds.W-placed.W)
		placed.Y = clampInt(placed.Y, 0, bounds.H-placed.H)
	}
	e.turnedFrom, e.turnedTo = ideal, placed
	if placed == ideal {
		e.turnedFrom = Rect{}
	}
	return placed
}

func (e *Editor) FlipSelection(horizontal bool) Rect {
	if horizontal {
		return e.transformSelection((*Canvas).FlipHorizontal, false)
	}
	return e.transformSelection((*Canvas).FlipVertical, false)
}

func (e *Editor) RotateSelection(clockwise bool) Rect {
	return e.transformSelection(func(c *Canvas) Rect { return c.Rotate(clockwise) }, true)
}

func (e *Editor) Copy() *Canvas {
	if e.selection.Empty() {
		return nil
	}
	if e.floating != nil {
		copied := e.floating.Clone()
		copied.palette = e.canvas.Palette()
		copied.Meta = nil
		return copied
	}
	return e.canvas.Region(e.selection)
}

func (e *Editor) DeleteSelection() Rect {
	if e.selection.Empty() {
		return Rect{}
	}
	return e.change(func() Rect {
		changed := e.selection
		if e.floating != nil {
			e.floating = nil
			e.selection = e.selection.Intersect(e.canvas.Bounds())
			return changed
		}
		e.canvas.ClearRegion(e.selection)
		return changed
	})
}

func (e *Editor) Cut() *Canvas {
	copied := e.Copy()
	e.DeleteSelection()
	return copied
}

func (e *Editor) Paste(clip *Canvas, at Point) Rect {
	if clip == nil {
		return Rect{}
	}
	return e.change(func() Rect {
		changed := e.dropFloating().Union(e.selection)
		e.floating = e.adopt(clip)
		at = limitPoint(at)
		e.selection = Rect{
			clampInt(at.X, -clip.width, e.canvas.width),
			clampInt(at.Y, -clip.height, e.canvas.height),
			clip.width,
			clip.height,
		}
		return changed.Union(e.selection)
	})
}

func (e *Editor) adopt(clip *Canvas) *Canvas {
	mapping := make([]uint8, len(clip.palette))
	usage := clip.ColourUsage()
	for i, entry := range clip.palette {
		switch index, found := e.canvas.FindColour(entry.Colour); {
		case entry.Transparent || usage[i] == 0:
			mapping[i] = e.canvas.TransparentIndex()
		case found:
			mapping[i] = index
		default:
			if added, ok := e.canvas.AddColour(entry.Colour); ok {
				mapping[i] = added
			} else {
				mapping[i] = e.canvas.NearestColour(entry.Colour)
			}
		}
	}
	adopted := &Canvas{
		width:   clip.width,
		height:  clip.height,
		pixels:  make([]uint8, len(clip.pixels)),
		palette: e.canvas.Palette(),
	}
	for offset, pixel := range clip.pixels {
		if int(pixel) < len(mapping) {
			adopted.pixels[offset] = mapping[pixel]
		} else {
			adopted.pixels[offset] = e.canvas.TransparentIndex()
		}
	}
	return adopted
}

func (e *Editor) CropToSelection() Rect {
	if e.selection.Empty() {
		return Rect{}
	}
	return e.change(func() Rect {
		e.dropFloating()
		region := e.selection
		e.selection = Rect{}
		if region.Empty() {
			return e.canvas.Bounds()
		}
		return e.canvas.Crop(region).Union(e.canvas.Bounds())
	})
}
