package mermaid

import (
	"testing"

	"mdoffice/internal/core/diagram/graph"
)

func TestFlowchartNestedDelimitersInLabels(t *testing.T) {
	d := Parse([]string{
		"flowchart TD",
		"  A(Process (v2)) --> B[Items [0..n]]",
		"  B --> C((Circle (1)))",
		"  C --> D{Check {x}}",
		"  D --> E[1) Step]",
	})
	if len(d.Problems) != 0 {
		t.Fatalf("unexpected problems: %+v", d.Problems)
	}
	want := map[string]string{
		"A": "Process (v2)",
		"B": "Items [0..n]",
		"C": "Circle (1)",
		"D": "Check {x}",
		"E": "1) Step",
	}
	for id, label := range want {
		n := d.Node(id)
		if n == nil {
			t.Fatalf("missing node %s", id)
		}
		if n.Label != label {
			t.Errorf("node %s label = %q, want %q", id, n.Label, label)
		}
	}
	if len(d.Edges) != 4 {
		t.Errorf("edges = %d, want 4", len(d.Edges))
	}
}

func TestInlineCommentsAcrossParsers(t *testing.T) {
	cases := []struct {
		name  string
		lines []string
		check func(*testing.T, *graph.Diagram)
	}{
		{
			name: "flowchart",
			lines: []string{
				"flowchart LR",
				`  A["50%% off"] --> B[Checkout] %% main path`,
			},
			check: func(t *testing.T, d *graph.Diagram) {
				if got := d.Node("A").Label; got != "50%% off" {
					t.Errorf("quoted %% changed to %q", got)
				}
				if len(d.Edges) != 1 {
					t.Errorf("edges = %d, want 1", len(d.Edges))
				}
			},
		},
		{
			name: "sequence",
			lines: []string{
				"sequenceDiagram",
				"  Alice->>Bob: Hello %% greeting",
			},
			check: func(t *testing.T, d *graph.Diagram) {
				if got := d.Sequence.Steps[0].Message.Text; got != "Hello" {
					t.Errorf("message text = %q, want Hello", got)
				}
			},
		},
		{
			name: "state",
			lines: []string{
				"stateDiagram-v2",
				"  Idle --> Active : start %% transition",
			},
			check: func(t *testing.T, d *graph.Diagram) {
				if got := d.Edges[0].Label; got != "start" {
					t.Errorf("edge label = %q, want start", got)
				}
			},
		},
		{
			name: "class",
			lines: []string{
				"classDiagram",
				"  Animal <|-- Dog %% inheritance",
			},
			check: func(t *testing.T, d *graph.Diagram) {
				if len(d.Edges) != 1 {
					t.Errorf("edges = %d, want 1", len(d.Edges))
				}
			},
		},
		{
			name: "er",
			lines: []string{
				"erDiagram",
				"  USER ||--o{ ORDER : places %% relation",
			},
			check: func(t *testing.T, d *graph.Diagram) {
				if got := d.Edges[0].Label; got != "places" {
					t.Errorf("edge label = %q, want places", got)
				}
			},
		},
		{
			name: "pie",
			lines: []string{
				"pie",
				`  "Cats" : 30 %% pet share`,
			},
			check: func(t *testing.T, d *graph.Diagram) {
				if len(d.Pie.Slices) != 1 || d.Pie.Slices[0].Value != 30 {
					t.Errorf("slices = %+v", d.Pie.Slices)
				}
			},
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			d := Parse(c.lines)
			if len(d.Problems) != 0 {
				t.Fatalf("unexpected problems: %+v", d.Problems)
			}
			c.check(t, d)
		})
	}
}

func TestFlowchartRootDirection(t *testing.T) {
	d := Parse([]string{
		"flowchart",
		"  direction LR",
		"  A --> B",
	})
	if len(d.Problems) != 0 {
		t.Fatalf("unexpected problems: %+v", d.Problems)
	}
	if d.Direction != graph.LeftRight {
		t.Errorf("direction = %v, want LR", d.Direction)
	}
}

func TestBidirectionalSequenceArrows(t *testing.T) {
	d := Parse([]string{
		"sequenceDiagram",
		"  A<<->>B: sync",
		"  B<<-->>C: async",
	})
	if len(d.Problems) != 0 {
		t.Fatalf("unexpected problems: %+v", d.Problems)
	}
	if len(d.Sequence.Steps) != 2 {
		t.Fatalf("steps = %d, want 2", len(d.Sequence.Steps))
	}
	for i, step := range d.Sequence.Steps {
		if step.Message.Head != graph.HeadArrow || step.Message.Tail != graph.HeadArrow {
			t.Errorf("step %d: head=%v tail=%v, want both HeadArrow", i, step.Message.Head, step.Message.Tail)
		}
	}
}

func TestClassAndERInlineEmptyBlocksAndHyphens(t *testing.T) {
	cd := Parse([]string{
		"classDiagram",
		"  class Empty {}",
		"  class Spaced { }",
		"  Auth-Service --> User-Store : reads",
		"  Web-App <|-- Mobile-App",
	})
	if len(cd.Problems) != 0 {
		t.Fatalf("class problems: %+v", cd.Problems)
	}
	if cd.Node("Empty") == nil || cd.Node("Spaced") == nil {
		t.Fatalf("missing inline empty classes")
	}
	if cd.Node("Auth-Service") == nil || cd.Node("User-Store") == nil || len(cd.Edges) != 2 {
		t.Fatalf("hyphenated class relations failed: nodes=%d edges=%d", len(cd.Nodes), len(cd.Edges))
	}

	er := Parse([]string{
		"erDiagram",
		"  CUSTOMER {}",
		"  ORDER { }",
		"  CUSTOMER ||--o{ ORDER : places",
	})
	if len(er.Problems) != 0 {
		t.Fatalf("er problems: %+v", er.Problems)
	}
	if er.Node("CUSTOMER") == nil || er.Node("ORDER") == nil || len(er.Edges) != 1 {
		t.Fatalf("inline empty ER entities failed: nodes=%d edges=%d", len(er.Nodes), len(er.Edges))
	}
}
