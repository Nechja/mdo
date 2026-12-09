package pixels

type BrushShape int

const (
	SquareBrush BrushShape = iota
	RoundBrush
)

const MaxBrushSize = 4

type Brush struct {
	Size  int
	Shape BrushShape
}

func (b Brush) Offsets() []Point {
	size := clampInt(b.Size, 1, MaxBrushSize)
	origin := (size - 1) / 2
	var offsets []Point
	for j := 0; j < size; j++ {
		for i := 0; i < size; i++ {
			dx, dy := 2*i+1-size, 2*j+1-size
			if b.Shape == RoundBrush && dx*dx+dy*dy > size*size-size {
				continue
			}
			offsets = append(offsets, Point{i - origin, j - origin})
		}
	}
	return offsets
}

type Symmetry struct{ Horizontal, Vertical bool }

type ShapeKind int

const (
	LineShape ShapeKind = iota
	RectangleShape
	EllipseShape
)

type Shape struct {
	Kind     ShapeKind
	From, To Point
	Filled   bool
	Brush    Brush
	Symmetry Symmetry
}

func LinePoints(from, to Point) []Point {
	a, b := limitPoint(from), limitPoint(to)
	if a.Y > b.Y || (a.Y == b.Y && a.X > b.X) {
		a, b = b, a
	}
	dx, dy := b.X-a.X, b.Y-a.Y
	stepX := 1
	if dx < 0 {
		stepX, dx = -1, -dx
	}
	points := make([]Point, 0, max(dx, dy)+1)
	deviation := dx - dy
	for p := a; ; {
		points = append(points, p)
		if p == b {
			return points
		}
		doubled := 2 * deviation
		if doubled > -dy {
			deviation -= dy
			p.X += stepX
		}
		if doubled < dx {
			deviation += dx
			p.Y++
		}
	}
}

func insideEllipse(box Rect, x, y int) bool {
	if !box.Contains(Point{x, y}) {
		return false
	}
	w, h := int64(box.W), int64(box.H)
	dx, dy := int64(2*(x-box.X)+1)-w, int64(2*(y-box.Y)+1)-h
	if w == 3 && h == 3 {
		return dx == 0 || dy == 0
	}
	onAxis := (dx >= -1 && dx <= 1) || (dy >= -1 && dy <= 1)
	return onAxis || dx*dx*h*h+dy*dy*w*w <= w*w*h*h
}

func onEllipseEdge(box Rect, x, y int) bool {
	return insideEllipse(box, x, y) &&
		!(insideEllipse(box, x-1, y) && insideEllipse(box, x+1, y) &&
			insideEllipse(box, x, y-1) && insideEllipse(box, x, y+1))
}

func (s Shape) Mask(clip Rect) *Mask {
	mask := NewMask(clip)
	clip = mask.bounds
	if clip.Empty() {
		return mask
	}
	from, to := limitPoint(s.From), limitPoint(s.To)
	box := RectFromCorners(from, to)
	offsets := s.Brush.Offsets()
	plot := func(p Point) {
		for _, offset := range offsets {
			mask.Add(p.Add(offset))
		}
	}
	reach := clip.grown(MaxBrushSize)
	switch s.Kind {
	case RectangleShape:
		if s.Filled {
			fillRegion(mask, box.Intersect(clip), func(int, int) bool { return true })
			break
		}
		for x := max(box.X, reach.X); x < min(box.Right(), reach.Right()); x++ {
			plot(Point{x, box.Y})
			plot(Point{x, box.Bottom() - 1})
		}
		for y := max(box.Y, reach.Y); y < min(box.Bottom(), reach.Bottom()); y++ {
			plot(Point{box.X, y})
			plot(Point{box.Right() - 1, y})
		}
	case EllipseShape:
		if s.Filled {
			fillRegion(mask, box.Intersect(clip), func(x, y int) bool { return insideEllipse(box, x, y) })
			break
		}
		region := box.Intersect(reach)
		for y := region.Y; y < region.Bottom(); y++ {
			for x := region.X; x < region.Right(); x++ {
				if onEllipseEdge(box, x, y) {
					plot(Point{x, y})
				}
			}
		}
	default:
		for _, p := range LinePoints(from, to) {
			plot(p)
		}
	}
	mask.mirror(s.Symmetry)
	return mask
}

func fillRegion(mask *Mask, region Rect, include func(x, y int) bool) {
	for y := region.Y; y < region.Bottom(); y++ {
		for x := region.X; x < region.Right(); x++ {
			if include(x, y) {
				mask.Add(Point{x, y})
			}
		}
	}
}
