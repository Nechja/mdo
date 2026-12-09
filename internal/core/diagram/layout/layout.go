package layout

import (
	"fmt"

	"mdoffice/internal/core/diagram/graph"
)

func Layout(d *graph.Diagram, o Options) *graph.Scene {
	if d == nil {
		return &graph.Scene{Kind: graph.Unknown}
	}
	var s *graph.Scene
	switch {
	case d.TooLarge():
		s = &graph.Scene{Notes: []string{tooLarge(d)}}
	case d.Kind == graph.Sequence && d.Sequence != nil:
		s = layoutSequence(d, o)
	case d.Kind == graph.Pie && d.Pie != nil:
		s = layoutPie(d, o)
	default:
		s = layoutGraph(d, o)
	}
	s.Kind = d.Kind
	for _, p := range d.Problems {
		if p.Unsupported {
			s.Notes = append(s.Notes, p.Message)
		}
	}
	if d.Title != "" && d.Kind != graph.Pie && s.W > 0 {
		addTitle(s, d.Title)
	}
	return s
}

func tooLarge(d *graph.Diagram) string {
	switch {
	case d.Pie != nil && len(d.Pie.Slices) > graph.MaxSlices:
		return fmt.Sprintf("Too large to draw (%d slices, the limit is %d)", len(d.Pie.Slices), graph.MaxSlices)
	case d.Sequence != nil && len(d.Sequence.Steps) > graph.MaxMessages:
		return fmt.Sprintf("Too large to draw (%d steps, the limit is %d)", len(d.Sequence.Steps), graph.MaxMessages)
	}
	if len(d.Nodes) > graph.MaxNodes {
		return fmt.Sprintf("Too large to draw (%d nodes, the limit is %d)", len(d.Nodes), graph.MaxNodes)
	}
	return fmt.Sprintf("Too large to draw (more than %d connections)", graph.MaxEdges)
}

func addTitle(s *graph.Scene, title string) {
	title = truncate(clean(title), 80)
	w := Width(title)
	shiftScene(s, 0, 2)
	x := 0
	if s.W > w {
		x = (s.W - w) / 2
	}
	s.Texts = append(s.Texts, graph.Text{At: graph.Point{X: x, Y: 0}, Text: title, Role: graph.TextTitle})
	s.W = max(s.W, w)
}

func layoutGraph(d *graph.Diagram, o Options) *graph.Scene {
	g := newGraphLayout(d, o)
	g.placeAll()
	pinned := false
	for _, n := range d.Nodes {
		pinned = pinned || n.Pin != nil
	}
	paths, r := g.route(pinned)
	board := newLabelBoard(r, paths)
	for i := range paths {
		e := d.Edges[paths[i].Edge]
		if e.Stroke == graph.StrokeInvisible {
			continue
		}
		board.place(&paths[i], WrapLabel(e.Label, o.labelLimit()))
	}
	for i := range paths {
		if paths[i].HeadLabel != "" {
			paths[i].HeadAt = board.placeEnd(&paths[i], paths[i].HeadLabel, true)
		}
		if paths[i].TailLabel != "" {
			paths[i].TailAt = board.placeEnd(&paths[i], paths[i].TailLabel, false)
		}
	}
	s := &graph.Scene{Direction: g.dir, Paths: paths}
	if g.unrouted > 0 {
		s.Notes = append(s.Notes, fmt.Sprintf("%d connections not drawn: too many to route", g.unrouted))
	}
	for i, gr := range d.Groups {
		if g.groupIndex[gr.ID] != i {
			continue
		}
		s.Frames = append(s.Frames, graph.Frame{ID: gr.ID, Kind: graph.FrameGroup, Rect: g.frames[i], Title: groupTitle(gr), Depth: g.depth[i]})
	}
	for i, n := range d.Nodes {
		if g.nodeIndex[n.ID] != i {
			continue
		}
		s.Boxes = append(s.Boxes, graph.Box{ID: n.ID, Role: graph.RoleNode, Rect: g.rects[i], Shape: n.Shape,
			Label: g.labels[i], Sections: g.sections[i], Style: d.NodeStyle(n), Classes: n.Classes})
	}
	placeTitles(s, r)
	normalize(s, !pinned)
	return s
}

func placeTitles(s *graph.Scene, r *router) {
	for i := range s.Frames {
		f := &s.Frames[i]
		need := Width(f.Title) + 2
		used := func(x int) bool {
			j := r.index(x, f.Rect.Y)
			return j >= 0 && r.mask[j] != 0
		}
		for offset := 2; offset+need <= f.Rect.W-2; offset++ {
			clear := true
			for x := f.Rect.X + offset - 1; x <= f.Rect.X+offset+need && clear; x++ {
				clear = !used(x)
			}
			if clear {
				f.TitleOffset = offset
				break
			}
		}
	}
}

func sceneBounds(s *graph.Scene) (graph.Rect, bool) {
	var b graph.Rect
	have := false
	add := func(r graph.Rect) {
		if r.W <= 0 || r.H <= 0 {
			return
		}
		b, have = union(b, r, have), true
	}
	for _, x := range s.Boxes {
		add(x.Rect)
	}
	for _, f := range s.Frames {
		add(f.Rect)
	}
	for _, p := range s.Paths {
		for _, pt := range p.Points {
			add(graph.Rect{X: pt.X, Y: pt.Y, W: 1, H: 1})
		}
		if len(p.Label) > 0 {
			add(graph.Rect{X: p.LabelAt.X, Y: p.LabelAt.Y, W: widest(p.Label), H: len(p.Label)})
		}
		if p.HeadLabel != "" {
			add(graph.Rect{X: p.HeadAt.X, Y: p.HeadAt.Y, W: Width(p.HeadLabel), H: 1})
		}
		if p.TailLabel != "" {
			add(graph.Rect{X: p.TailAt.X, Y: p.TailAt.Y, W: Width(p.TailLabel), H: 1})
		}
	}
	for _, sg := range s.Segments {
		add(graph.Rect{X: min(sg.From.X, sg.To.X), Y: min(sg.From.Y, sg.To.Y), W: abs(sg.From.X-sg.To.X) + 1, H: abs(sg.From.Y-sg.To.Y) + 1})
	}
	for _, t := range s.Texts {
		add(graph.Rect{X: t.At.X, Y: t.At.Y, W: Width(t.Text), H: 1})
	}
	for _, w := range s.Wedges {
		add(w.Rect)
	}
	return b, have
}

func normalize(s *graph.Scene, trim bool) {
	b, have := sceneBounds(s)
	if !have {
		s.W, s.H = 0, 0
		return
	}
	dx, dy := 0, 0
	if trim || b.X < 0 {
		dx = -b.X
	}
	if trim || b.Y < 0 {
		dy = -b.Y
	}
	shiftScene(s, dx, dy)
	s.W, s.H = b.Right()+dx, b.Bottom()+dy
}

func shiftScene(s *graph.Scene, dx, dy int) {
	if dx == 0 && dy == 0 {
		return
	}
	mv := func(p *graph.Point) { p.X += dx; p.Y += dy }
	for i := range s.Boxes {
		s.Boxes[i].Rect.X += dx
		s.Boxes[i].Rect.Y += dy
	}
	for i := range s.Frames {
		s.Frames[i].Rect.X += dx
		s.Frames[i].Rect.Y += dy
		for k := range s.Frames[i].Dividers {
			s.Frames[i].Dividers[k].Y += dy
		}
	}
	for i := range s.Paths {
		for k := range s.Paths[i].Points {
			mv(&s.Paths[i].Points[k])
		}
		mv(&s.Paths[i].LabelAt)
		mv(&s.Paths[i].HeadAt)
		mv(&s.Paths[i].TailAt)
	}
	for i := range s.Segments {
		mv(&s.Segments[i].From)
		mv(&s.Segments[i].To)
	}
	for i := range s.Texts {
		mv(&s.Texts[i].At)
	}
	for i := range s.Wedges {
		s.Wedges[i].Rect.X += dx
		s.Wedges[i].Rect.Y += dy
	}
	s.W += dx
	s.H += dy
}
