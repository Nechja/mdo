package layout

import (
	"fmt"
	"sort"

	"mdoffice/internal/core/diagram/graph"
)

type seqLayout struct {
	d       *graph.Diagram
	sq      *graph.SequenceModel
	o       Options
	ids     []string
	index   map[string]int
	labels  [][]string
	actor   []bool
	widths  []int
	heights []int
	cx      []int
	gap     int
	scene   *graph.Scene
	spans   []graph.Rect
}

func layoutSequence(d *graph.Diagram, o Options) *graph.Scene {
	l := &seqLayout{d: d, sq: d.Sequence, o: o, index: map[string]int{}, scene: &graph.Scene{}, gap: 1}
	if o.Compact {
		l.gap = 0
	}
	l.participants()
	if len(l.ids) == 0 {
		return &graph.Scene{}
	}
	l.columns()
	l.rows()
	normalize(l.scene, true)
	return l.scene
}

func (l *seqLayout) add(id, label string, actor bool) {
	if _, ok := l.index[id]; ok || id == "" {
		return
	}
	if label == "" {
		label = id
	}
	lines := WrapLabel(label, l.o.labelLimit())
	if len(lines) == 0 {
		lines = []string{id}
	}
	l.index[id] = len(l.ids)
	l.ids = append(l.ids, id)
	l.labels = append(l.labels, lines)
	l.actor = append(l.actor, actor)
	w, h := widest(lines)+4, len(lines)+2
	if actor {
		w, h = max(widest(lines[:1])+2, 5), 4
		l.labels[len(l.labels)-1] = lines[:1]
	}
	l.widths = append(l.widths, w)
	l.heights = append(l.heights, h)
}

func (l *seqLayout) participants() {
	for _, p := range l.sq.Participants {
		l.add(p.ID, p.Label, p.Actor)
	}
	for _, s := range l.sq.Steps {
		if m := s.Message; m != nil {
			l.add(m.From, "", false)
			l.add(m.To, "", false)
		}
		if n := s.Note; n != nil {
			for _, id := range n.Over {
				l.add(id, "", false)
			}
		}
	}
}

func (l *seqLayout) messageLabel(k int, m *graph.Message) []string {
	text := m.Text
	if l.sq.Autonumber {
		text = fmt.Sprintf("%d. %s", k, text)
	}
	return WrapLabel(text, l.o.labelLimit()+8)
}

func (l *seqLayout) noteLines(n *graph.Note) []string {
	return WrapLabel(n.Text, l.o.labelLimit())
}

func (l *seqLayout) columns() {
	n := len(l.ids)
	l.cx = make([]int, n)
	l.cx[0] = l.widths[0] / 2
	for i := 1; i < n; i++ {
		l.cx[i] = l.cx[i-1] + (l.widths[i-1]+1)/2 + l.widths[i]/2 + 3
	}
	need := func(a, b, dist int) {
		if a > b {
			a, b = b, a
		}
		if b >= n || a < 0 || a == b {
			return
		}
		if short := dist - (l.cx[b] - l.cx[a]); short > 0 {
			for i := b; i < n; i++ {
				l.cx[i] += short
			}
		}
	}
	type req struct{ a, b, dist int }
	var reqs []req
	k := 0
	for _, s := range l.sq.Steps {
		if m := s.Message; m != nil {
			k++
			a, b := l.index[m.From], l.index[m.To]
			w := widest(l.messageLabel(k, m))
			if a == b {
				reqs = append(reqs, req{a, a + 1, w + 8})
				continue
			}
			reqs = append(reqs, req{a, b, w + 4})
		}
		if nt := s.Note; nt != nil && len(nt.Over) > 0 {
			a := l.index[nt.Over[0]]
			w := widest(l.noteLines(nt)) + 4
			switch nt.Side {
			case graph.NoteRight:
				reqs = append(reqs, req{a, a + 1, w + 4})
			case graph.NoteLeft:
				reqs = append(reqs, req{a - 1, a, w + 4})
			default:
				if len(nt.Over) > 1 {
					reqs = append(reqs, req{a, l.index[nt.Over[len(nt.Over)-1]], w - 4})
				}
			}
		}
	}
	sort.SliceStable(reqs, func(i, j int) bool { return abs(reqs[i].b-reqs[i].a) < abs(reqs[j].b-reqs[j].a) })
	for _, r := range reqs {
		need(r.a, r.b, r.dist)
	}
}

type openFragment struct {
	index int
	top   int
}

func (l *seqLayout) rows() {
	s := l.scene
	topH := 0
	for _, h := range l.heights {
		topH = max(topH, h)
	}
	for i, id := range l.ids {
		l.participantBox(i, id, topH-l.heights[i])
	}
	y := topH + 1
	depth := make([]int, len(l.sq.Fragments))
	maxDepth := 0
	for i, f := range l.sq.Fragments {
		for j, g := range l.sq.Fragments {
			if j != i && g.Start <= f.Start && l.fragEnd(j) >= l.fragEnd(i) && (g.Start < f.Start || l.fragEnd(j) > l.fragEnd(i) || j < i) {
				depth[i]++
			}
		}
		maxDepth = max(maxDepth, depth[i])
	}
	var open []openFragment
	frameDividers := make([][]graph.Divider, len(l.sq.Fragments))
	stepSpan := make([]graph.Rect, len(l.sq.Steps))
	stepHas := make([]bool, len(l.sq.Steps))
	frameTop := make([]int, len(l.sq.Fragments))
	frameBottom := make([]int, len(l.sq.Fragments))
	active := map[int][]int{}
	var activations []graph.Box
	closeActivation := func(p, endY int) {
		stack := active[p]
		if len(stack) == 0 {
			return
		}
		start := stack[len(stack)-1]
		active[p] = stack[:len(stack)-1]
		activations = append(activations, graph.Box{ID: l.ids[p], Role: graph.RoleActivation,
			Rect: graph.Rect{X: l.cx[p], Y: start, W: 1, H: max(1, endY-start+1)}})
	}
	n := len(l.sq.Steps)
	msgNo := 0
	for i := 0; i <= n; i++ {
		for k := len(open) - 1; k >= 0; k-- {
			if l.fragEnd(open[k].index) == i {
				frameBottom[open[k].index] = y
				y += 1 + l.gap
				open = append(open[:k], open[k+1:]...)
			}
		}
		for _, of := range open {
			for _, sec := range l.sq.Fragments[of.index].Sections {
				if sec.At == i {
					label := ""
					if sec.Label != "" {
						label = "[" + truncate(clean(sec.Label), 40) + "]"
					}
					frameDividers[of.index] = append(frameDividers[of.index], graph.Divider{Y: y, Label: label})
					y++
				}
			}
		}
		for fi, f := range l.sq.Fragments {
			if f.Start == i && l.fragEnd(fi) >= i {
				frameTop[fi] = y
				open = append(open, openFragment{index: fi, top: y})
				y++
				if l.fragEnd(fi) == i {
					frameBottom[fi] = y
					y += 1 + l.gap
					open = open[:len(open)-1]
				}
			}
		}
		if i == n {
			break
		}
		step := l.sq.Steps[i]
		switch {
		case step.Message != nil:
			msgNo++
			span, used := l.message(i, msgNo, step.Message, y, active, closeActivation)
			stepSpan[i], stepHas[i] = span, true
			y += used + l.gap
		case step.Note != nil:
			if span, used := l.note(step.Note, y); used > 0 {
				stepSpan[i], stepHas[i] = span, true
				y += used + l.gap
			}
		case step.Activate != "":
			if p, ok := l.index[step.Activate]; ok {
				active[p] = append(active[p], y)
			}
		case step.Deactivate != "":
			if p, ok := l.index[step.Deactivate]; ok {
				closeActivation(p, y-1)
			}
		}
	}
	for p := range l.ids {
		for len(active[p]) > 0 {
			closeActivation(p, y-1)
		}
	}
	for fi, f := range l.sq.Fragments {
		var box graph.Rect
		have := false
		for st := f.Start; st < l.fragEnd(fi) && st < n; st++ {
			if stepHas[st] {
				box, have = union(box, stepSpan[st], have), true
			}
		}
		if !have {
			box = graph.Rect{X: l.cx[0], Y: frameTop[fi], W: l.cx[len(l.cx)-1] - l.cx[0] + 1, H: 1}
		}
		pad := 2 + 2*(maxDepth-depth[fi])
		title := f.Kind
		if f.Label != "" {
			title += " [" + truncate(clean(f.Label), 40) + "]"
		}
		left, right := box.X-pad, box.Right()-1+pad
		if right-left+1 < Width(title)+6 {
			right = left + Width(title) + 5
		}
		s.Frames = append(s.Frames, graph.Frame{Kind: graph.FrameFragment, Rect: graph.Rect{X: left, Y: frameTop[fi], W: right - left + 1, H: frameBottom[fi] - frameTop[fi] + 1},
			Title: title, Dividers: frameDividers[fi], Depth: depth[fi]})
	}
	sort.SliceStable(s.Frames, func(a, b int) bool { return s.Frames[a].Depth < s.Frames[b].Depth })
	bottom := y
	for i, id := range l.ids {
		l.participantBox(i, id, bottom)
		s.Segments = append(s.Segments, graph.Segment{From: graph.Point{X: l.cx[i], Y: topH}, To: graph.Point{X: l.cx[i], Y: bottom - 1}, Stroke: graph.StrokeDotted})
	}
	s.Boxes = append(s.Boxes, activations...)
}

func (l *seqLayout) fragEnd(i int) int {
	if e := l.sq.Fragments[i].End; e >= 0 {
		return e
	}
	return len(l.sq.Steps)
}

func (l *seqLayout) participantBox(i int, id string, y int) {
	shape := graph.ShapeRect
	if l.actor[i] {
		shape = graph.ShapeActor
	}
	w := l.widths[i]
	l.scene.Boxes = append(l.scene.Boxes, graph.Box{ID: id, Role: graph.RoleParticipant, Shape: shape, Label: l.labels[i],
		Rect: graph.Rect{X: l.cx[i] - w/2, Y: y, W: w, H: l.heights[i]}})
}

func (l *seqLayout) message(step, number int, m *graph.Message, y int, active map[int][]int, closeActivation func(int, int)) (graph.Rect, int) {
	a, b := l.index[m.From], l.index[m.To]
	label := l.messageLabel(number, m)
	lw, lh := widest(label), len(label)
	p := graph.Path{Edge: step, Stroke: m.Stroke, Head: m.Head, Label: label}
	var span graph.Rect
	used := 0
	if a == b {
		x := l.cx[a]
		rows := max(2, lh)
		p.Points = []graph.Point{{X: x + 1, Y: y}, {X: x + 3, Y: y}, {X: x + 3, Y: y + rows - 1}, {X: x + 1, Y: y + rows - 1}}
		p.LabelAt = graph.Point{X: x + 5, Y: y}
		span = graph.Rect{X: x, Y: y, W: 5 + lw, H: rows}
		used = rows
	} else {
		dir := sign(l.cx[b] - l.cx[a])
		x0, x1 := l.cx[a]+dir, l.cx[b]-dir
		arrow := y + lh
		p.Points = []graph.Point{{X: x0, Y: arrow}, {X: x1, Y: arrow}}
		lo, hi := min(x0, x1), max(x0, x1)
		p.LabelAt = graph.Point{X: lo + (hi-lo+1-lw)/2, Y: y}
		span = graph.Rect{X: min(l.cx[a], l.cx[b]), Y: y, W: abs(l.cx[b]-l.cx[a]) + 1, H: lh + 1}
		used = lh + 1
	}
	if lh == 0 {
		p.Label = nil
	}
	l.scene.Paths = append(l.scene.Paths, p)
	end := y + used - 1
	if m.Activate {
		active[b] = append(active[b], end)
	}
	if m.Deactivate {
		closeActivation(a, end)
	}
	return span, used
}

func (l *seqLayout) note(n *graph.Note, y int) (graph.Rect, int) {
	if len(n.Over) == 0 {
		return graph.Rect{}, 0
	}
	a := l.index[n.Over[0]]
	lines := l.noteLines(n)
	w, h := widest(lines)+4, len(lines)+2
	var x int
	switch n.Side {
	case graph.NoteRight:
		x = l.cx[a] + 2
	case graph.NoteLeft:
		x = l.cx[a] - 1 - w
	default:
		lo, hi := l.cx[a], l.cx[a]
		for _, id := range n.Over {
			lo, hi = min(lo, l.cx[l.index[id]]), max(hi, l.cx[l.index[id]])
		}
		if hi > lo {
			w = max(w, hi-lo+7)
		}
		x = (lo+hi)/2 - w/2
	}
	r := graph.Rect{X: x, Y: y, W: w, H: h}
	l.scene.Boxes = append(l.scene.Boxes, graph.Box{Role: graph.RoleNote, Shape: graph.ShapeRect, Rect: r, Label: lines})
	return r, h
}
