package diagram

import (
	"testing"
)

func TestCellsAutoContrastAndNoteColour(t *testing.T) {
	body := []string{
		"flowchart TD",
		"  A[Light]",
		"  B[Dark]",
		"  C[Explicit]",
		"  style A fill:#fdd",
		"  style B fill:#112233",
		"  style C fill:#fdd,color:#005500",
	}
	grid := Cells(body, 80, 40, CellOptions{
		Colours: Colours{Text: "#eeeeee", Border: "#888888", Note: "#d4a72c"},
	})
	foundLight, foundDark, foundExplicit := false, false, false
	for _, row := range grid {
		for _, c := range row {
			switch {
			case c.BG == "#ffdddd" && c.Text == "L":
				foundLight = true
				if c.FG != "#1f2328" {
					t.Errorf("light fill FG = %q, want #1f2328", c.FG)
				}
			case c.BG == "#112233" && c.Text == "D":
				foundDark = true
				if c.FG != "#f0f3f6" {
					t.Errorf("dark fill FG = %q, want #f0f3f6", c.FG)
				}
			case c.BG == "#ffdddd" && c.Text == "E":
				foundExplicit = true
				if c.FG != "#005500" {
					t.Errorf("explicit color FG = %q, want #005500", c.FG)
				}
			}
		}
	}
	if !foundLight || !foundDark || !foundExplicit {
		t.Fatalf("missing styled cells: light=%v dark=%v explicit=%v", foundLight, foundDark, foundExplicit)
	}

	noteGrid := Cells([]string{
		"stateDiagram-v2",
		"  Idle --> Active",
		"  note right of Idle: waiting",
	}, 80, 40, CellOptions{
		Colours: Colours{Text: "#eeeeee", Border: "#888888", Note: "#d4a72c"},
	})
	foundNoteBorder := false
	for _, row := range noteGrid {
		for _, c := range row {
			if c.FG == "#d4a72c" {
				foundNoteBorder = true
			}
		}
	}
	if !foundNoteBorder {
		t.Errorf("expected Colours.Note (#d4a72c) to be applied to note border")
	}
}

func TestFitTightensLabelWidthForNarrowTerminals(t *testing.T) {
	body := []string{
		"flowchart LR",
		"  A[Validate Incoming Request] --> B[Transform Payload Data] --> C[Persist To Primary Store]",
	}
	_, scene := Fit(body, 74, 20)
	if scene.W > 74 {
		t.Errorf("narrow Fit width = %d, want <= 74", scene.W)
	}
	if _, ok := FitCells(body, 74, 20, CellOptions{}); !ok {
		t.Errorf("FitCells returned false for 74x20 terminal")
	}
}
