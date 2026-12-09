package layout

import (
	"math"
	"sort"

	"mdoffice/internal/core/diagram/graph"
)

type itemSize struct{ w, h int }

type link struct {
	from, to int
	minLen   int
	gapExtra int
}

type lnode struct {
	size, thick int
	dummy       bool
	layer       int
	up, down    []int
	c           float64
}

type layered struct {
	nodes  []*lnode
	layers [][]int
	extra  []int
}

func layeredLayout(items []itemSize, links []link, dir graph.Direction, sp spacing) ([]graph.Point, int, int) {
	n := len(items)
	if n == 0 {
		return nil, 0, 0
	}
	horizontal := dir.Horizontal()
	L := &layered{}
	for _, it := range items {
		size, thick := it.w, it.h
		if horizontal {
			size, thick = it.h, it.w
		}
		L.nodes = append(L.nodes, &lnode{size: size, thick: thick})
	}
	dag := breakCycles(n, links)
	assignLayers(L.nodes, dag)
	L.buildLayers(dag)
	L.order()
	L.position(sp.orderGap)
	return L.place(n, dir, sp)
}

func breakCycles(n int, links []link) []link {
	out := make([]int, n)
	adj := make([][]int, n)
	for i, l := range links {
		if l.from == l.to || l.from < 0 || l.to < 0 || l.from >= n || l.to >= n {
			continue
		}
		adj[l.from] = append(adj[l.from], i)
		out[l.from]++
	}
	state := make([]int8, n)
	reversed := make([]bool, len(links))
	type frame struct{ node, next int }
	for root := 0; root < n; root++ {
		if state[root] != 0 {
			continue
		}
		stack := []frame{{root, 0}}
		state[root] = 1
		for len(stack) > 0 {
			top := &stack[len(stack)-1]
			if top.next >= len(adj[top.node]) {
				state[top.node] = 2
				stack = stack[:len(stack)-1]
				continue
			}
			li := adj[top.node][top.next]
			top.next++
			to := links[li].to
			switch state[to] {
			case 0:
				state[to] = 1
				stack = append(stack, frame{to, 0})
			case 1:
				reversed[li] = true
			}
		}
	}
	var dag []link
	for i, l := range links {
		if l.from == l.to || l.from < 0 || l.to < 0 || l.from >= n || l.to >= n {
			continue
		}
		if reversed[i] {
			l.from, l.to = l.to, l.from
		}
		l.minLen = max(1, l.minLen)
		dag = append(dag, l)
	}
	return dag
}

func assignLayers(nodes []*lnode, dag []link) {
	n := len(nodes)
	indeg := make([]int, n)
	outs := make([][]link, n)
	ins := make([][]link, n)
	for _, l := range dag {
		indeg[l.to]++
		outs[l.from] = append(outs[l.from], l)
		ins[l.to] = append(ins[l.to], l)
	}
	var topo []int
	queue := []int{}
	for i := 0; i < n; i++ {
		if indeg[i] == 0 {
			queue = append(queue, i)
		}
	}
	for len(queue) > 0 {
		u := queue[0]
		queue = queue[1:]
		topo = append(topo, u)
		for _, l := range outs[u] {
			if nodes[l.to].layer < nodes[u].layer+l.minLen {
				nodes[l.to].layer = nodes[u].layer + l.minLen
			}
			indeg[l.to]--
			if indeg[l.to] == 0 {
				queue = append(queue, l.to)
			}
		}
	}
	for i := len(topo) - 1; i >= 0; i-- {
		u := topo[i]
		if len(ins[u]) > 0 || len(outs[u]) == 0 {
			continue
		}
		best := math.MaxInt
		for _, l := range outs[u] {
			best = min(best, nodes[l.to].layer-l.minLen)
		}
		if best > nodes[u].layer {
			nodes[u].layer = best
		}
	}
}

func (L *layered) buildLayers(dag []link) {
	top := 0
	for _, nd := range L.nodes {
		top = max(top, nd.layer)
	}
	L.extra = make([]int, top+1)
	for _, l := range dag {
		a, b := L.nodes[l.from].layer, L.nodes[l.to].layer
		if l.gapExtra > 0 && b == a+1 {
			L.extra[a] = max(L.extra[a], l.gapExtra)
		}
		prev := l.from
		for layer := a + 1; layer < b; layer++ {
			d := &lnode{size: 1, dummy: true, layer: layer}
			L.nodes = append(L.nodes, d)
			id := len(L.nodes) - 1
			L.nodes[prev].down = append(L.nodes[prev].down, id)
			d.up = append(d.up, prev)
			prev = id
		}
		L.nodes[prev].down = append(L.nodes[prev].down, l.to)
		L.nodes[l.to].up = append(L.nodes[l.to].up, prev)
	}
	L.layers = make([][]int, top+1)
	seen := make([]bool, len(L.nodes))
	var visit func(int)
	visit = func(u int) {
		stack := []int{u}
		for len(stack) > 0 {
			v := stack[len(stack)-1]
			stack = stack[:len(stack)-1]
			if seen[v] {
				continue
			}
			seen[v] = true
			L.layers[L.nodes[v].layer] = append(L.layers[L.nodes[v].layer], v)
			down := L.nodes[v].down
			for i := len(down) - 1; i >= 0; i-- {
				if !seen[down[i]] {
					stack = append(stack, down[i])
				}
			}
		}
	}
	for layer := 0; layer <= top; layer++ {
		for i, nd := range L.nodes {
			if nd.layer == layer && !seen[i] && len(nd.up) == 0 {
				visit(i)
			}
		}
	}
	for i := range L.nodes {
		if !seen[i] {
			visit(i)
		}
	}
}

func (L *layered) positions() []int {
	pos := make([]int, len(L.nodes))
	for _, layer := range L.layers {
		for i, v := range layer {
			pos[v] = i
		}
	}
	return pos
}

func (L *layered) crossings() int {
	pos := L.positions()
	total := 0
	type seg struct{ a, b int }
	for l := 0; l+1 < len(L.layers); l++ {
		var segs []seg
		for _, u := range L.layers[l] {
			for _, v := range L.nodes[u].down {
				segs = append(segs, seg{pos[u], pos[v]})
			}
		}
		for i := range segs {
			for j := i + 1; j < len(segs); j++ {
				if (segs[i].a-segs[j].a)*(segs[i].b-segs[j].b) < 0 {
					total++
				}
			}
		}
	}
	return total
}

func cloneLayers(layers [][]int) [][]int {
	out := make([][]int, len(layers))
	for i, l := range layers {
		out[i] = append([]int(nil), l...)
	}
	return out
}

const orderWork = 6000000

func (L *layered) crossingWork() int {
	work := 0
	for l := 0; l+1 < len(L.layers); l++ {
		segs := 0
		for _, u := range L.layers[l] {
			segs += len(L.nodes[u].down)
		}
		work += segs * segs / 2
	}
	return max(work, 1)
}

func (L *layered) order() {
	sweeps := min(24, orderWork/L.crossingWork()-1)
	if sweeps < 1 {
		pos := L.positions()
		for l := 1; l < len(L.layers); l++ {
			L.sortLayer(l, pos, true)
		}
		return
	}
	best := cloneLayers(L.layers)
	bestCount := L.crossings()
	for iter := 0; iter < sweeps && bestCount > 0; iter++ {
		down := iter%2 == 0
		pos := L.positions()
		if down {
			for l := 1; l < len(L.layers); l++ {
				L.sortLayer(l, pos, true)
			}
		} else {
			for l := len(L.layers) - 2; l >= 0; l-- {
				L.sortLayer(l, pos, false)
			}
		}
		if c := L.crossings(); c < bestCount {
			bestCount = c
			best = cloneLayers(L.layers)
		}
	}
	L.layers = best
}

func (L *layered) sortLayer(l int, pos []int, down bool) {
	layer := L.layers[l]
	bary := make(map[int]float64, len(layer))
	for i, v := range layer {
		ref := L.nodes[v].up
		if !down {
			ref = L.nodes[v].down
		}
		if len(ref) == 0 {
			bary[v] = float64(i)
			continue
		}
		ps := make([]int, len(ref))
		for k, r := range ref {
			ps[k] = pos[r]
		}
		sort.Ints(ps)
		m := float64(ps[len(ps)/2])
		if len(ps)%2 == 0 {
			m = (float64(ps[len(ps)/2-1]) + float64(ps[len(ps)/2])) / 2
		}
		bary[v] = m
	}
	sort.SliceStable(layer, func(a, b int) bool { return bary[layer[a]] < bary[layer[b]] })
	for i, v := range layer {
		pos[v] = i
	}
}

func (L *layered) gapBetween(a, b int, gap int) float64 {
	g := gap
	if L.nodes[a].dummy && L.nodes[b].dummy {
		g = max(1, gap/2)
	}
	return float64(L.nodes[a].size+L.nodes[b].size)/2 + float64(g)
}

func (L *layered) position(gap int) {
	for _, layer := range L.layers {
		x := 0.0
		for i, v := range layer {
			if i > 0 {
				x += L.gapBetween(layer[i-1], v, gap)
			}
			L.nodes[v].c = x
		}
		shift := x / 2
		for _, v := range layer {
			L.nodes[v].c -= shift
		}
	}
	mean := func(ref []int) (float64, bool) {
		if len(ref) == 0 {
			return 0, false
		}
		s := 0.0
		for _, r := range ref {
			s += L.nodes[r].c
		}
		return s / float64(len(ref)), true
	}
	for iter := 0; iter < 8; iter++ {
		for l := 1; l < len(L.layers); l++ {
			L.placeLayer(l, gap, func(v int) (float64, bool) { return mean(L.nodes[v].up) })
		}
		for l := len(L.layers) - 2; l >= 0; l-- {
			L.placeLayer(l, gap, func(v int) (float64, bool) { return mean(L.nodes[v].down) })
		}
	}
	for l := 1; l < len(L.layers); l++ {
		L.placeLayer(l, gap, func(v int) (float64, bool) {
			if len(L.nodes[v].up) == 1 && !L.nodes[v].dummy {
				return mean(L.nodes[v].up)
			}
			return 0, false
		})
	}
}

func (L *layered) placeLayer(l, gap int, desired func(int) (float64, bool)) {
	layer := L.layers[l]
	if len(layer) == 0 {
		return
	}
	offsets := make([]float64, len(layer))
	for i := 1; i < len(layer); i++ {
		offsets[i] = offsets[i-1] + L.gapBetween(layer[i-1], layer[i], gap)
	}
	type block struct {
		sum, weight float64
		count       int
	}
	var blocks []block
	for i, v := range layer {
		d, ok := desired(v)
		w := 1.0
		if !ok {
			d, w = L.nodes[v].c, 0.05
		}
		if L.nodes[v].dummy {
			w *= 0.3
		}
		blocks = append(blocks, block{sum: (d - offsets[i]) * w, weight: w, count: 1})
		for len(blocks) > 1 {
			a, b := blocks[len(blocks)-2], blocks[len(blocks)-1]
			if a.sum/a.weight <= b.sum/b.weight {
				break
			}
			blocks = blocks[:len(blocks)-2]
			blocks = append(blocks, block{sum: a.sum + b.sum, weight: a.weight + b.weight, count: a.count + b.count})
		}
	}
	i := 0
	for _, b := range blocks {
		y := b.sum / b.weight
		for k := 0; k < b.count; k++ {
			L.nodes[layer[i]].c = y + offsets[i]
			i++
		}
	}
}

func (L *layered) place(n int, dir graph.Direction, sp spacing) ([]graph.Point, int, int) {
	lefts := make([]int, len(L.nodes))
	minLeft := math.MaxInt
	for _, layer := range L.layers {
		prevEnd := math.MinInt
		for i, v := range layer {
			nd := L.nodes[v]
			left := int(math.Round(nd.c)) - nd.size/2
			if i > 0 {
				g := sp.orderGap
				if nd.dummy && L.nodes[layer[i-1]].dummy {
					g = max(1, g/2)
				}
				left = max(left, prevEnd+g)
			}
			lefts[v] = left
			prevEnd = left + nd.size
			minLeft = min(minLeft, left)
		}
	}
	extent := 0
	for i := range L.nodes {
		lefts[i] -= minLeft
		extent = max(extent, lefts[i]+L.nodes[i].size)
	}
	thick := make([]int, len(L.layers))
	for i := 0; i < n; i++ {
		thick[L.nodes[i].layer] = max(thick[L.nodes[i].layer], L.nodes[i].thick)
	}
	rankPos := make([]int, len(L.layers))
	total := 0
	for l := range L.layers {
		rankPos[l] = total
		total += thick[l]
		if l+1 < len(L.layers) {
			total += sp.rankGap + L.extra[l]
		}
	}
	out := make([]graph.Point, n)
	for i := 0; i < n; i++ {
		nd := L.nodes[i]
		r := rankPos[nd.layer] + (thick[nd.layer]-nd.thick)/2
		if dir == graph.BottomUp || dir == graph.RightLeft {
			r = total - r - nd.thick
		}
		if dir.Horizontal() {
			out[i] = graph.Point{X: r, Y: lefts[i]}
		} else {
			out[i] = graph.Point{X: lefts[i], Y: r}
		}
	}
	if dir.Horizontal() {
		return out, total, extent
	}
	return out, extent, total
}
