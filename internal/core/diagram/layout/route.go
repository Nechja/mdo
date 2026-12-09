package layout

import (
	"mdoffice/internal/core/diagram/graph"
)

const (
	dirUp = iota
	dirDown
	dirLeft
	dirRight
)

var (
	stepX = [4]int{0, 0, -1, 1}
	stepY = [4]int{-1, 1, 0, 0}
)

func opposite(d int) int { return d ^ 1 }

func turns(d int) [2]int {
	if d < 2 {
		return [2]int{dirLeft, dirRight}
	}
	return [2]int{dirUp, dirDown}
}

func vertical(d int) bool { return d < 2 }

const (
	routeStates   = 200000
	reserveStates = 150
)

const (
	costBend   = 6
	costCross  = 5
	costNear   = 2
	costFrame  = 2
	costOffset = 2
	costBeside = 2
	costTitle  = 8
)

type router struct {
	x0, y0, w, h int
	blocked      []bool
	near         []bool
	frameH       []bool
	frameV       []bool
	hard         []bool
	soft         []bool
	mask         []uint8
	owner        []int32
	states       []searchState
	gen          uint32
	goalMark     []uint32
	relaxed      bool
	spent        int
	limit        int
	greed        int32
	prefer       int
	buckets      [][]heapItem
	lowest       int
	queued       int
}

type searchState struct {
	stamp     uint32
	g, parent int32
}

type heapItem struct {
	f, g  int32
	state int32
	done  bool
}

func newRouter(bounds graph.Rect) *router {
	n := bounds.W * bounds.H
	return &router{
		x0: bounds.X, y0: bounds.Y, w: bounds.W, h: bounds.H,
		blocked: make([]bool, n), near: make([]bool, n), frameH: make([]bool, n), frameV: make([]bool, n),
		hard: make([]bool, n), soft: make([]bool, n), mask: make([]uint8, n), owner: make([]int32, n),
		goalMark: make([]uint32, n*4),
		states:   make([]searchState, n*4), greed: 1, prefer: -1,
	}
}

func (r *router) index(x, y int) int {
	if x < r.x0 || y < r.y0 || x >= r.x0+r.w || y >= r.y0+r.h {
		return -1
	}
	return (y-r.y0)*r.w + (x - r.x0)
}

func (r *router) cellXY(i int) (int, int) { return i%r.w + r.x0, i/r.w + r.y0 }

func (r *router) addBox(b graph.Rect) {
	for y := b.Y - 1; y <= b.Bottom(); y++ {
		for x := b.X - 1; x <= b.Right(); x++ {
			i := r.index(x, y)
			if i < 0 {
				continue
			}
			if x >= b.X && x < b.Right() && y >= b.Y && y < b.Bottom() {
				r.blocked[i] = true
			} else {
				r.near[i] = true
			}
		}
	}
}

func (r *router) addFrame(f graph.Rect, titleWidth int) {
	for y := f.Y - 1; y <= f.Bottom(); y++ {
		for x := f.X - 1; x <= f.Right(); x++ {
			edgeX := x == f.X-1 || x == f.X+1 || x == f.Right() || x == f.Right()-2
			edgeY := y == f.Y-1 || y == f.Y+1 || y == f.Bottom() || y == f.Bottom()-2
			if i := r.index(x, y); i >= 0 && (edgeX || edgeY) {
				r.near[i] = true
			}
		}
	}
	for x := f.X; x < f.Right(); x++ {
		if i := r.index(x, f.Y); i >= 0 {
			r.frameH[i] = true
			switch {
			case x <= f.X+1 || x >= f.Right()-2:
				r.hard[i] = true
			case x < f.X+titleWidth+6:
				r.soft[i] = true
			}
		}
		if i := r.index(x, f.Bottom()-1); i >= 0 {
			r.frameH[i] = true
			if x <= f.X+1 || x >= f.Right()-2 {
				r.hard[i] = true
			}
		}
	}
	for y := f.Y; y < f.Bottom(); y++ {
		for _, x := range []int{f.X, f.Right() - 1} {
			if i := r.index(x, y); i >= 0 {
				r.frameV[i] = true
				if y <= f.Y+1 || y >= f.Bottom()-2 {
					r.hard[i] = true
				}
			}
		}
	}
}

func (r *router) passable(i, move int, owner int32) (int32, bool) {
	if i < 0 {
		return 0, false
	}
	x, y := r.cellXY(i)
	return r.passableAt(i, x, y, move, owner)
}

func (r *router) passableAt(i, x, y, move int, owner int32) (int32, bool) {
	if i < 0 || r.blocked[i] || r.hard[i] {
		return 0, false
	}
	cost := int32(0)
	if r.frameH[i] {
		if !vertical(move) {
			return 0, false
		}
		cost += costFrame
	}
	if r.frameV[i] {
		if vertical(move) {
			return 0, false
		}
		cost += costFrame
	}
	if m := r.mask[i]; m != 0 && r.owner[i] != owner {
		switch {
		case m == 3 && !vertical(move):
			cost += costCross
		case m == 12 && vertical(move):
			cost += costCross
		case r.relaxed:
			cost += 30
		default:
			return 0, false
		}
	}
	if r.near[i] {
		cost += costNear
	}
	if r.soft[i] {
		cost += costTitle
	}
	if r.greed > 1 {
		return cost, true
	}
	var bits uint8 = 12
	if vertical(move) {
		bits = 3
	}
	for _, side := range turns(move) {
		if j := r.index(x+stepX[side], y+stepY[side]); j >= 0 && r.mask[j]&bits != 0 && r.owner[j] != owner {
			cost += costBeside
		}
	}
	return cost, true
}

func (r *router) straightOnly(i int, owner int32) bool {
	if r.relaxed {
		return false
	}
	return r.frameH[i] || r.frameV[i] || (r.mask[i] != 0 && r.owner[i] != owner)
}

type port struct {
	cells []int
	dir   int
	cost  int32
}

type endpoint struct {
	rect  graph.Rect
	shape graph.Shape
}

func sidePorts(e endpoint, side int) []graph.Point {
	r := e.rect
	var out []graph.Point
	tip := false
	switch e.shape {
	case graph.ShapeDiamond, graph.ShapeHexagon, graph.ShapeCircle, graph.ShapeDoubleCircle:
		tip = true
	}
	switch side {
	case dirUp, dirDown:
		y := r.Y - 1
		if side == dirDown {
			y = r.Bottom()
		}
		inset := 2
		if e.shape == graph.ShapeParallelogram || e.shape == graph.ShapeParallelogramAlt || e.shape == graph.ShapeTrapezoid || e.shape == graph.ShapeTrapezoidAlt {
			inset = 3
		}
		if !tip && r.W > 2*inset {
			for x := r.X + inset; x <= r.Right()-1-inset; x++ {
				out = append(out, graph.Point{X: x, Y: y})
			}
		}
		if len(out) == 0 {
			out = append(out, graph.Point{X: r.X + r.W/2, Y: y})
		}
	default:
		x := r.X - 1
		if side == dirRight {
			x = r.Right()
		}
		ylo, yhi := r.Y+1, r.Bottom()-2
		if r.H <= 2 {
			ylo, yhi = r.Y, r.Bottom()-1
		}
		switch e.shape {
		case graph.ShapeDiamond, graph.ShapeHexagon, graph.ShapeCircle, graph.ShapeDoubleCircle, graph.ShapeStadium, graph.ShapeAsymmetric:
			ylo = r.Y + (r.H-1)/2
			yhi = ylo
		}
		for y := ylo; y <= yhi; y++ {
			out = append(out, graph.Point{X: x, Y: y})
		}
	}
	return out
}

func centerOf(r graph.Rect, side int) graph.Point {
	return graph.Point{X: r.X + r.W/2, Y: r.Y + (r.H-1)/2}
}

func abs(v int) int {
	if v < 0 {
		return -v
	}
	return v
}

func faces(from, to graph.Rect, side int) bool {
	c := to.Center()
	switch side {
	case dirUp:
		return c.Y < from.Y
	case dirDown:
		return c.Y >= from.Bottom()
	case dirLeft:
		return c.X < from.X
	}
	return c.X >= from.Right()
}

func sidePenalty(side, flow int, from, to graph.Rect) int32 {
	f := faces(from, to, side)
	switch {
	case side == flow && f:
		return 0
	case f:
		return 3
	case side == flow:
		return 5
	}
	return 12
}

func (r *router) starts(src endpoint, other graph.Rect, flow, run int, owner int32) []port {
	var out []port
	c := centerOf(src.rect, 0)
	for side := 0; side < 4; side++ {
		pen := sidePenalty(side, flow, src.rect, other)
		switch {
		case side == r.prefer:
			pen = 0
		case r.prefer >= 0:
			pen += 8
		}
		for _, p := range sidePorts(src, side) {
			var cells []int
			ok := true
			for k := 0; k <= run; k++ {
				i := r.index(p.X+stepX[side]*k, p.Y+stepY[side]*k)
				if _, pass := r.passable(i, side, owner); !pass || (r.mask[i] != 0 && r.owner[i] != owner && !r.relaxed) {
					ok = false
					break
				}
				cells = append(cells, i)
			}
			if !ok {
				continue
			}
			off := abs(p.X-c.X) + abs(p.Y-c.Y)
			out = append(out, port{cells: cells, dir: side, cost: pen*2 + int32(off)*costOffset + int32(run)})
		}
	}
	return out
}

func (r *router) goals(dst endpoint, other graph.Rect, flow, approach int, owner int32) map[int32]port {
	out := map[int32]port{}
	c := centerOf(dst.rect, 0)
	for side := 0; side < 4; side++ {
		pen := sidePenalty(side, opposite(flow), dst.rect, other)
		switch {
		case side == r.prefer:
			pen = 0
		case r.prefer >= 0:
			pen += 8
		}
		inward := opposite(side)
		for _, p := range sidePorts(dst, side) {
			var cells []int
			ok := true
			for k := approach - 1; k >= 0; k-- {
				i := r.index(p.X+stepX[side]*k, p.Y+stepY[side]*k)
				if _, pass := r.passable(i, inward, owner); !pass {
					ok = false
					break
				}
				if r.mask[i] != 0 && r.owner[i] != owner && !r.relaxed {
					ok = false
					break
				}
				cells = append(cells, i)
			}
			if !ok {
				continue
			}
			off := abs(p.X-c.X) + abs(p.Y-c.Y)
			key := int32(cells[0]*4 + inward)
			cost := pen*2 + int32(off)*costOffset
			if old, seen := out[key]; !seen || cost < old.cost {
				out[key] = port{cells: cells, dir: inward, cost: cost}
			}
		}
	}
	return out
}

func (r *router) push(it heapItem) {
	f := int(it.f)
	if f < 0 {
		f = 0
	}
	for f >= len(r.buckets) {
		r.buckets = append(r.buckets, nil)
	}
	r.buckets[f] = append(r.buckets[f], it)
	if f < r.lowest {
		r.lowest = f
	}
	r.queued++
}

func (r *router) pop() heapItem {
	for len(r.buckets[r.lowest]) == 0 {
		r.lowest++
	}
	bucket := r.buckets[r.lowest]
	it := bucket[len(bucket)-1]
	r.buckets[r.lowest] = bucket[:len(bucket)-1]
	r.queued--
	return it
}

func (r *router) resetQueue() {
	for i := range r.buckets {
		r.buckets[i] = r.buckets[i][:0]
	}
	r.lowest, r.queued = 0, 0
}

func (r *router) exhausted() bool { return r.limit > 0 && r.spent >= r.limit }

func (r *router) search(starts []port, goals map[int32]port, target graph.Rect, window graph.Rect, owner int32, budget int) []int {
	if r.exhausted() {
		budget = min(budget, reserveStates)
	} else if r.limit > 0 {
		budget = min(budget, r.limit-r.spent)
	}
	cells, expanded := r.searchWithin(starts, goals, target, window, owner, budget)
	r.spent += expanded
	return cells
}

func (r *router) searchWithin(starts []port, goals map[int32]port, target graph.Rect, window graph.Rect, owner int32, budget int) ([]int, int) {
	r.gen++
	r.resetQueue()
	for key := range goals {
		r.goalMark[key] = r.gen
	}
	heur := func(i int) int32 {
		x, y := r.cellXY(i)
		dx := max(0, target.X-1-x, x-target.Right())
		dy := max(0, target.Y-1-y, y-target.Bottom())
		return int32(dx+dy) * r.greed
	}
	startOf := map[int32]int{}
	for k, s := range starts {
		last := s.cells[len(s.cells)-1]
		st := int32(last*4 + s.dir)
		if r.states[st].stamp == r.gen && r.states[st].g <= s.cost {
			continue
		}
		r.states[st] = searchState{stamp: r.gen, g: s.cost, parent: -1}
		startOf[st] = k
		r.push(heapItem{f: s.cost + heur(last), g: s.cost, state: st})
	}
	expanded := 0
	for r.queued > 0 {
		it := r.pop()
		if it.done {
			return r.unwind(it.state, starts, startOf, goals), expanded
		}
		if r.states[it.state].stamp == r.gen && it.g > r.states[it.state].g {
			continue
		}
		expanded++
		if expanded > budget {
			return nil, expanded
		}
		cell, dir := int(it.state/4), int(it.state%4)
		if r.goalMark[it.state] == r.gen {
			gp := goals[it.state]
			r.push(heapItem{f: it.g + gp.cost, g: it.g + gp.cost, state: it.state, done: true})
		}
		x, y := r.cellXY(cell)
		var moves [3]int
		moves[0] = dir
		count := 1
		if !r.straightOnly(cell, owner) {
			t := turns(dir)
			moves[1], moves[2] = t[0], t[1]
			count = 3
		}
		for _, nd := range moves[:count] {
			nx, ny := x+stepX[nd], y+stepY[nd]
			if nx < window.X || ny < window.Y || nx >= window.Right() || ny >= window.Bottom() {
				continue
			}
			ni := r.index(nx, ny)
			if ni < 0 {
				continue
			}
			extra, ok := r.passableAt(ni, nx, ny, nd, owner)
			if !ok {
				continue
			}
			ng := it.g + 1 + extra
			if nd != dir {
				ng += costBend
			}
			st := int32(ni*4 + nd)
			if r.states[st].stamp == r.gen && r.states[st].g <= ng {
				continue
			}
			r.states[st] = searchState{stamp: r.gen, g: ng, parent: it.state}
			r.push(heapItem{f: ng + heur(ni), g: ng, state: st})
		}
	}
	return nil, expanded
}

func (r *router) unwind(state int32, starts []port, startOf map[int32]int, goals map[int32]port) []int {
	var rev []int
	s := state
	for {
		rev = append(rev, int(s/4))
		p := r.states[s].parent
		if p < 0 {
			break
		}
		s = p
	}
	st := starts[startOf[s]]
	var cells []int
	cells = append(cells, st.cells[:len(st.cells)-1]...)
	for i := len(rev) - 1; i >= 0; i-- {
		cells = append(cells, rev[i])
	}
	cells = append(cells, goals[state].cells[1:]...)
	return cells
}

func (r *router) mark(cells []int, owner int32, firstDir, lastDir int) {
	set := func(i int, bit uint8) {
		if r.mask[i] == 0 {
			r.owner[i] = owner
		}
		r.mask[i] |= bit
	}
	for k := 0; k+1 < len(cells); k++ {
		ax, ay := r.cellXY(cells[k])
		bx, by := r.cellXY(cells[k+1])
		d := directionOf(bx-ax, by-ay)
		set(cells[k], 1<<d)
		set(cells[k+1], 1<<opposite(d))
	}
	if len(cells) > 0 {
		set(cells[0], 1<<firstDir)
		set(cells[len(cells)-1], 1<<lastDir)
	}
}

func directionOf(dx, dy int) int {
	switch {
	case dy < 0:
		return dirUp
	case dy > 0:
		return dirDown
	case dx < 0:
		return dirLeft
	}
	return dirRight
}

func (r *router) points(cells []int) []graph.Point {
	var pts []graph.Point
	for k, c := range cells {
		x, y := r.cellXY(c)
		p := graph.Point{X: x, Y: y}
		if k > 0 && k < len(cells)-1 {
			px, py := r.cellXY(cells[k-1])
			nx, ny := r.cellXY(cells[k+1])
			if (px == x && x == nx) || (py == y && y == ny) {
				continue
			}
		}
		pts = append(pts, p)
	}
	return pts
}
