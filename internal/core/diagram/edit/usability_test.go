package edit

import (
	"strings"
	"testing"

	"mdoffice/internal/core/diagram/graph"
	"mdoffice/internal/core/diagram/mermaid"
)

func TestSetDirectionIgnoresMindmap(t *testing.T) {
	in := []string{
		"mindmap",
		"  root((Ideas))",
		"    Branch A",
	}
	out := SetDirection(in, graph.TopDown)
	if strings.Join(out, "\n") != strings.Join(in, "\n") {
		t.Errorf("SetDirection modified mindmap:\n%s", strings.Join(out, "\n"))
	}
}

func TestAddEdgeFlowchartInsideSharedSubgraph(t *testing.T) {
	in := []string{
		"flowchart TD",
		"  subgraph api [API Layer]",
		"    A[Auth]",
		"    B[Router]",
		"  end",
		"  C[DB]",
	}
	out := AddEdge(in, "A", "B", "next")
	joined := strings.Join(out, "\n")
	endIdx := strings.Index(joined, "end")
	edgeIdx := strings.Index(joined, "A -->|next| B")
	if edgeIdx < 0 || edgeIdx > endIdx {
		t.Fatalf("expected edge inside subgraph before end:\n%s", joined)
	}
	d := mermaid.Parse(out)
	if len(d.Problems) != 0 || d.Node("A").Parent != "api" || d.Node("B").Parent != "api" {
		t.Fatalf("unexpected parse after AddEdge: problems=%+v", d.Problems)
	}

	cross := AddEdge(in, "B", "C", "")
	crossJoined := strings.Join(cross, "\n")
	if strings.Index(crossJoined, "B --> C") < strings.Index(crossJoined, "end") {
		t.Errorf("cross-subgraph edge should be outside subgraph:\n%s", crossJoined)
	}
}

func TestSetGroupLabel(t *testing.T) {
	cases := []struct {
		name    string
		in      []string
		groupID string
		label   string
		want    string
	}{
		{
			name:    "bracketed flowchart subgraph",
			in:      []string{"flowchart TD", "  subgraph api [Old API]", "    A --> B", "  end"},
			groupID: "api",
			label:   "Core API",
			want:    "Core API",
		},
		{
			name:    "bare flowchart subgraph",
			in:      []string{"flowchart TD", "  subgraph api", "    A --> B", "  end"},
			groupID: "api",
			label:   "Core API",
			want:    "Core API",
		},
		{
			name:    "quoted flowchart subgraph",
			in:      []string{"flowchart TD", `  subgraph "Old Title"`, "    A --> B", "  end"},
			groupID: "subGraph0",
			label:   "New Title",
			want:    "New Title",
		},
		{
			name:    "state composite without label",
			in:      []string{"stateDiagram-v2", "  state Active {", "    A --> B", "  }"},
			groupID: "Active",
			label:   "Active Mode",
			want:    "Active Mode",
		},
		{
			name:    "state composite with label",
			in:      []string{"stateDiagram-v2", `  state "Old Mode" as Active {`, "    A --> B", "  }"},
			groupID: "Active",
			label:   "New Mode",
			want:    "New Mode",
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			out := SetGroupLabel(c.in, c.groupID, c.label)
			d := mermaid.Parse(out)
			if len(d.Problems) != 0 {
				t.Fatalf("problems: %+v\n%s", d.Problems, strings.Join(out, "\n"))
			}
			g := d.Group(c.groupID)
			if g == nil || g.Label != c.want {
				t.Errorf("group %q = %+v, want label %q\n%s", c.groupID, g, c.want, strings.Join(out, "\n"))
			}
		})
	}
}
