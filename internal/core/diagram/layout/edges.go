package layout

import (
	"sort"

	"mdoffice/internal/core/diagram/graph"
)

type routedEdge struct {
	index int
	cells []int
	pts   []graph.Point
}

func flowDir(d graph.Direction) int {
	switch d {
	case graph.BottomUp:
		return dirUp
	case graph.LeftRight:
		return dirRight
	case graph.RightLeft:
		return dirLeft
	}
	return dirDown
}

func (g *graphLayout) endpoint(id string) (endpoint, int, bool) {
	if i, ok := g.nodeIndex[id]; ok {
		return endpoint{rect: g.rects[i], shape: g.d.Nodes[i].Shape}, i, true
	}
	if i, ok := g.groupIndex[id]; ok {
		return endpoint{rect: g.frames[i], shape: graph.ShapeRect}, len(g.d.Nodes) + i, true
	}
	return endpoint{}, 0, false
}

func (g *graphLayout) contentBounds() graph.Rect {
	var b graph.Rect
	have := false
	for i := range g.rects {
		if g.nodeIndex[g.d.Nodes[i].ID] == i {
			b, have = union(b, g.rects[i], have), true
		}
	}
	for i := range g.frames {
		b, have = union(b, g.frames[i], have), true
	}
	return b
}

func (g *graphLayout) route(pinned bool) ([]graph.Path, *router) {
	b := g.contentBounds()
	bounds := grow(b, graph.Point{X: 8, Y: 4})
	if pinned {
		bounds.W -= max(0, -bounds.X)
		bounds.H -= max(0, -bounds.Y)
		bounds.X, bounds.Y = max(0, bounds.X), max(0, bounds.Y)
	}
	r := newRouter(bounds)
	r.limit = routeStates
	if len(g.d.Edges) > 80 {
		r.greed = 3
	}
	for i := range g.rects {
		if g.nodeIndex[g.d.Nodes[i].ID] == i {
			r.addBox(g.rects[i])
		}
	}
	for i, f := range g.frames {
		r.addFrame(f, Width(groupTitle(g.d.Groups[i])))
	}
	type job struct {
		index int
		dist  int
	}
	var jobs []job
	for i, e := range g.d.Edges {
		a, _, okA := g.endpoint(e.From)
		b, _, okB := g.endpoint(e.To)
		if !okA || !okB {
			continue
		}
		ca, cb := a.rect.Center(), b.rect.Center()
		jobs = append(jobs, job{i, abs(ca.X-cb.X) + 2*abs(ca.Y-cb.Y)})
	}
	sort.SliceStable(jobs, func(a, b int) bool { return jobs[a].dist < jobs[b].dist })
	paths := make([]graph.Path, len(g.d.Edges))
	done := make([]bool, len(g.d.Edges))
	pairs := map[[2]string]int{}
	flow := flowDir(g.dir)
	for _, j := range jobs {
		e := g.d.Edges[j.index]
		src, si, _ := g.endpoint(e.From)
		dst, _, _ := g.endpoint(e.To)
		owner := int32(si + 1)
		key := [2]string{e.From, e.To}
		if pairs[key] > 0 || e.Label != "" {
			owner = int32(-1 - j.index)
		}
		pairs[key]++
		var cells []int
		if e.From == e.To {
			cells = g.selfLoop(r, src.rect)
		} else {
			run, approach := g.sp.leave, g.sp.approach
			if isER(e.Tail) || e.TailLabel != "" {
				run = 2
			}
			if isER(e.Head) || e.HeadLabel != "" {
				approach = 3
			}
			cells = g.routeOne(r, src, dst, flow, run, approach, owner)
		}
		if len(cells) < 2 {
			if r.exhausted() {
				g.unrouted++
			}
			continue
		}
		first := directionOf(0, 0)
		if x0, y0 := r.cellXY(cells[0]); true {
			first = towardRect(x0, y0, src.rect)
		}
		xl, yl := r.cellXY(cells[len(cells)-1])
		r.mark(cells, owner, first, towardRect(xl, yl, dst.rect))
		paths[j.index] = graph.Path{Edge: j.index, Points: r.points(cells), Stroke: e.Stroke, Head: e.Head, Tail: e.Tail,
			HeadLabel: e.HeadLabel, TailLabel: e.TailLabel}
		done[j.index] = true
	}
	var out []graph.Path
	for i := range paths {
		if done[i] {
			out = append(out, paths[i])
		}
	}
	return out, r
}

func towardRect(x, y int, rect graph.Rect) int {
	switch {
	case y < rect.Y:
		return dirDown
	case y >= rect.Bottom():
		return dirUp
	case x < rect.X:
		return dirRight
	}
	return dirLeft
}

func groupTitle(gr *graph.Group) string {
	if gr.Label != "" {
		return gr.Label
	}
	return gr.ID
}

func backward(src, dst graph.Rect, flow int) bool {
	c := dst.Center()
	switch flow {
	case dirDown:
		return c.Y < src.Y
	case dirUp:
		return c.Y >= src.Bottom()
	case dirRight:
		return c.X < src.X
	}
	return c.X >= src.Right()
}

func (g *graphLayout) routeOne(r *router, src, dst endpoint, flow, run, approach int, owner int32) []int {
	r.prefer = -1
	if backward(src.rect, dst.rect, flow) {
		r.prefer = dirRight
		if !vertical(flow) {
			r.prefer = dirDown
		}
	}
	defer func() { r.prefer = -1 }()
	starts := r.starts(src, dst.rect, flow, run, owner)
	goals := r.goals(dst, src.rect, flow, approach, owner)
	if len(starts) == 0 || len(goals) == 0 {
		starts = r.starts(src, dst.rect, flow, 0, owner)
		goals = r.goals(dst, src.rect, flow, 1, owner)
	}
	near := union(src.rect, dst.rect, true)
	window := grow(near, graph.Point{X: 12, Y: 6})
	if cells := r.search(starts, goals, dst.rect, window, owner, 6000); cells != nil {
		return cells
	}
	if r.exhausted() {
		return nil
	}
	full := graph.Rect{X: r.x0, Y: r.y0, W: r.w, H: r.h}
	if cells := r.search(starts, goals, dst.rect, full, owner, 12000); cells != nil {
		return cells
	}
	r.relaxed = true
	defer func() { r.relaxed = false }()
	starts = r.starts(src, dst.rect, flow, 0, owner)
	goals = r.goals(dst, src.rect, flow, 1, owner)
	if len(starts) == 0 || len(goals) == 0 {
		return nil
	}
	return r.search(starts, goals, dst.rect, full, owner, 60000)
}

func (g *graphLayout) selfLoop(r *router, box graph.Rect) []int {
	y := box.Y + (box.H-1)/2
	right := box.Right()
	below := box.Bottom()
	cx := box.X + box.W*3/4
	if cx >= right-1 {
		cx = box.X + box.W/2
	}
	var cells []int
	add := func(x, y int) bool {
		i := r.index(x, y)
		if i < 0 || r.blocked[i] {
			return false
		}
		cells = append(cells, i)
		return true
	}
	ok := true
	for x := right; x <= right+2 && ok; x++ {
		ok = add(x, y)
	}
	for yy := y + 1; yy <= below+1 && ok; yy++ {
		ok = add(right+2, yy)
	}
	for x := right + 1; x >= cx && ok; x-- {
		ok = add(x, below+1)
	}
	if ok {
		ok = add(cx, below)
	}
	if !ok {
		return nil
	}
	return cells
}
