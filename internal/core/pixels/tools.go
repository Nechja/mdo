package pixels

func (c *Canvas) Paint(mask *Mask, colour uint8) Rect {
	if mask == nil || int(colour) >= len(c.palette) {
		return Rect{}
	}
	region := mask.bounds.Intersect(c.Bounds())
	changed := Rect{}
	for y := region.Y; y < region.Bottom(); y++ {
		for x := region.X; x < region.Right(); x++ {
			offset := y*c.width + x
			if mask.Has(Point{x, y}) && c.pixels[offset] != colour {
				c.pixels[offset] = colour
				changed = changed.Union(Rect{x, y, 1, 1})
			}
		}
	}
	return changed
}

func (c *Canvas) DrawShape(shape Shape, colour uint8) Rect {
	return c.Paint(shape.Mask(c.Bounds()), colour)
}

func (c *Canvas) DrawStroke(from, to Point, brush Brush, symmetry Symmetry, colour uint8) Rect {
	return c.DrawShape(Shape{Kind: LineShape, From: from, To: to, Brush: brush, Symmetry: symmetry}, colour)
}

func (c *Canvas) EraseStroke(from, to Point, brush Brush, symmetry Symmetry) Rect {
	return c.DrawStroke(from, to, brush, symmetry, c.TransparentIndex())
}

func (c *Canvas) Pick(at Point) (uint8, bool) {
	if !c.Contains(at) {
		return 0, false
	}
	return c.pixels[at.Y*c.width+at.X], true
}

type FillOptions struct {
	Diagonal bool
	Global   bool
}

func (c *Canvas) FillMask(at Point, options FillOptions) *Mask {
	mask := NewMask(c.Bounds())
	if !c.Contains(at) {
		return mask
	}
	target := c.pixels[at.Y*c.width+at.X]
	if options.Global {
		for offset, pixel := range c.pixels {
			mask.bits[offset] = pixel == target
		}
		return mask
	}
	steps := []Point{{1, 0}, {-1, 0}, {0, 1}, {0, -1}}
	if options.Diagonal {
		steps = append(steps, Point{1, 1}, Point{1, -1}, Point{-1, 1}, Point{-1, -1})
	}
	mask.Add(at)
	pending := []Point{at}
	for len(pending) > 0 {
		p := pending[len(pending)-1]
		pending = pending[:len(pending)-1]
		for _, step := range steps {
			next := p.Add(step)
			if !c.Contains(next) || mask.Has(next) || c.pixels[next.Y*c.width+next.X] != target {
				continue
			}
			mask.Add(next)
			pending = append(pending, next)
		}
	}
	return mask
}

func (c *Canvas) FloodFill(at Point, colour uint8, options FillOptions) Rect {
	return c.Paint(c.FillMask(at, options), colour)
}
