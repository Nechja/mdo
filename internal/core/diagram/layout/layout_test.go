package layout_test

import (
	"fmt"
	"math/rand"
	"os"
	"reflect"
	"strings"
	"testing"

	"mdoffice/internal/core/diagram/graph"
	"mdoffice/internal/core/diagram/layout"
	"mdoffice/internal/core/diagram/mermaid"
	"mdoffice/internal/core/diagram/render"
)

func parse(src string) *graph.Diagram { return mermaid.Parse(strings.Split(src, "\n")) }

func chain(dir graph.Direction, ids ...string) *graph.Diagram {
	d := &graph.Diagram{Kind: graph.Flowchart, Direction: dir}
	for i, id := range ids {
		d.Nodes = append(d.Nodes, &graph.Node{ID: id, Label: id, Line: i})
		if i > 0 {
			d.Edges = append(d.Edges, &graph.Edge{From: ids[i-1], To: id, Head: graph.HeadArrow, Line: i})
		}
	}
	return d
}

func randomGraph(r *rand.Rand, nodes, edges int) *graph.Diagram {
	d := &graph.Diagram{Kind: graph.Flowchart, Direction: graph.Direction(r.Intn(4))}
	shapes := []graph.Shape{graph.ShapeRect, graph.ShapeRound, graph.ShapeDiamond, graph.ShapeCircle, graph.ShapeDatabase, graph.ShapeStadium, graph.ShapeHexagon}
	groups := r.Intn(3)
	for g := 0; g < groups; g++ {
		gr := &graph.Group{ID: fmt.Sprintf("g%d", g), Label: fmt.Sprintf("Group %d", g), Line: g}
		if g > 0 && r.Intn(2) == 0 {
			gr.Parent = fmt.Sprintf("g%d", r.Intn(g))
		}
		d.Groups = append(d.Groups, gr)
	}
	for i := 0; i < nodes; i++ {
		n := &graph.Node{ID: fmt.Sprintf("n%d", i), Label: strings.Repeat("x", 1+r.Intn(12)), Shape: shapes[r.Intn(len(shapes))], Line: groups + i}
		if groups > 0 && r.Intn(3) == 0 {
			n.Parent = fmt.Sprintf("g%d", r.Intn(groups))
		}
		d.Nodes = append(d.Nodes, n)
	}
	for i := 0; i < edges && nodes > 0; i++ {
		e := &graph.Edge{From: fmt.Sprintf("n%d", r.Intn(nodes)), To: fmt.Sprintf("n%d", r.Intn(nodes)), Head: graph.HeadArrow, Stroke: graph.Stroke(r.Intn(3))}
		if r.Intn(4) == 0 {
			e.Label = "lbl"
		}
		d.Edges = append(d.Edges, e)
	}
	return d
}

func cellsOf(pts []graph.Point) []graph.Point {
	var out []graph.Point
	for k := 0; k+1 < len(pts); k++ {
		a, b := pts[k], pts[k+1]
		for p := a; p != b; {
			out = append(out, p)
			switch {
			case p.X < b.X:
				p.X++
			case p.X > b.X:
				p.X--
			case p.Y < b.Y:
				p.Y++
			default:
				p.Y--
			}
		}
	}
	return append(out, pts[len(pts)-1])
}

func adjacent(p graph.Point, r graph.Rect) bool {
	outside := !r.Contains(p)
	near := p.X >= r.X-1 && p.X <= r.Right() && p.Y >= r.Y-1 && p.Y <= r.Bottom()
	corner := (p.X == r.X-1 || p.X == r.Right()) && (p.Y == r.Y-1 || p.Y == r.Bottom())
	return outside && near && !corner
}

func checkGraphScene(t *testing.T, name string, d *graph.Diagram, s *graph.Scene) {
	t.Helper()
	rects := map[string]graph.Rect{}
	for i, a := range s.Boxes {
		rects[a.ID] = a.Rect
		if a.Rect.X < 0 || a.Rect.Y < 0 || a.Rect.Right() > s.W || a.Rect.Bottom() > s.H {
			t.Fatalf("%s: box %s %v is outside the %dx%d scene", name, a.ID, a.Rect, s.W, s.H)
		}
		for _, b := range s.Boxes[i+1:] {
			if a.Rect.Overlaps(b.Rect) {
				t.Fatalf("%s: boxes %s %v and %s %v overlap", name, a.ID, a.Rect, b.ID, b.Rect)
			}
		}
	}
	for _, f := range s.Frames {
		for _, b := range s.Boxes {
			inside := false
			for p := d.Node(b.ID).Parent; p != ""; {
				if p == f.ID {
					inside = true
					break
				}
				g := d.Group(p)
				if g == nil || g.Parent == p {
					break
				}
				p = g.Parent
			}
			fr := f.Rect
			contained := b.Rect.X > fr.X && b.Rect.Y > fr.Y && b.Rect.Right() < fr.Right() && b.Rect.Bottom() < fr.Bottom()
			if inside && !contained {
				t.Fatalf("%s: %s %v sits outside its group frame %s %v", name, b.ID, b.Rect, f.ID, fr)
			}
			if !inside && b.Rect.Overlaps(fr) && !(len(d.Nodes) > 0 && hasPins(d)) {
				t.Fatalf("%s: %s %v overlaps the frame of %s %v", name, b.ID, b.Rect, f.ID, fr)
			}
		}
	}
	var labels []graph.Rect
	for _, p := range s.Paths {
		if len(p.Points) < 2 {
			t.Fatalf("%s: path %d has %d points", name, p.Edge, len(p.Points))
		}
		for k := 0; k+1 < len(p.Points); k++ {
			a, b := p.Points[k], p.Points[k+1]
			if a.X != b.X && a.Y != b.Y {
				t.Fatalf("%s: path %d is not orthogonal at %v -> %v", name, p.Edge, a, b)
			}
		}
		e := d.Edges[p.Edge]
		for _, c := range cellsOf(p.Points) {
			for _, b := range s.Boxes {
				if b.Rect.Contains(c) {
					t.Fatalf("%s: edge %s->%s runs through box %s at %v", name, e.From, e.To, b.ID, c)
				}
			}
		}
		if e.From != e.To {
			if r, ok := rects[e.From]; ok && !adjacent(p.Points[0], r) {
				t.Fatalf("%s: edge %s->%s starts at %v, away from %v", name, e.From, e.To, p.Points[0], r)
			}
			if r, ok := rects[e.To]; ok && !adjacent(p.Points[len(p.Points)-1], r) {
				t.Fatalf("%s: edge %s->%s ends at %v, away from %v", name, e.From, e.To, p.Points[len(p.Points)-1], r)
			}
		}
		if len(p.Label) > 0 {
			w := 0
			for _, l := range p.Label {
				w = max(w, layout.Width(l))
			}
			lr := graph.Rect{X: p.LabelAt.X, Y: p.LabelAt.Y, W: w, H: len(p.Label)}
			for _, b := range s.Boxes {
				if lr.Overlaps(b.Rect) {
					t.Fatalf("%s: label %q %v covers box %s", name, p.Label, lr, b.ID)
				}
			}
			for _, o := range labels {
				if lr.Overlaps(o) {
					t.Fatalf("%s: label %q %v covers another label %v", name, p.Label, lr, o)
				}
			}
			labels = append(labels, lr)
		}
	}
}

func hasPins(d *graph.Diagram) bool {
	for _, n := range d.Nodes {
		if n.Pin != nil {
			return true
		}
	}
	return false
}

func TestSamplesAreCleanAndDeterministic(t *testing.T) {
	for _, s := range samples {
		d := parse(s.src)
		for _, ascii := range []bool{false, true} {
			first := layout.Layout(d, layout.Options{ASCII: ascii})
			second := layout.Layout(parse(s.src), layout.Options{ASCII: ascii})
			if !reflect.DeepEqual(first, second) {
				t.Fatalf("%s: two layouts of the same source differ", s.name)
			}
			if d.Kind != graph.Sequence {
				checkGraphScene(t, s.name, d, first)
			}
			lines := render.Lines(first, render.Options{ASCII: ascii})
			if len(lines) != first.H || first.H == 0 {
				t.Fatalf("%s: %d lines for a scene %d high", s.name, len(lines), first.H)
			}
			for y, l := range lines {
				if layout.Width(l) > first.W {
					t.Fatalf("%s: line %d is %d wide in a %d wide scene", s.name, y, layout.Width(l), first.W)
				}
				if !ascii {
					continue
				}
				for _, r := range l {
					if r > 0x7e {
						t.Fatalf("%s: ascii output has %q on line %d: %s", s.name, r, y, l)
					}
				}
			}
			if os.Getenv("MDO_DIAGRAM_PRINT") != "" {
				fmt.Printf("=== %s ascii=%v %dx%d\n%s\n", s.name, ascii, first.W, first.H, strings.Join(lines, "\n"))
			}
		}
	}
}

func TestEveryDirectionOrdersAChain(t *testing.T) {
	for _, dir := range []graph.Direction{graph.TopDown, graph.BottomUp, graph.LeftRight, graph.RightLeft} {
		d := chain(dir, "Alpha", "Beta", "Gamma")
		s := layout.Layout(d, layout.Options{})
		checkGraphScene(t, dir.String(), d, s)
		a, b, c := s.Boxes[0].Rect, s.Boxes[1].Rect, s.Boxes[2].Rect
		var ok bool
		switch dir {
		case graph.TopDown:
			ok = a.Bottom() <= b.Y && b.Bottom() <= c.Y
		case graph.BottomUp:
			ok = c.Bottom() <= b.Y && b.Bottom() <= a.Y
		case graph.LeftRight:
			ok = a.Right() <= b.X && b.Right() <= c.X
		case graph.RightLeft:
			ok = c.Right() <= b.X && b.Right() <= a.X
		}
		if !ok {
			t.Fatalf("%s puts the chain at %v %v %v", dir, a, b, c)
		}
		if dir == graph.TopDown && (a.Center().X != b.Center().X || b.Center().X != c.Center().X) {
			t.Fatalf("a straight chain is not centred in one column: %v %v %v", a, b, c)
		}
		if len(s.Paths) != 2 || len(s.Paths[0].Points) != 2 {
			t.Fatalf("%s: a straight chain should route straight edges, got %+v", dir, s.Paths)
		}
	}
}

func TestCyclesKeepTheirArrowheadsPointingAtTheTarget(t *testing.T) {
	d := chain(graph.TopDown, "A", "B", "C")
	d.Edges = append(d.Edges, &graph.Edge{From: "C", To: "A", Head: graph.HeadArrow})
	s := layout.Layout(d, layout.Options{})
	checkGraphScene(t, "cycle", d, s)
	back := s.Paths[2]
	if back.Edge != 2 {
		t.Fatalf("paths are out of edge order: %+v", s.Paths)
	}
	end := back.Points[len(back.Points)-1]
	if !adjacent(end, s.Boxes[0].Rect) {
		t.Fatalf("the back edge C->A ends at %v, not beside A %v", end, s.Boxes[0].Rect)
	}
}

func TestPinsAreHonouredAndOthersMakeRoom(t *testing.T) {
	d := chain(graph.TopDown, "A", "B", "C")
	auto := layout.Layout(d, layout.Options{})
	target := auto.Boxes[2].Rect
	d.Nodes[0].Pin = &graph.Point{X: target.X, Y: target.Y}
	s := layout.Layout(d, layout.Options{})
	checkGraphScene(t, "pins", d, s)
	if got := s.Boxes[0].Rect; got.X != target.X || got.Y != target.Y {
		t.Fatalf("A is at %v, pinned to %v", got, target)
	}
	d.Nodes[1].Pin = &graph.Point{X: -5, Y: -3}
	s = layout.Layout(d, layout.Options{})
	if got := s.Boxes[1].Rect; got.X != 0 || got.Y != 0 {
		t.Fatalf("a negative pin is not clamped to the origin: %v", got)
	}
	checkGraphScene(t, "negative pins", d, s)
}

func TestSequenceKeepsParticipantsAndMessagesInOrder(t *testing.T) {
	d := parse(loginSequence)
	s := layout.Layout(d, layout.Options{})
	var tops []graph.Box
	for _, b := range s.Boxes {
		if b.Role == graph.RoleParticipant {
			tops = append(tops, b)
		}
	}
	if len(tops) != 8 {
		t.Fatalf("want 4 participants drawn top and bottom, got %d", len(tops))
	}
	for i := 1; i < 4; i++ {
		if tops[i].Rect.X <= tops[i-1].Rect.Right() {
			t.Fatalf("participant %s %v is not right of %s %v", tops[i].ID, tops[i].Rect, tops[i-1].ID, tops[i-1].Rect)
		}
	}
	last := -1
	for _, p := range s.Paths {
		y := p.Points[0].Y
		if y <= last {
			t.Fatalf("message %d at row %d is not below the previous one at %d", p.Edge, y, last)
		}
		last = y
		w := 0
		for _, l := range p.Label {
			w = max(w, layout.Width(l))
		}
		lo, hi := min(p.Points[0].X, p.Points[1].X), max(p.Points[0].X, p.Points[1].X)
		if p.Points[0].Y == p.Points[1].Y && (p.LabelAt.X < lo-1 || p.LabelAt.X+w > hi+2) {
			t.Fatalf("label %q at %v does not fit over its arrow %d..%d", p.Label, p.LabelAt, lo, hi)
		}
	}
	if len(s.Frames) != 1 || len(s.Frames[0].Dividers) != 1 || !strings.HasPrefix(s.Frames[0].Title, "alt") {
		t.Fatalf("want one alt frame with an else divider, got %+v", s.Frames)
	}
}

func TestRandomGraphsStayClean(t *testing.T) {
	r := rand.New(rand.NewSource(7))
	for i := 0; i < 150; i++ {
		d := randomGraph(r, 1+r.Intn(14), r.Intn(20))
		s := layout.Layout(d, layout.Options{Compact: i%3 == 0})
		checkGraphScene(t, fmt.Sprintf("random %d", i), d, s)
		render.Lines(s, render.Options{ASCII: i%2 == 0})
	}
}

func FuzzLayout(f *testing.F) {
	f.Add(int64(1), uint8(5), uint8(6))
	f.Add(int64(9), uint8(20), uint8(40))
	f.Fuzz(func(t *testing.T, seed int64, nodes, edges uint8) {
		r := rand.New(rand.NewSource(seed))
		d := randomGraph(r, int(nodes%40), int(edges%60))
		s := layout.Layout(d, layout.Options{})
		checkGraphScene(t, "fuzz", d, s)
	})
}

func BenchmarkLayout200(b *testing.B) {
	r := rand.New(rand.NewSource(3))
	d := &graph.Diagram{Kind: graph.Flowchart}
	for i := 0; i < 200; i++ {
		d.Nodes = append(d.Nodes, &graph.Node{ID: fmt.Sprintf("n%d", i), Label: fmt.Sprintf("Step %d", i), Line: i})
	}
	for i := 1; i < 200; i++ {
		d.Edges = append(d.Edges, &graph.Edge{From: fmt.Sprintf("n%d", r.Intn(i)), To: fmt.Sprintf("n%d", i), Head: graph.HeadArrow})
	}
	for i := 0; i < 61; i++ {
		d.Edges = append(d.Edges, &graph.Edge{From: fmt.Sprintf("n%d", r.Intn(200)), To: fmt.Sprintf("n%d", r.Intn(200)), Head: graph.HeadArrow})
	}
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		layout.Layout(d, layout.Options{})
	}
}
