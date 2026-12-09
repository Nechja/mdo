package diagram

import (
	"strings"
	"testing"
)

func TestFindBlocksOnlyMatchesMermaidFencesAndSkipsOthers(t *testing.T) {
	lines := strings.Split("```go\n```mermaid\n```\n~~~~ Mermaid\ngraph LR\n```\n~~~~\n  ```mermaid\n  graph TD\n", "\n")
	blocks := FindBlocks(lines)
	if len(blocks) != 2 {
		t.Fatalf("got %d blocks %+v, want the tilde block and the unclosed indented one", len(blocks), blocks)
	}
	if b := blocks[0]; b.Start != 3 || b.End != 6 || !b.Closed || b.Fence != "~~~~" {
		t.Fatalf("the tilde block is %+v", b)
	}
	if got := strings.Join(blocks[0].Body(lines), "|"); got != "graph LR|```" {
		t.Fatalf("a shorter backtick fence must not close a tilde fence, body %q", got)
	}
	if b := blocks[1]; b.Closed || b.Indent != 2 || strings.Join(b.Body(lines), "|") != "graph TD|" {
		t.Fatalf("the unclosed indented block is %+v with body %q", b, b.Body(lines))
	}
}

func TestFitTurnsOrCompactsADiagramThatIsTooBig(t *testing.T) {
	body := []string{"flowchart LR", "    a[Alpha] --> b[Bravo]", "    b --> c[Charlie]", "    c --> d[Delta]", "    d --> e[Echo]"}
	_, wide := Fit(body, 0, 0)
	_, fitted := Fit(body, 30, 0)
	if wide.W <= 30 {
		t.Fatalf("the test needs a diagram wider than 30 cells, got %d", wide.W)
	}
	if fitted.W > 30 {
		t.Fatalf("Fit to 30 columns gave %dx%d", fitted.W, fitted.H)
	}
	cells := Cells(body, 30, 8, CellOptions{Colours: Colours{Text: "#111111", Border: "#222222"}})
	if len(cells) > 8 || len(cells) == 0 || len(cells[0]) > 30 {
		t.Fatalf("Cells ignored the bounds: %d rows", len(cells))
	}
	inked := false
	for _, row := range cells {
		for _, c := range row {
			inked = inked || c.FG == "#222222"
		}
	}
	if !inked {
		t.Fatal("Cells did not colour the borders with the given colour")
	}
}

func TestSVGNamesTheDiagramAndEscapesLabels(t *testing.T) {
	out := SVG([]string{"flowchart TD", `    a["Tom & <Jerry>"] --> b`}, SVGOptions{})
	if !strings.HasPrefix(out, "<svg") || !strings.Contains(out, "Tom &amp; &lt;Jerry&gt;") || strings.Contains(out, "<Jerry>") {
		t.Fatalf("unexpected svg: %s", out)
	}
}

func TestFitCellsDrawsWhatFitsAndRefusesWhatDoesNot(t *testing.T) {
	body := []string{"flowchart LR", "    a[Write] --> b[Review] --> c[Ship]"}
	rows, ok := FitCells(body, 80, 20, CellOptions{Colours: Colours{Border: "#123456"}})
	if !ok || len(rows) == 0 || len(rows) > 20 {
		t.Fatalf("a small flowchart should fit 80x20: ok %v, %d rows", ok, len(rows))
	}
	want := Cells(body, 80, 20, CellOptions{Colours: Colours{Border: "#123456"}})
	if len(want) != len(rows) || len(want[0]) != len(rows[0]) {
		t.Fatalf("FitCells and Cells disagree: %dx%d against %dx%d", len(rows), len(rows[0]), len(want), len(want[0]))
	}
	for y := range rows {
		for x := range rows[y] {
			if rows[y][x] != want[y][x] {
				t.Fatalf("cell %d,%d is %+v, Cells gives %+v", x, y, rows[y][x], want[y][x])
			}
		}
	}
	for name, refused := range map[string][]string{
		"too narrow":  body,
		"not mermaid": {"this is not a diagram"},
		"too large":   ampersandBomb(),
	} {
		width := 80
		if name == "too narrow" {
			width = 6
		}
		if rows, ok := FitCells(refused, width, 20, CellOptions{}); ok || rows != nil {
			t.Fatalf("%s: FitCells drew %d rows", name, len(rows))
		}
	}
}
