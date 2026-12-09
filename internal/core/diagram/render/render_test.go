package render_test

import (
	"strings"
	"testing"

	"mdoffice/internal/core/diagram/graph"
	"mdoffice/internal/core/diagram/layout"
	"mdoffice/internal/core/diagram/render"
)

func flow(dir graph.Direction, labels ...string) *graph.Diagram {
	d := &graph.Diagram{Kind: graph.Flowchart, Direction: dir}
	for i, l := range labels {
		id := string(rune('A' + i))
		d.Nodes = append(d.Nodes, &graph.Node{ID: id, Label: l, Line: i})
		if i > 0 {
			d.Edges = append(d.Edges, &graph.Edge{From: string(rune('A' + i - 1)), To: id, Head: graph.HeadArrow, Label: "go"})
		}
	}
	return d
}

func TestEveryBoxCellAndEveryLabelCellIsTagged(t *testing.T) {
	s := layout.Layout(flow(graph.TopDown, "Start", "漢字 label", "End"), layout.Options{})
	cells := render.Cells(s, render.Options{})
	if len(cells) != s.H || len(cells[0]) != s.W {
		t.Fatalf("grid is %dx%d for a %dx%d scene", len(cells[0]), len(cells), s.W, s.H)
	}
	for i, b := range s.Boxes {
		for y := b.Rect.Y; y < b.Rect.Bottom(); y++ {
			for x := b.Rect.X; x < b.Rect.Right(); x++ {
				if cells[y][x].Box != i {
					t.Fatalf("cell %d,%d of box %s has Box %d", x, y, b.ID, cells[y][x].Box)
				}
			}
		}
	}
	for i, p := range s.Paths {
		for k := range p.Label {
			for x := p.LabelAt.X; x < p.LabelAt.X+layout.Width(p.Label[k]); x++ {
				if c := cells[p.LabelAt.Y+k][x]; c.Path != i || c.Ink != render.InkEdgeText {
					t.Fatalf("label cell %d,%d of path %d has Path %d ink %d", x, p.LabelAt.Y+k, i, c.Path, c.Ink)
				}
			}
		}
	}
	lines := render.Lines(s, render.Options{})
	joined := strings.Join(lines, "\n")
	if !strings.Contains(joined, "漢字 label") {
		t.Fatalf("the wide label is not drawn whole:\n%s", joined)
	}
	for y, row := range cells {
		w := 0
		for x, c := range row {
			w += c.Width
			if c.Width == 2 && (x+1 >= len(row) || row[x+1].Width != 0) {
				t.Fatalf("wide cell at %d,%d has no continuation", x, y)
			}
		}
		if w != s.W {
			t.Fatalf("row %d is %d cells wide, want %d", y, w, s.W)
		}
	}
}

func TestArrowheadsPointAlongTheFlow(t *testing.T) {
	cases := map[graph.Direction]string{graph.TopDown: "▼", graph.BottomUp: "▲", graph.LeftRight: "▶", graph.RightLeft: "◀"}
	for dir, head := range cases {
		s := layout.Layout(flow(dir, "One", "Two"), layout.Options{})
		joined := strings.Join(render.Lines(s, render.Options{}), "\n")
		if strings.Count(joined, head) != 1 {
			t.Fatalf("%s: want one %s arrowhead:\n%s", dir, head, joined)
		}
		ascii := strings.Join(render.Lines(s, render.Options{ASCII: true}), "\n")
		for _, r := range ascii {
			if r > 0x7e {
				t.Fatalf("%s: ascii render has %q:\n%s", dir, r, ascii)
			}
		}
	}
}

func TestCrossingPathsMergeIntoAJunction(t *testing.T) {
	s := &graph.Scene{W: 7, H: 7, Paths: []graph.Path{
		{Points: []graph.Point{{X: 0, Y: 3}, {X: 6, Y: 3}}, Stroke: graph.StrokeSolid},
		{Points: []graph.Point{{X: 3, Y: 0}, {X: 3, Y: 6}}, Stroke: graph.StrokeSolid, Head: graph.HeadArrow},
	}}
	lines := render.Lines(s, render.Options{})
	if got := []rune(lines[3])[3]; got != '┼' {
		t.Fatalf("crossing is %q:\n%s", got, strings.Join(lines, "\n"))
	}
	if got := []rune(lines[6])[3]; got != '▼' {
		t.Fatalf("arrowhead is %q:\n%s", got, strings.Join(lines, "\n"))
	}
	s.Paths[0].Stroke = graph.StrokeDotted
	s.Paths[1].Stroke = graph.StrokeThick
	lines = render.Lines(s, render.Options{})
	if lines[3] != "┄┄┄╋┄┄┄" || []rune(lines[1])[3] != '┃' {
		t.Fatalf("strokes are not kept:\n%s", strings.Join(lines, "\n"))
	}
}

func TestFilledBoxesMarkTheirInteriorAndKeepTheirStyle(t *testing.T) {
	d := flow(graph.TopDown, "Hot")
	d.Nodes[0].Style = graph.Style{Fill: "#ff0000", Stroke: "#00ff00"}
	s := layout.Layout(d, layout.Options{})
	cells := render.Cells(s, render.Options{})
	r := s.Boxes[0].Rect
	if c := cells[r.Y][r.X]; c.Filled || c.Style.Stroke != "#00ff00" {
		t.Fatalf("border cell %+v", c)
	}
	if c := cells[r.Y+1][r.X+1]; !c.Filled || c.Style.Fill != "#ff0000" {
		t.Fatalf("interior cell %+v", c)
	}
}

func TestPieBarsAreProportional(t *testing.T) {
	d := &graph.Diagram{Kind: graph.Pie, Title: "Pets", Pie: &graph.PieModel{Slices: []graph.Slice{{Label: "Dogs", Value: 3}, {Label: "Cats", Value: 1}}}}
	s := layout.Layout(d, layout.Options{})
	if len(s.Wedges) != 2 || s.Wedges[0].Rect.W <= 2*s.Wedges[1].Rect.W {
		t.Fatalf("wedges %+v", s.Wedges)
	}
	joined := strings.Join(render.Lines(s, render.Options{}), "\n")
	for _, want := range []string{"Pets", "Dogs", "75.0%", "25.0%", "█"} {
		if !strings.Contains(joined, want) {
			t.Fatalf("pie is missing %q:\n%s", want, joined)
		}
	}
}

func TestEmptyScenesRenderNothing(t *testing.T) {
	if render.Cells(&graph.Scene{}, render.Options{}) != nil || len(render.Lines(nil, render.Options{})) != 0 {
		t.Fatal("an empty scene drew cells")
	}
}
