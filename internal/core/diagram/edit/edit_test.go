package edit

import (
	"fmt"
	"math/rand/v2"
	"slices"
	"strings"
	"testing"

	"mdoffice/internal/core/diagram/graph"
	"mdoffice/internal/core/diagram/mermaid"
)

const flow = `flowchart LR
    A[Start] --> B{Is it?} --> C
    B -->|Yes| D(OK)
    C & D --> E[(DB)]
    subgraph one [The One]
        direction TB
        a1 --> a2
    end
    class A,B warn
    style C fill:red
    %% mdo: pos A 4 6`

func split(s string) []string { return strings.Split(s, "\n") }

func edges(d *graph.Diagram) string {
	parts := make([]string, len(d.Edges))
	for i, e := range d.Edges {
		parts[i] = e.From + ">" + e.To
		if e.Label != "" {
			parts[i] += ":" + e.Label
		}
		if e.Stroke == graph.StrokeDotted {
			parts[i] += "~"
		}
	}
	slices.Sort(parts)
	return strings.Join(parts, " ")
}

func clean(t *testing.T, lines []string) *graph.Diagram {
	t.Helper()
	d := mermaid.Parse(lines)
	if len(d.Problems) > 0 {
		t.Fatalf("the edit made problems %+v in:\n%s", d.Problems, strings.Join(lines, "\n"))
	}
	return d
}

func changedLines(before, after []string) []int {
	var changed []int
	for i, line := range before {
		if !slices.Contains(after, line) {
			changed = append(changed, i)
		}
	}
	return changed
}

func onlyChanged(t *testing.T, before, after []string, allowed ...int) {
	t.Helper()
	for _, i := range changedLines(before, after) {
		if !slices.Contains(allowed, i) {
			t.Fatalf("line %d %q changed but should not have:\n%s", i, before[i], strings.Join(after, "\n"))
		}
	}
}

func TestAddNodeAppendsBeforePinsWithTheDocumentsIndent(t *testing.T) {
	before := split(flow)
	after, id := AddNode(before, `odd "label" [x]`, graph.ShapeRound)
	d := clean(t, after)
	if id != "n1" || d.Node(id) == nil || d.Node(id).Label != `odd "label" [x]` || d.Node(id).Shape != graph.ShapeRound {
		t.Fatalf("added %q: %+v", id, d.Node(id))
	}
	if after[len(after)-2] != `    n1("odd #quot;label#quot; [x]")` || after[len(after)-1] != before[len(before)-1] {
		t.Fatalf("placement:\n%s", strings.Join(after, "\n"))
	}
	onlyChanged(t, before, after)
	_, second := AddNode(after, "again", graph.ShapeRect)
	if second != "n2" {
		t.Fatalf("second id %q", second)
	}
}

func TestSetLabelKeepsIDAndBracketsAndAddsThemWhenMissing(t *testing.T) {
	before := split(flow)
	after := SetLabel(before, "B", "Really?")
	if after[1] != "    A[Start] --> B{Really?} --> C" {
		t.Fatalf("got %q", after[1])
	}
	onlyChanged(t, before, after, 1)
	after = SetLabel(before, "C", "see | that")
	d := clean(t, after)
	if d.Node("C").Label != "see | that" || d.Node("C").Shape != graph.ShapeRect || edges(d) != edges(mermaid.Parse(before)) {
		t.Fatalf("label on a bare id:\n%s", strings.Join(after, "\n"))
	}
	onlyChanged(t, before, after, 1)
	twice := split("graph TD\n  X[first] --> Y\n  X[second]")
	after = SetLabel(twice, "X", "third")
	if after[1] != twice[1] || after[2] != "  X[third]" {
		t.Fatalf("the label that wins is the last one written:\n%s", strings.Join(after, "\n"))
	}
}

func TestSetShapeKeepsTheLabel(t *testing.T) {
	before := split(flow)
	for _, shape := range []graph.Shape{graph.ShapeStadium, graph.ShapeDiamond, graph.ShapeTrapezoid, graph.ShapeCircle, graph.ShapeDatabase, graph.ShapeText} {
		after := SetShape(before, "A", shape)
		d := clean(t, after)
		if d.Node("A").Shape != shape || d.Node("A").Label != "Start" {
			t.Fatalf("shape %d: %+v\n%s", shape, *d.Node("A"), strings.Join(after, "\n"))
		}
		onlyChanged(t, before, after, 1)
	}
}

func TestDeleteNodesSplitsChainsAndDropsReferences(t *testing.T) {
	before := split(flow)
	after := DeleteNodes(before, []string{"B"})
	d := clean(t, after)
	if d.Node("B") != nil {
		t.Fatal("B is still there")
	}
	if got := edges(d); got != "C>E D>E a1>a2" {
		t.Fatalf("edges %s", got)
	}
	for _, id := range []string{"A", "C", "D"} {
		if d.Node(id) == nil {
			t.Fatalf("%s vanished with B:\n%s", id, strings.Join(after, "\n"))
		}
	}
	if d.Node("A").Label != "Start" || d.Node("D").Label != "OK" {
		t.Fatalf("labels defined beside B were lost:\n%s", strings.Join(after, "\n"))
	}
	if !slices.Contains(after, "    class A warn") {
		t.Fatalf("class list not trimmed:\n%s", strings.Join(after, "\n"))
	}
	onlyChanged(t, before, after, 1, 2, 8)
	after = DeleteNodes(before, []string{"A", "C"})
	d = clean(t, after)
	if slices.ContainsFunc(after, func(s string) bool { return strings.Contains(s, "style C") || strings.Contains(s, "pos A") }) {
		t.Fatalf("style and pin of deleted nodes remain:\n%s", strings.Join(after, "\n"))
	}
	if got := edges(d); got != "B>D:Yes D>E a1>a2" {
		t.Fatalf("edges %s", got)
	}
}

func TestEdgeEditsAreInPlaceForSingleLinksAndSplitAmpersands(t *testing.T) {
	before := split(flow)
	after := SetEdgeLabel(before, 2, "No | way")
	d := clean(t, after)
	if d.Edges[2].Label != "No | way" || d.Edges[2].From != "B" || d.Edges[2].To != "D" {
		t.Fatalf("edge %+v", *d.Edges[2])
	}
	onlyChanged(t, before, after, 2)
	after = SetEdgeStroke(before, 0, graph.StrokeDotted)
	if after[1] != "    A[Start] -.-> B{Is it?} --> C" {
		t.Fatalf("stroke: %q", after[1])
	}
	after = SetEdgeLabel(before, 3, "from C")
	d = clean(t, after)
	if got := edges(d); got != "A>B B>C B>D:Yes C>E:from C D>E a1>a2" {
		t.Fatalf("edges %s\n%s", got, strings.Join(after, "\n"))
	}
	if d.Node("E").Shape != graph.ShapeDatabase {
		t.Fatalf("splitting an & lost the shape of E")
	}
	onlyChanged(t, before, after, 3)
	after = SetEdgeLabel(before, 2, "")
	if after[2] != "    B --> D(OK)" {
		t.Fatalf("clearing a label: %q", after[2])
	}
}

func TestDeleteAndReverseEdges(t *testing.T) {
	before := split(flow)
	after := DeleteEdge(before, 0)
	d := clean(t, after)
	if got := edges(d); got != "B>C B>D:Yes C>E D>E a1>a2" || d.Node("A") == nil || d.Node("A").Label != "Start" {
		t.Fatalf("delete first link of a chain: %s\n%s", got, strings.Join(after, "\n"))
	}
	after = DeleteEdge(before, 4)
	d = clean(t, after)
	if got := edges(d); got != "A>B B>C B>D:Yes C>E a1>a2" {
		t.Fatalf("delete one of an &: %s", got)
	}
	after = ReverseEdge(before, 2)
	if after[2] != "    D(OK) -->|Yes| B" {
		t.Fatalf("reverse: %q", after[2])
	}
	after = ReverseEdge(before, 1)
	d = clean(t, after)
	if got := edges(d); got != "A>B B>D:Yes C>B C>E D>E a1>a2" {
		t.Fatalf("reverse inside a chain: %s", got)
	}
	single := split("graph TD\n  A --> B")
	if after := DeleteEdge(single, 0); len(clean(t, after).Nodes) != 2 {
		t.Fatalf("deleting the only edge must keep both nodes:\n%s", strings.Join(after, "\n"))
	}
	if after := AddEdge(single, "B", "A", "back"); edges(clean(t, after)) != "A>B B>A:back" {
		t.Fatalf("add edge:\n%s", strings.Join(after, "\n"))
	}
}

func TestPinsLiveInOneSortedTrailingBlock(t *testing.T) {
	before := split(flow)
	after := SetPins(before, map[string]graph.Point{"B": {X: 1, Y: 2}, "A": {X: 9, Y: -1}})
	d := clean(t, after)
	if *d.Node("A").Pin != (graph.Point{X: 9, Y: -1}) || *d.Node("B").Pin != (graph.Point{X: 1, Y: 2}) {
		t.Fatalf("pins %v %v", d.Node("A").Pin, d.Node("B").Pin)
	}
	if got := after[len(after)-2:]; got[0] != "    %% mdo: pos A 9 -1" || got[1] != "    %% mdo: pos B 1 2" {
		t.Fatalf("block %q", got)
	}
	onlyChanged(t, before, after, len(before)-1)
	if again := SetPins(after, map[string]graph.Point{"B": {X: 1, Y: 2}}); !slices.Equal(again, after) {
		t.Fatalf("setting the same pin changed the text")
	}
	cleared := ClearPins(after, []string{"A"})
	if d := clean(t, cleared); d.Node("A").Pin != nil || d.Node("B").Pin == nil {
		t.Fatalf("clear one pin:\n%s", strings.Join(cleared, "\n"))
	}
	if d := clean(t, ClearPins(after, nil)); d.Node("B").Pin != nil {
		t.Fatal("clear all left a pin")
	}
}

func TestSetDirection(t *testing.T) {
	before := split(flow)
	after := SetDirection(before, graph.TopDown)
	if after[0] != "flowchart TD" || clean(t, after).Direction != graph.TopDown {
		t.Fatalf("got %q", after[0])
	}
	onlyChanged(t, before, after, 0)
	for src, want := range map[string]string{"graph": "graph BT", "graph;A-->B": "graph BT;A-->B", "flowchart  ": "flowchart  BT"} {
		if got := SetDirection(split(src), graph.BottomUp)[0]; got != want {
			t.Errorf("%q gave %q want %q", src, got, want)
		}
	}
	state := split("stateDiagram-v2\n  [*] --> A")
	after = SetDirection(state, graph.LeftRight)
	if clean(t, after).Direction != graph.LeftRight || after[1] != "  direction LR" {
		t.Fatalf("state:\n%s", strings.Join(after, "\n"))
	}
	if again := SetDirection(after, graph.TopDown); again[1] != "  direction TB" || len(again) != len(after) {
		t.Fatalf("state replace:\n%s", strings.Join(again, "\n"))
	}
}

func TestGroupAndUngroup(t *testing.T) {
	before := split(flow)
	after, id := Group(before, []string{"A", "B"}, "Pair [1]")
	d := clean(t, after)
	if id != "g1" || d.Node("A").Parent != "g1" || d.Node("B").Parent != "g1" || d.Group("g1").Label != "Pair [1]" {
		t.Fatalf("group %q:\n%s", id, strings.Join(after, "\n"))
	}
	if d.Node("C").Parent != "" || edges(d) != edges(mermaid.Parse(before)) {
		t.Fatalf("grouping changed other nodes or edges")
	}
	onlyChanged(t, before, after)
	after, id = Group(before, []string{"a1"}, "")
	d = clean(t, after)
	if d.Node("a1").Parent != id || d.Group(id).Parent != "one" || d.Node("a2").Parent != "one" {
		t.Fatalf("nested group:\n%s", strings.Join(after, "\n"))
	}
	if _, id := Group(before, []string{"A", "a1"}, ""); id != "" {
		t.Fatalf("nodes in different groups must not be grouped")
	}
	after = Ungroup(before, "one")
	d = clean(t, after)
	if d.Group("one") != nil || d.Node("a1").Parent != "" || !slices.Contains(after, "    a1 --> a2") || slices.ContainsFunc(after, func(s string) bool { return strings.Contains(s, "direction") }) {
		t.Fatalf("ungroup:\n%s", strings.Join(after, "\n"))
	}
	onlyChanged(t, before, after, 4, 5, 6, 7)
}

const state = `stateDiagram-v2
    [*] --> Idle
    Idle --> Busy : start
    state Busy {
        [*] --> Work
    }
    Idle : waiting`

func TestStateEdits(t *testing.T) {
	before := split(state)
	after, id := AddNode(before, `Done "now"`, graph.ShapeRect)
	d := clean(t, after)
	if d.Node(id) == nil || d.Node(id).Label != "Done 'now'" {
		t.Fatalf("add:\n%s", strings.Join(after, "\n"))
	}
	after = SetLabel(before, "Idle", "Resting")
	if clean(t, after).Node("Idle").Label != "Resting" {
		t.Fatalf("label:\n%s", strings.Join(after, "\n"))
	}
	onlyChanged(t, before, after, 6)
	after = SetLabel(before, "Work", "Working")
	if d := clean(t, after); d.Node("Work").Label != "Working" || d.Node("Work").Parent != "Busy" {
		t.Fatalf("label inside a composite:\n%s", strings.Join(after, "\n"))
	}
	after = AddEdge(before, "Busy/[*]start", "Work", "go")
	if d := clean(t, after); edges(d) != "Busy/[*]start>Work Busy/[*]start>Work:go Idle>Busy:start [*]start>Idle" {
		t.Fatalf("edge inside composite: %s\n%s", edges(d), strings.Join(after, "\n"))
	}
	after = SetEdgeLabel(before, 0, "boot")
	if after[1] != "    [*] --> Idle : boot" {
		t.Fatalf("edge label %q", after[1])
	}
	after = DeleteEdge(before, 1)
	if d := clean(t, after); edges(d) != "Busy/[*]start>Work [*]start>Idle" || d.Node("Busy") != nil {
		t.Fatalf("delete transition:\n%s", strings.Join(after, "\n"))
	}
	after = DeleteNodes(before, []string{"Idle"})
	if d := clean(t, after); d.Node("Idle") != nil || edges(d) != "Busy/[*]start>Work" {
		t.Fatalf("delete state:\n%s", strings.Join(after, "\n"))
	}
}

func TestOtherKindsAreLeftAlone(t *testing.T) {
	for _, src := range []string{"sequenceDiagram\n  A->>B: hi", "erDiagram\n  A ||--o{ B : r", "pie\n  \"a\" : 1"} {
		lines := split(src)
		if out, id := AddNode(lines, "x", graph.ShapeRect); id != "" || !slices.Equal(out, lines) {
			t.Errorf("%q changed by AddNode", src)
		}
		if out := DeleteEdge(lines, 0); !slices.Equal(out, lines) {
			t.Errorf("%q changed by DeleteEdge", src)
		}
	}
}

func randomFlowchart(r *rand.Rand) []string {
	lines := []string{"flowchart TD"}
	ids := []string{"A", "B", "C", "D", "E", "F"}
	shapes := []string{"", "[x]", "(r)", "{d}", "((c))", `["q [x]"]`}
	links := []string{"-->", "---", "-.->", "==>", "-->|lbl|", "-- t -->", "--o"}
	ref := func() string { return ids[r.IntN(len(ids))] + shapes[r.IntN(len(shapes))] }
	open := 0
	for range 3 + r.IntN(8) {
		switch r.IntN(7) {
		case 0:
			lines = append(lines, "  "+ref())
		case 1:
			if open < 2 {
				lines = append(lines, fmt.Sprintf("  subgraph s%d [S]", len(lines)))
				open++
				continue
			}
			fallthrough
		case 2:
			if open > 0 {
				lines = append(lines, "  end")
				open--
				continue
			}
			fallthrough
		case 3:
			lines = append(lines, "  "+ref()+" & "+ref()+" "+links[r.IntN(len(links))]+" "+ref())
		default:
			line := "  " + ref()
			for range 1 + r.IntN(3) {
				line += " " + links[r.IntN(len(links))] + " " + ref()
			}
			lines = append(lines, line)
		}
	}
	for ; open > 0; open-- {
		lines = append(lines, "  end")
	}
	return lines
}

func TestRandomEditSequencesNeverBreakTheDiagram(t *testing.T) {
	r := rand.New(rand.NewPCG(7, 11))
	labels := []string{"plain", "with | pipe", `quote "x"`, "[brackets]", "two\nlines", "end", "a/b\\c"}
	shapes := []graph.Shape{graph.ShapeRect, graph.ShapeRound, graph.ShapeDiamond, graph.ShapeParallelogram, graph.ShapeTrapezoidAlt, graph.ShapeText, graph.ShapeAsymmetric}
	for round := range 300 {
		lines := randomFlowchart(r)
		if d := mermaid.Parse(lines); len(d.Problems) > 0 {
			t.Fatalf("generator made a broken chart: %+v\n%s", d.Problems, strings.Join(lines, "\n"))
		}
		for step := range 12 {
			d := mermaid.Parse(lines)
			ids := make([]string, len(d.Nodes))
			for i, n := range d.Nodes {
				ids[i] = n.ID
			}
			pick := func() string {
				if len(ids) == 0 {
					return "A"
				}
				return ids[r.IntN(len(ids))]
			}
			label := labels[r.IntN(len(labels))]
			edge := -1
			if len(d.Edges) > 0 {
				edge = r.IntN(len(d.Edges))
			}
			var op string
			var want func(*graph.Diagram) bool
			switch r.IntN(12) {
			case 0:
				op = "add node"
				var id string
				lines, id = AddNode(lines, label, shapes[r.IntN(len(shapes))])
				want = func(n *graph.Diagram) bool { return n.Node(id) != nil && n.Node(id).Label == strings.TrimSpace(label) }
			case 1:
				id := pick()
				op = "label " + id
				lines = SetLabel(lines, id, label)
				want = func(n *graph.Diagram) bool { return d.Node(id) == nil || n.Node(id).Label == strings.TrimSpace(label) }
			case 2:
				id, shape := pick(), shapes[r.IntN(len(shapes))]
				op = "shape " + id
				lines = SetShape(lines, id, shape)
				want = func(n *graph.Diagram) bool { return d.Node(id) == nil || n.Node(id).Shape == shape }
			case 3:
				id := pick()
				op = "delete " + id
				lines = DeleteNodes(lines, []string{id})
				want = func(n *graph.Diagram) bool {
					return n.Node(id) == nil && len(n.Nodes) == len(d.Nodes)-boolInt(d.Node(id) != nil)
				}
			case 4:
				a, b := pick(), pick()
				op = "connect " + a + " " + b
				lines = AddEdge(lines, a, b, label)
				want = func(n *graph.Diagram) bool {
					return d.Node(a) == nil || d.Node(b) == nil || len(n.Edges) == len(d.Edges)+1
				}
			case 5:
				op = fmt.Sprintf("delete edge %d", edge)
				lines = DeleteEdge(lines, edge)
				want = func(n *graph.Diagram) bool {
					return edge < 0 || len(n.Edges) == len(d.Edges)-1 && len(n.Nodes) == len(d.Nodes)
				}
			case 6:
				op = fmt.Sprintf("label edge %d", edge)
				lines = SetEdgeLabel(lines, edge, label)
				want = func(n *graph.Diagram) bool { return len(n.Edges) == len(d.Edges) && len(n.Nodes) == len(d.Nodes) }
			case 7:
				op = fmt.Sprintf("reverse edge %d", edge)
				lines = ReverseEdge(lines, edge)
				want = func(n *graph.Diagram) bool { return len(n.Edges) == len(d.Edges) && len(n.Nodes) == len(d.Nodes) }
			case 8:
				op = "pin"
				lines = SetPins(lines, map[string]graph.Point{pick(): {X: r.IntN(50), Y: r.IntN(50)}})
				want = func(n *graph.Diagram) bool { return len(n.Nodes) == len(d.Nodes) }
			case 9:
				op = "group"
				lines, _ = Group(lines, []string{pick()}, label)
				want = func(n *graph.Diagram) bool { return len(n.Nodes) == len(d.Nodes) && len(n.Edges) == len(d.Edges) }
			case 10:
				op = "ungroup"
				if len(d.Groups) > 0 {
					lines = Ungroup(lines, d.Groups[r.IntN(len(d.Groups))].ID)
				}
				want = func(n *graph.Diagram) bool { return len(n.Nodes) == len(d.Nodes) && len(n.Edges) == len(d.Edges) }
			default:
				op = "direction"
				lines = SetDirection(lines, graph.Direction(r.IntN(4)))
				want = func(n *graph.Diagram) bool { return len(n.Nodes) == len(d.Nodes) }
			}
			n := mermaid.Parse(lines)
			if len(n.Problems) > 0 || !want(n) {
				t.Fatalf("round %d step %d %s broke it: %+v\nbefore nodes %d edges %d, after %d %d\n%s", round, step, op, n.Problems, len(d.Nodes), len(d.Edges), len(n.Nodes), len(n.Edges), strings.Join(lines, "\n"))
			}
		}
	}
}
