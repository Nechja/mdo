package slide

import (
	"strings"
	"testing"
)

func TestQC6ASlideOfOnlyADiagramIsTitledDiagram(t *testing.T) {
	d := Parse(strings.Split("# Intro\n\n---\n\n```mermaid\nflowchart LR\n  A --> B\n```\n\n---\n\n```go\nx := 1\n```\n", "\n"))
	if got := d.Slides[1].Title; got != "Diagram" {
		t.Fatalf("a diagram-only slide is titled %q", got)
	}
	if got := d.Slides[2].Title; got != "Code (go)" {
		t.Fatalf("a code-only slide is titled %q", got)
	}
}
