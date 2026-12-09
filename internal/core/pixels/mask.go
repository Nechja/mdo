package pixels

import "slices"

type Mask struct {
	bounds Rect
	bits   []bool
}

func NewMask(bounds Rect) *Mask {
	bounds = limitRect(bounds)
	return &Mask{bounds: bounds, bits: make([]bool, bounds.W*bounds.H)}
}

func (m *Mask) Bounds() Rect {
	if m == nil {
		return Rect{}
	}
	return m.bounds
}

func (m *Mask) Has(p Point) bool {
	if m == nil || !m.bounds.Contains(p) {
		return false
	}
	return m.bits[(p.Y-m.bounds.Y)*m.bounds.W+(p.X-m.bounds.X)]
}

func (m *Mask) Add(p Point) {
	if m == nil || !m.bounds.Contains(p) {
		return
	}
	m.bits[(p.Y-m.bounds.Y)*m.bounds.W+(p.X-m.bounds.X)] = true
}

func (m *Mask) Points() []Point {
	if m == nil {
		return nil
	}
	var points []Point
	for offset, set := range m.bits {
		if set {
			points = append(points, Point{m.bounds.X + offset%m.bounds.W, m.bounds.Y + offset/m.bounds.W})
		}
	}
	return points
}

func (m *Mask) Extent() Rect {
	extent := Rect{}
	for _, p := range m.Points() {
		extent = extent.Union(Rect{p.X, p.Y, 1, 1})
	}
	return extent
}

func (m *Mask) mirror(s Symmetry) {
	if m == nil || (!s.Horizontal && !s.Vertical) {
		return
	}
	original := slices.Clone(m.bits)
	w, h := m.bounds.W, m.bounds.H
	for offset, set := range original {
		if !set {
			continue
		}
		x, y := offset%w, offset/w
		if s.Horizontal {
			m.bits[y*w+(w-1-x)] = true
		}
		if s.Vertical {
			m.bits[(h-1-y)*w+x] = true
		}
		if s.Horizontal && s.Vertical {
			m.bits[(h-1-y)*w+(w-1-x)] = true
		}
	}
}
