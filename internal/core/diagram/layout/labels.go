package layout

import (
	"sort"

	"mdoffice/internal/core/diagram/graph"
)

type labelBoard struct {
	r      *router
	taken  map[graph.Point]bool
	shared map[graph.Point]int
}

func newLabelBoard(r *router, paths []graph.Path) *labelBoard {
	b := &labelBoard{r: r, taken: map[graph.Point]bool{}, shared: map[graph.Point]int{}}
	for _, p := range paths {
		seen := map[graph.Point]bool{}
		for _, c := range expand(p.Points) {
			if !seen[c] {
				seen[c] = true
				b.shared[c]++
			}
		}
	}
	return b
}

func (b *labelBoard) free(rect graph.Rect, own map[graph.Point]bool, allowOwn func(graph.Point) bool) bool {
	for y := rect.Y; y < rect.Bottom(); y++ {
		for x := rect.X; x < rect.Right(); x++ {
			p := graph.Point{X: x, Y: y}
			if b.taken[p] {
				return false
			}
			i := b.r.index(x, y)
			if i < 0 {
				continue
			}
			if b.r.blocked[i] || b.r.frameH[i] || b.r.frameV[i] {
				return false
			}
			if b.r.mask[i] != 0 {
				if !own[p] || allowOwn == nil || !allowOwn(p) || b.shared[p] > 1 {
					return false
				}
			}
		}
	}
	return true
}

func (b *labelBoard) take(rect graph.Rect) {
	for y := rect.Y; y < rect.Bottom(); y++ {
		for x := rect.X; x < rect.Right(); x++ {
			b.taken[graph.Point{X: x, Y: y}] = true
		}
	}
}

func expand(pts []graph.Point) []graph.Point {
	var out []graph.Point
	for k := 0; k+1 < len(pts); k++ {
		a, c := pts[k], pts[k+1]
		dx, dy := sign(c.X-a.X), sign(c.Y-a.Y)
		for p := a; p != c; p = (graph.Point{X: p.X + dx, Y: p.Y + dy}) {
			out = append(out, p)
		}
	}
	if len(pts) > 0 {
		out = append(out, pts[len(pts)-1])
	}
	return out
}

func sign(v int) int {
	switch {
	case v < 0:
		return -1
	case v > 0:
		return 1
	}
	return 0
}

func (b *labelBoard) place(p *graph.Path, label []string) {
	skip := 1
	switch {
	case isER(p.Tail):
		skip = 2
	case p.Tail != graph.HeadNone:
		skip = 2
	}
	if len(label) == 0 {
		return
	}
	p.Label = label
	cells := expand(p.Points)
	w, h := widest(label), len(label)
	own := map[graph.Point]bool{}
	axis := map[graph.Point]int{}
	for k, c := range cells {
		own[c] = true
		if k < skip || k >= len(cells)-2 {
			axis[c] = -1
			continue
		}
		pr, nx := cells[k-1], cells[k+1]
		switch {
		case pr.X == c.X && nx.X == c.X:
			axis[c] = 1
		case pr.Y == c.Y && nx.Y == c.Y:
			axis[c] = 2
		default:
			axis[c] = -1
		}
	}
	order := make([]int, 0, len(cells))
	type run struct{ mid, length int }
	var runs []run
	start := 0
	for k := 1; k <= len(cells); k++ {
		if k == len(cells) || (k+1 < len(cells) && cells[k-1].X != cells[k+1].X && cells[k-1].Y != cells[k+1].Y) || k == len(cells)-1 {
			runs = append(runs, run{(start + k) / 2, k - start})
			start = k
		}
	}
	sort.SliceStable(runs, func(i, j int) bool { return runs[i].length > runs[j].length })
	for _, r := range runs {
		if r.mid >= 0 && r.mid < len(cells) {
			order = append(order, r.mid)
		}
	}
	mid := len(cells) / 2
	for d := 0; d < len(cells); d++ {
		for _, k := range []int{mid - d, mid + d} {
			if k >= 0 && k < len(cells) && (d == 0 && k == mid || d > 0) {
				order = append(order, k)
			}
		}
	}
	try := func(rect graph.Rect, allow func(graph.Point) bool) bool {
		padded := graph.Rect{X: rect.X - 1, Y: rect.Y, W: rect.W + 2, H: rect.H}
		if !b.free(padded, own, allow) {
			return false
		}
		b.take(padded)
		p.LabelAt = graph.Point{X: rect.X, Y: rect.Y}
		return true
	}
	for _, k := range order {
		c := cells[k]
		switch axis[c] {
		case 1:
			rect := graph.Rect{X: c.X - w/2, Y: c.Y - (h-1)/2, W: w, H: h}
			if try(rect, func(q graph.Point) bool { return q.X == c.X && axis[q] == 1 }) {
				return
			}
		case 2:
			rect := graph.Rect{X: c.X - w/2, Y: c.Y - (h-1)/2, W: w, H: h}
			if try(rect, func(q graph.Point) bool { return q.Y == c.Y && axis[q] == 2 }) {
				return
			}
		}
	}
	for _, k := range order {
		c := cells[k]
		var rects []graph.Rect
		switch axis[c] {
		case 1:
			rects = []graph.Rect{{X: c.X + 2, Y: c.Y - (h-1)/2, W: w, H: h}, {X: c.X - 1 - w, Y: c.Y - (h-1)/2, W: w, H: h}}
		case 2:
			rects = []graph.Rect{{X: c.X - w/2, Y: c.Y - h, W: w, H: h}, {X: c.X - w/2, Y: c.Y + 1, W: w, H: h}}
		}
		for _, rect := range rects {
			if try(rect, nil) {
				return
			}
		}
	}
	c := cells[mid]
	for radius := 1; radius <= max(b.r.w, b.r.h)+w; radius++ {
		for dy := -radius; dy <= radius; dy++ {
			for dx := -2 * radius; dx <= 2*radius; dx++ {
				if max(abs(dy), (abs(dx)+1)/2) != radius {
					continue
				}
				if try(graph.Rect{X: c.X + dx - w/2, Y: c.Y + dy - (h-1)/2, W: w, H: h}, nil) {
					return
				}
			}
		}
	}
	p.LabelAt = graph.Point{X: c.X - w/2, Y: c.Y - (h-1)/2}
	b.take(graph.Rect{X: p.LabelAt.X - 1, Y: p.LabelAt.Y, W: w + 2, H: h})
}

func (b *labelBoard) placeEnd(p *graph.Path, text string, atHead bool) graph.Point {
	cells := expand(p.Points)
	if len(cells) < 2 || text == "" {
		return graph.Point{}
	}
	end, prev := cells[0], cells[1]
	if atHead {
		end, prev = cells[len(cells)-1], cells[len(cells)-2]
	}
	w := Width(text)
	var cands []graph.Rect
	if end.X == prev.X {
		for _, y := range []int{end.Y, prev.Y} {
			cands = append(cands, graph.Rect{X: end.X + 2, Y: y, W: w, H: 1}, graph.Rect{X: end.X - 1 - w, Y: y, W: w, H: 1})
		}
	} else {
		for _, x := range []int{end.X, prev.X} {
			cands = append(cands, graph.Rect{X: x - w/2, Y: end.Y - 1, W: w, H: 1}, graph.Rect{X: x - w/2, Y: end.Y + 1, W: w, H: 1})
		}
	}
	for _, rect := range cands {
		if b.free(rect, nil, nil) {
			b.take(rect)
			return graph.Point{X: rect.X, Y: rect.Y}
		}
	}
	b.take(cands[0])
	return graph.Point{X: cands[0].X, Y: cands[0].Y}
}
