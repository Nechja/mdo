package pixels

type Anchor int

const (
	AnchorTopLeft Anchor = iota
	AnchorTop
	AnchorTopRight
	AnchorLeft
	AnchorCentre
	AnchorRight
	AnchorBottomLeft
	AnchorBottom
	AnchorBottomRight
)

func anchorOffset(anchor Anchor, growX, growY int) Point {
	if anchor < AnchorTopLeft || anchor > AnchorBottomRight {
		anchor = AnchorTopLeft
	}
	along := func(position, grow int) int {
		switch position {
		case 1:
			return grow / 2
		case 2:
			return grow
		}
		return 0
	}
	return Point{along(int(anchor)%3, growX), along(int(anchor)/3, growY)}
}

func (c *Canvas) replaceContent(width, height int, source *Canvas, at Point) {
	c.width, c.height = width, height
	c.pixels = c.blankPixels(width, height)
	c.Blit(source, at, false)
}

func (c *Canvas) Resize(width, height int, anchor Anchor) Rect {
	width, height = clampInt(width, 1, MaxSide), clampInt(height, 1, MaxSide)
	if width == c.width && height == c.height {
		return Rect{}
	}
	previous := c.Clone()
	c.replaceContent(width, height, previous, anchorOffset(anchor, width-previous.width, height-previous.height))
	return c.Bounds().Union(previous.Bounds())
}

func (c *Canvas) Crop(region Rect) Rect {
	region = region.Intersect(c.Bounds())
	if region.Empty() || region == c.Bounds() {
		return Rect{}
	}
	previous := c.Clone()
	c.replaceContent(region.W, region.H, previous, Point{-region.X, -region.Y})
	return previous.Bounds()
}

func (c *Canvas) ContentBounds() Rect {
	content := Rect{}
	for y := 0; y < c.height; y++ {
		for x := 0; x < c.width; x++ {
			if !c.IsTransparent(c.pixels[y*c.width+x]) {
				content = content.Union(Rect{x, y, 1, 1})
			}
		}
	}
	return content
}

func (c *Canvas) CropToContent() Rect { return c.Crop(c.ContentBounds()) }

func (c *Canvas) resample(width, height int, source func(x, y int) (int, int)) Rect {
	previous := c.Clone()
	c.width, c.height = width, height
	c.pixels = make([]uint8, width*height)
	for y := 0; y < height; y++ {
		for x := 0; x < width; x++ {
			sx, sy := source(x, y)
			c.pixels[y*width+x] = previous.pixels[sy*previous.width+sx]
		}
	}
	return c.Bounds().Union(previous.Bounds())
}

func (c *Canvas) ScaleDouble() Rect {
	if c.width*2 > MaxSide || c.height*2 > MaxSide {
		return Rect{}
	}
	return c.resample(c.width*2, c.height*2, func(x, y int) (int, int) { return x / 2, y / 2 })
}

func (c *Canvas) ScaleHalf() Rect {
	if c.width == 1 && c.height == 1 {
		return Rect{}
	}
	return c.resample((c.width+1)/2, (c.height+1)/2, func(x, y int) (int, int) { return x * 2, y * 2 })
}

func (c *Canvas) FlipHorizontal() Rect {
	w, h := c.width, c.height
	return c.resample(w, h, func(x, y int) (int, int) { return w - 1 - x, y })
}

func (c *Canvas) FlipVertical() Rect {
	w, h := c.width, c.height
	return c.resample(w, h, func(x, y int) (int, int) { return x, h - 1 - y })
}

func (c *Canvas) Rotate(clockwise bool) Rect {
	w, h := c.width, c.height
	if clockwise {
		return c.resample(h, w, func(x, y int) (int, int) { return y, h - 1 - x })
	}
	return c.resample(h, w, func(x, y int) (int, int) { return w - 1 - y, x })
}

func (c *Canvas) Shift(dx, dy int, wrap bool) Rect {
	w, h := c.width, c.height
	if wrap {
		dx, dy = floorMod(dx, w), floorMod(dy, h)
	}
	if dx == 0 && dy == 0 {
		return Rect{}
	}
	previous := c.Clone()
	if !wrap {
		c.pixels = c.blankPixels(w, h)
		c.Blit(previous, Point{clampInt(dx, -w, w), clampInt(dy, -h, h)}, false)
		return c.Bounds()
	}
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			c.pixels[((y+dy)%h)*w+(x+dx)%w] = previous.pixels[y*w+x]
		}
	}
	return c.Bounds()
}

func (c *Canvas) Clear() Rect {
	transparent := c.TransparentIndex()
	changed := Rect{}
	for offset, pixel := range c.pixels {
		if pixel != transparent {
			c.pixels[offset] = transparent
			changed = changed.Union(Rect{offset % c.width, offset / c.width, 1, 1})
		}
	}
	return changed
}

func (c *Canvas) ClearRegion(region Rect) Rect {
	region = region.Intersect(c.Bounds())
	transparent := c.TransparentIndex()
	changed := Rect{}
	for y := region.Y; y < region.Bottom(); y++ {
		for x := region.X; x < region.Right(); x++ {
			if offset := y*c.width + x; c.pixels[offset] != transparent {
				c.pixels[offset] = transparent
				changed = changed.Union(Rect{x, y, 1, 1})
			}
		}
	}
	return changed
}
