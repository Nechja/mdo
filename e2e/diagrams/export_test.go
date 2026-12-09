package diagrams

import (
	"encoding/xml"
	"io"
	"path/filepath"
	"strings"
	"testing"

	"mdoffice/e2e/harness"
)

func TestHTMLExportDrawsEachMermaidBlockAsInlineSVG(t *testing.T) {
	t.Parallel()
	tm := open(t, note(pipeline, login), harness.Launch{})
	runFromPalette(tm, "Export as HTML")
	tm.WaitFor("exports/Notes.html")
	tm.Press("enter")
	tm.WaitFor("Exported to")
	page := harness.ReadFile(t, filepath.Join(tm.Dir(), "exports", "Notes.html"))
	if n := strings.Count(page, `<figure class="diagram"><svg`); n != 2 {
		t.Fatalf("want 2 diagram figures with inline SVG, got %d:\n%s", n, page)
	}
	if strings.Contains(page, "flowchart TD") || strings.Contains(page, "sequenceDiagram") {
		t.Fatalf("the mermaid source leaked into the page instead of the drawing")
	}
	for _, want := range []string{"Smoke tests pass?", "Deploy to staging", "POST /login", "wrong password", `role="img"`, "var(--"} {
		if !strings.Contains(page, want) {
			t.Errorf("the exported diagrams do not contain %q", want)
		}
	}
	start := strings.Index(page, "<svg")
	end := strings.Index(page[start:], "</svg>") + start + len("</svg>")
	dec := xml.NewDecoder(strings.NewReader(page[start:end]))
	for {
		if _, err := dec.Token(); err == io.EOF {
			break
		} else if err != nil {
			t.Fatalf("the first SVG is not well-formed: %v", err)
		}
	}
	harness.Quit(t, tm)
}

func TestPlainTextExportDrawsTheDiagramWithBoxCharacters(t *testing.T) {
	t.Parallel()
	tm := open(t, note(machine), harness.Launch{})
	runFromPalette(tm, "Export as Plain Text")
	tm.WaitFor("exports/Notes.txt")
	tm.Press("enter")
	tm.WaitFor("Exported to")
	text := harness.ReadFile(t, filepath.Join(tm.Dir(), "exports", "Notes.txt"))
	if strings.Contains(text, "stateDiagram-v2") || !strings.Contains(text, "│ Loading │") {
		t.Fatalf("the plain text export does not draw the state machine:\n%s", text)
	}
	harness.Quit(t, tm)
}
