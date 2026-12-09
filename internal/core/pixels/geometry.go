package pixels

const (
	MaxSide         = 1024
	MaxPaletteSize  = 256
	coordinateLimit = 4096
)

type Point struct{ X, Y int }

func (p Point) Add(q Point) Point { return Point{p.X + q.X, p.Y + q.Y} }

type Rect struct{ X, Y, W, H int }

func RectFromCorners(a, b Point) Rect {
	x0, x1 := ordered(a.X, b.X)
	y0, y1 := ordered(a.Y, b.Y)
	return Rect{x0, y0, x1 - x0 + 1, y1 - y0 + 1}
}

func (r Rect) Empty() bool { return r.W <= 0 || r.H <= 0 }

func (r Rect) Right() int { return r.X + r.W }

func (r Rect) Bottom() int { return r.Y + r.H }

func (r Rect) Contains(p Point) bool {
	return p.X >= r.X && p.Y >= r.Y && p.X < r.X+r.W && p.Y < r.Y+r.H
}

func (r Rect) Translate(dx, dy int) Rect { return Rect{r.X + dx, r.Y + dy, r.W, r.H} }

func (r Rect) Intersect(o Rect) Rect {
	if r.Empty() || o.Empty() {
		return Rect{}
	}
	x0, y0 := max(r.X, o.X), max(r.Y, o.Y)
	x1, y1 := min(r.Right(), o.Right()), min(r.Bottom(), o.Bottom())
	if x1 <= x0 || y1 <= y0 {
		return Rect{}
	}
	return Rect{x0, y0, x1 - x0, y1 - y0}
}

func (r Rect) Union(o Rect) Rect {
	if r.Empty() {
		if o.Empty() {
			return Rect{}
		}
		return o
	}
	if o.Empty() {
		return r
	}
	x0, y0 := min(r.X, o.X), min(r.Y, o.Y)
	x1, y1 := max(r.Right(), o.Right()), max(r.Bottom(), o.Bottom())
	return Rect{x0, y0, x1 - x0, y1 - y0}
}

func (r Rect) grown(by int) Rect {
	if r.Empty() {
		return Rect{}
	}
	return Rect{r.X - by, r.Y - by, r.W + 2*by, r.H + 2*by}
}

func ordered(a, b int) (int, int) {
	if a > b {
		return b, a
	}
	return a, b
}

func clampInt(v, low, high int) int {
	if v < low {
		return low
	}
	if v > high {
		return high
	}
	return v
}

func floorDiv(a, b int) int {
	q := a / b
	if a%b != 0 && (a < 0) != (b < 0) {
		q--
	}
	return q
}

func floorMod(a, b int) int { return a - floorDiv(a, b)*b }

func limitPoint(p Point) Point {
	return Point{clampInt(p.X, -coordinateLimit, coordinateLimit), clampInt(p.Y, -coordinateLimit, coordinateLimit)}
}

func limitRect(r Rect) Rect {
	if r.Empty() {
		return Rect{}
	}
	return Rect{
		clampInt(r.X, -coordinateLimit, coordinateLimit),
		clampInt(r.Y, -coordinateLimit, coordinateLimit),
		clampInt(r.W, 0, coordinateLimit),
		clampInt(r.H, 0, coordinateLimit),
	}
}
