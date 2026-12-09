package layout

import (
	"sort"

	"mdoffice/internal/core/diagram/graph"
)

type itemRef struct {
	group bool
	index int
}

type blockInfo struct {
	w, h       int
	contentX   int
	contentY   int
	items      []itemRef
	positions  []graph.Point
	placedRect graph.Rect
}

type graphLayout struct {
	unrouted   int
	d          *graph.Diagram
	o          Options
	sp         spacing
	dir        graph.Direction
	nodeIndex  map[string]int
	groupIndex map[string]int
	nodeParent []int
	groupPar   []int
	labels     [][]string
	sections   [][][]string
	sizes      []itemSize
	blocks     []blockInfo
	root       blockInfo
	rects      []graph.Rect
	frames     []graph.Rect
	depth      []int
}

func newGraphLayout(d *graph.Diagram, o Options) *graphLayout {
	dir := d.Direction
	if d.Kind == graph.Mindmap && dir == graph.TopDown {
		dir = graph.LeftRight
	}
	g := &graphLayout{d: d, o: o, dir: dir, sp: spacingFor(o, dir.Horizontal()),
		nodeIndex: map[string]int{}, groupIndex: map[string]int{}}
	for i, gr := range d.Groups {
		if _, dup := g.groupIndex[gr.ID]; !dup {
			g.groupIndex[gr.ID] = i
		}
	}
	for i, n := range d.Nodes {
		if _, dup := g.nodeIndex[n.ID]; !dup {
			g.nodeIndex[n.ID] = i
		}
	}
	g.groupPar = make([]int, len(d.Groups))
	for i, gr := range d.Groups {
		g.groupPar[i] = -1
		if p, ok := g.groupIndex[gr.Parent]; ok && gr.Parent != "" && p != i {
			g.groupPar[i] = p
		}
	}
	for i := range d.Groups {
		seen := 0
		for p := g.groupPar[i]; p >= 0; p = g.groupPar[p] {
			seen++
			if seen > len(d.Groups) {
				g.groupPar[i] = -1
				break
			}
		}
	}
	g.depth = make([]int, len(d.Groups))
	for i := range d.Groups {
		for p := g.groupPar[i]; p >= 0; p = g.groupPar[p] {
			g.depth[i]++
		}
	}
	g.nodeParent = make([]int, len(d.Nodes))
	limit := o.labelLimit()
	for i, n := range d.Nodes {
		g.nodeParent[i] = -1
		if p, ok := g.groupIndex[n.Parent]; ok && n.Parent != "" {
			g.nodeParent[i] = p
		}
		label := nodeLabel(n, limit)
		sections := sectionsOf(n, limit)
		g.labels = append(g.labels, label)
		g.sections = append(g.sections, sections)
		w, h := boxSize(n.Shape, label, sections, dir.Horizontal())
		g.sizes = append(g.sizes, itemSize{w, h})
	}
	g.blocks = make([]blockInfo, len(d.Groups))
	return g
}

func (g *graphLayout) itemsOf(level int) []itemRef {
	type keyed struct {
		ref  itemRef
		line int
		idx  int
	}
	var list []keyed
	for i := range g.d.Nodes {
		if g.nodeParent[i] == level && g.nodeIndex[g.d.Nodes[i].ID] == i {
			list = append(list, keyed{itemRef{false, i}, g.d.Nodes[i].Line, len(list)})
		}
	}
	for i := range g.d.Groups {
		if g.groupPar[i] == level && g.groupIndex[g.d.Groups[i].ID] == i {
			list = append(list, keyed{itemRef{true, i}, g.d.Groups[i].Line, len(list)})
		}
	}
	sort.SliceStable(list, func(a, b int) bool { return list[a].line < list[b].line })
	out := make([]itemRef, len(list))
	for i, k := range list {
		out[i] = k.ref
	}
	return out
}

func (g *graphLayout) parentOf(r itemRef) int {
	if r.group {
		return g.groupPar[r.index]
	}
	return g.nodeParent[r.index]
}

func (g *graphLayout) resolve(id string) (itemRef, bool) {
	if i, ok := g.nodeIndex[id]; ok {
		return itemRef{false, i}, true
	}
	if i, ok := g.groupIndex[id]; ok {
		return itemRef{true, i}, true
	}
	return itemRef{}, false
}

func (g *graphLayout) ancestorAt(level int, id string) (itemRef, bool) {
	r, ok := g.resolve(id)
	if !ok {
		return r, false
	}
	for steps := 0; steps <= len(g.d.Groups)+1; steps++ {
		p := g.parentOf(r)
		if p == level {
			return r, true
		}
		if p < 0 {
			return r, false
		}
		r = itemRef{true, p}
	}
	return r, false
}

func (g *graphLayout) edgeExtra(e *graph.Edge) int {
	extra := 0
	label := WrapLabel(e.Label, g.o.labelLimit())
	if len(label) > 0 {
		if g.dir.Horizontal() {
			extra = max(0, widest(label)+6-g.sp.rankGap)
		} else {
			extra = len(label) + 1
		}
	}
	if isER(e.Head) || isER(e.Tail) || e.HeadLabel != "" || e.TailLabel != "" {
		extra += 2
	}
	return extra
}

func isER(h graph.Head) bool { return h >= graph.HeadOne && h <= graph.HeadZeroOrMore }

func (g *graphLayout) layoutLevel(level int) blockInfo {
	items := g.itemsOf(level)
	sizes := make([]itemSize, len(items))
	pos := map[itemRef]int{}
	for i, it := range items {
		pos[it] = i
		if it.group {
			b := g.layoutLevel(it.index)
			g.blocks[it.index] = b
			sizes[i] = itemSize{b.w, b.h}
		} else {
			sizes[i] = g.sizes[it.index]
		}
	}
	var links []link
	for _, e := range g.d.Edges {
		a, okA := g.ancestorAt(level, e.From)
		b, okB := g.ancestorAt(level, e.To)
		if !okA || !okB || a == b {
			continue
		}
		links = append(links, link{from: pos[a], to: pos[b], minLen: max(1, e.MinLength), gapExtra: g.edgeExtra(e)})
	}
	points, w, h := layeredLayout(sizes, links, g.dir, g.sp)
	b := blockInfo{w: w, h: h, items: items, positions: points}
	if level >= 0 {
		title := Width(g.d.Groups[level].Label)
		if title == 0 {
			title = Width(g.d.Groups[level].ID)
		}
		inner := max(w, g.frameWidthFor(title)-2*g.sp.framePadX)
		b.contentX = g.sp.framePadX + (inner-w)/2
		b.contentY = g.sp.framePadY
		b.w = inner + 2*g.sp.framePadX
		b.h = max(h, 1) + 2*g.sp.framePadY
		if len(items) == 0 {
			b.h = 3
		}
	}
	return b
}

func (g *graphLayout) placeAll() {
	g.rects = make([]graph.Rect, len(g.d.Nodes))
	g.frames = make([]graph.Rect, len(g.d.Groups))
	g.root = g.layoutLevel(-1)
	g.placeBlock(g.root, 0, 0)
	g.applyPins()
	g.computeFrames()
}

func (g *graphLayout) placeBlock(b blockInfo, ox, oy int) {
	for i, it := range b.items {
		p := b.positions[i]
		x, y := ox+p.X, oy+p.Y
		if it.group {
			sub := g.blocks[it.index]
			g.blocks[it.index].placedRect = graph.Rect{X: x, Y: y, W: sub.w, H: sub.h}
			g.placeBlock(sub, x+sub.contentX, y+sub.contentY)
			continue
		}
		s := g.sizes[it.index]
		g.rects[it.index] = graph.Rect{X: x, Y: y, W: s.w, H: s.h}
	}
}

func (g *graphLayout) applyPins() {
	pinned := make([]bool, len(g.d.Nodes))
	any := false
	for i, n := range g.d.Nodes {
		if n.Pin != nil && g.nodeIndex[n.ID] == i {
			g.rects[i].X, g.rects[i].Y = max(0, n.Pin.X), max(0, n.Pin.Y)
			pinned[i] = true
			any = true
		}
	}
	if !any {
		return
	}
	margin := graph.Point{X: 2, Y: 1}
	for iter := 0; iter < 4*len(g.d.Nodes)+4; iter++ {
		moved := false
		for i := range g.d.Nodes {
			if pinned[i] || g.nodeIndex[g.d.Nodes[i].ID] != i {
				continue
			}
			for j := range g.d.Nodes {
				if i == j || g.nodeIndex[g.d.Nodes[j].ID] != j {
					continue
				}
				if !pinned[j] && !(rankBefore(g.rects[j], g.rects[i], g.dir) || (g.rects[j] == g.rects[i] && j < i)) {
					continue
				}
				a := grow(g.rects[j], margin)
				if !a.Overlaps(g.rects[i]) {
					continue
				}
				switch g.dir {
				case graph.LeftRight, graph.RightLeft:
					g.rects[i].X = a.Right()
				default:
					g.rects[i].Y = a.Bottom()
				}
				moved = true
			}
		}
		if !moved {
			break
		}
	}
}

func rankBefore(a, b graph.Rect, dir graph.Direction) bool {
	if dir.Horizontal() {
		return a.X < b.X || (a.X == b.X && a.Y < b.Y)
	}
	return a.Y < b.Y || (a.Y == b.Y && a.X < b.X)
}

func grow(r graph.Rect, m graph.Point) graph.Rect {
	return graph.Rect{X: r.X - m.X, Y: r.Y - m.Y, W: r.W + 2*m.X, H: r.H + 2*m.Y}
}

func union(a, b graph.Rect, haveA bool) graph.Rect {
	if !haveA {
		return b
	}
	x0, y0 := min(a.X, b.X), min(a.Y, b.Y)
	x1, y1 := max(a.Right(), b.Right()), max(a.Bottom(), b.Bottom())
	return graph.Rect{X: x0, Y: y0, W: x1 - x0, H: y1 - y0}
}

func (g *graphLayout) computeFrames() {
	order := make([]int, len(g.d.Groups))
	for i := range order {
		order[i] = i
	}
	sort.SliceStable(order, func(a, b int) bool { return g.depth[order[a]] > g.depth[order[b]] })
	for _, gi := range order {
		var box graph.Rect
		have := false
		for i := range g.d.Nodes {
			if g.nodeParent[i] == gi && g.nodeIndex[g.d.Nodes[i].ID] == i {
				box, have = union(box, g.rects[i], have), true
			}
		}
		for j := range g.d.Groups {
			if g.groupPar[j] == gi && g.groupIndex[g.d.Groups[j].ID] == j {
				box, have = union(box, g.frames[j], have), true
			}
		}
		if !have {
			g.frames[gi] = g.blocks[gi].placedRect
			continue
		}
		f := grow(box, graph.Point{X: g.sp.framePadX, Y: g.sp.framePadY})
		title := Width(g.d.Groups[gi].Label)
		if title == 0 {
			title = Width(g.d.Groups[gi].ID)
		}
		if need := g.frameWidthFor(title); f.W < need {
			f.X -= (need - f.W) / 2
			f.W = need
		}
		g.frames[gi] = f
	}
}

func (g *graphLayout) frameWidthFor(title int) int {
	if g.dir.Horizontal() {
		return title + 6
	}
	return 2*(title+4) + 1
}
