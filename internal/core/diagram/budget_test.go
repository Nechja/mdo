package diagram

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"mdoffice/internal/core/diagram/graph"
)

const uiPathLimit = 150 * time.Millisecond

func fanOut(prefix string, from, n int) string {
	parts := make([]string, n)
	for i := range parts {
		parts[i] = fmt.Sprintf("%s%d", prefix, from+i)
	}
	return strings.Join(parts, " & ")
}

func ampersandBomb() []string {
	return []string{"flowchart TD", "    " + fanOut("a", 0, 40) + " --> " + fanOut("b", 0, 40) + " --> " + fanOut("a", 0, 20)}
}

func nearTheCaps() map[string][]string {
	mesh := []string{"flowchart TD"}
	for i := range 20 {
		mesh = append(mesh, "    "+fanOut("r", i*20, 20)+" --> "+fanOut("r", ((i+1)%20)*20, 3))
	}
	chain := []string{"flowchart TD"}
	for i := range graph.MaxNodes - 1 {
		chain = append(chain, fmt.Sprintf("    n%d --> n%d", i, i+1))
		if i%5 == 0 {
			chain = append(chain, fmt.Sprintf("    n%d --> n%d", i, (i*37)%graph.MaxNodes))
		}
	}
	return map[string][]string{
		"mesh":  mesh,
		"dense": {"flowchart TD", "    " + fanOut("a", 0, 30) + " --> " + fanOut("b", 0, 30) + " --> " + fanOut("c", 0, 20)},
		"chain": chain,
	}
}

func TestAnAmpersandBombIsCappedWhileParsingAndNeverLaidOut(t *testing.T) {
	body := ampersandBomb()
	if !Cheap(body) {
		t.Fatalf("a diagram over the caps is refused at once, so it is cheap")
	}
	d, scene := Draw(body, Options{})
	if len(d.Edges) > graph.MaxEdges+1 {
		t.Fatalf("parsing expanded %d connections, the cap is %d", len(d.Edges), graph.MaxEdges)
	}
	if len(scene.Boxes) != 0 || len(scene.Paths) != 0 || len(scene.Notes) == 0 || !strings.HasPrefix(scene.Notes[0], "Too large to draw") {
		t.Fatalf("the oversized diagram was laid out: %d boxes, notes %q", len(scene.Boxes), scene.Notes)
	}
	if cells := Cells(body, 60, 20, CellOptions{}); len(cells) != 0 {
		t.Fatalf("Cells drew %d rows for a diagram over the caps", len(cells))
	}
}

func TestDiagramsAtTheCapsDegradeInsteadOfRoutingForever(t *testing.T) {
	for name, body := range nearTheCaps() {
		d, scene := Draw(body, Options{})
		if d.TooLarge() {
			t.Fatalf("%s: %d nodes and %d edges should be under the caps", name, len(d.Nodes), len(d.Edges))
		}
		if len(scene.Boxes) == 0 {
			t.Fatalf("%s: nothing was drawn", name)
		}
		if len(scene.Paths) < len(d.Edges) && !strings.Contains(strings.Join(scene.Notes, "|"), "connections not drawn") {
			t.Fatalf("%s: %d of %d connections are missing without a note", name, len(d.Edges)-len(scene.Paths), len(d.Edges))
		}
	}
}

func uiPath(body []string) {
	if Cheap(body) {
		Draw(body, Options{})
		Fit(body, 60, 40)
	}
}

func FuzzTheWritePathStaysFastForShortSources(f *testing.F) {
	f.Add(strings.Join(ampersandBomb(), "\n"))
	f.Add("flowchart LR\n    a --> b & c --> d\n    b -->|yes| e{Decide}\n    e -.-> a")
	f.Add("sequenceDiagram\n    A->>B: hi\n    loop forever\n    B-->>A: back\n    end")
	f.Add("stateDiagram-v2\n    [*] --> A\n    A --> B: go\n    B --> [*]")
	f.Fuzz(func(t *testing.T, source string) {
		lines := strings.Split(source, "\n")
		if len(lines) > 50 || len(source) > 4000 {
			return
		}
		took := time.Hour
		for range 3 {
			start := time.Now()
			uiPath(lines)
			if took = min(took, time.Since(start)); took <= uiPathLimit {
				break
			}
		}
		if took > uiPathLimit {
			t.Fatalf("the Write path took %v for %d lines:\n%s", took, len(lines), source)
		}
	})
}

func BenchmarkWritePathAmpersandBomb(b *testing.B) {
	body := ampersandBomb()
	for b.Loop() {
		uiPath(body)
	}
}

func BenchmarkDrawAtTheCaps(b *testing.B) {
	for name, body := range nearTheCaps() {
		b.Run(name, func(b *testing.B) {
			for b.Loop() {
				Draw(body, Options{})
			}
		})
	}
}

func cheapestWorstCases() map[string][]string {
	out := map[string][]string{}
	dense := []string{"flowchart TD"}
	for i := range 20 {
		dense = append(dense, fmt.Sprintf("    n%d[A longer node label %d] -->|label %d| n%d", i, i, i, (i*7+3)%20))
	}
	out["dense"] = dense
	out["fan"] = []string{"flowchart LR", "    " + fanOut("a", 0, 5) + " --> " + fanOut("b", 0, 5)}
	return out
}

func BenchmarkWritePathAtTheCheapLimit(b *testing.B) {
	for name, body := range cheapestWorstCases() {
		if !Cheap(body) {
			b.Fatalf("%s is meant to sit at the cheap limit", name)
		}
		b.Run(name, func(b *testing.B) {
			for b.Loop() {
				uiPath(body)
			}
		})
	}
}

func TestPiesAndSequencesOverTheirCapsAreRefusedCheaply(t *testing.T) {
	pie := []string{"pie title Many"}
	for i := range graph.MaxSlices + 1 {
		pie = append(pie, fmt.Sprintf("    \"s%d\" : %d", i, i+1))
	}
	sequence := []string{"sequenceDiagram"}
	for i := range graph.MaxMessages + 1 {
		sequence = append(sequence, fmt.Sprintf("    A->>B: m%d", i))
	}
	for name, body := range map[string][]string{"pie": pie, "sequence": sequence} {
		if !Cheap(body) {
			t.Fatalf("%s over the cap should be refused at once", name)
		}
		d, scene := Draw(body, Options{})
		if !d.TooLarge() || len(scene.Notes) == 0 || !strings.HasPrefix(scene.Notes[0], "Too large to draw") || len(scene.Wedges)+len(scene.Boxes) != 0 {
			t.Fatalf("%s over the cap was drawn: notes %q", name, scene.Notes)
		}
		under := body[:len(body)-2]
		if d, _ := Draw(under, Options{}); d.TooLarge() {
			t.Fatalf("%s at the cap is refused", name)
		}
	}
}
