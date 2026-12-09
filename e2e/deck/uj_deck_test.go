package deck

import (
	"strings"
	"testing"

	"mdoffice/e2e/rig"
)

func rowOf(t testing.TB, s *rig.Screen, text string) int {
	t.Helper()
	_, y := find(t, s, text)
	return y
}

func TestUJDeckFileExportOffersSlideExportsFirst(t *testing.T) {
	t.Parallel()
	tm := startOps(t, launch{cols: 120, rows: 36})
	clickMenu(t, tm, "File")
	s := tm.WaitFor("Export…")
	if s.Contains("Export Slides…") {
		t.Fatalf("the File menu still has a separate slide export:\n%s", s.Text())
	}
	tm.ClickText("Export…")
	s = tm.WaitFor("Slides (PDF)")
	pdf, html := rowOf(t, s, "Slides (PDF)"), rowOf(t, s, "Slides (HTML)")
	document := rowOf(t, s, "Plain text")
	if pdf > html || html > document {
		t.Fatalf("the slide formats are not first:\n%s", s.Text())
	}
	tm.Press("2")
	tm.WaitFor("Exported 3 slides to")
	quit(t, tm)
}

func TestUJDeckFileExportHidesSlideExportsOutsideDecks(t *testing.T) {
	t.Parallel()
	tm := start(t, launch{cols: 120, rows: 36, files: map[string]string{"note.md": "# Note\n\njust prose\n"}})
	tm.WaitFor("just prose")
	clickMenu(t, tm, "File")
	tm.WaitFor("Export…")
	tm.ClickText("Export…")
	s := tm.WaitFor("Plain text")
	if s.Contains("Slides (PDF)") {
		t.Fatalf("a plain note offers slide exports:\n%s", s.Text())
	}
	tm.Press("esc")
	quit(t, tm)
}

func TestUJDeckPaletteRanksSlideExportsFirst(t *testing.T) {
	t.Parallel()
	tm := startOps(t, launch{cols: 120, rows: 40})
	for _, query := range []string{"pdf", "export"} {
		tm.Press("f1")
		tm.WaitFor("Type a command")
		tm.Type(query)
		tm.WaitFor("⌕ " + query)
		s := tm.WaitGone("Deck: New Slide")
		deck := rowOf(t, s, "Deck: Export")
		file := rowOf(t, s, "File: Export")
		if deck > file {
			t.Fatalf("for %q a document export ranks above the slide exports:\n%s", query, s.Text())
		}
		tm.Press("esc")
		tm.WaitGone("Type a command")
	}
	quit(t, tm)
}

func TestUJDeckFormatMenuHasSlidesGroup(t *testing.T) {
	t.Parallel()
	tm := startOps(t, launch{cols: 120, rows: 36})
	clickMenu(t, tm, "Format")
	tm.WaitFor("Slides")
	tm.ClickText("Slides ")
	s := tm.WaitFor("Slide Transition…")
	for _, want := range []string{"Deck Style…", "Slide Layout…", "Slide Background…"} {
		if !s.Contains(want) {
			t.Fatalf("the Slides group lacks %q:\n%s", want, s.Text())
		}
	}
	tm.Press("esc", "esc")
	quit(t, tm)
}

func TestUJDeckDeleteSlideHasKeyAndEditMenuSpot(t *testing.T) {
	t.Parallel()
	tm := startOps(t, launch{cols: 120, rows: 36})
	clickMenu(t, tm, "Edit")
	s := tm.WaitFor("Delete Slide")
	if line := s.Line(rowOf(t, s, "Delete Slide")); !strings.Contains(line, "Alt+Shift+X") {
		t.Fatalf("Delete Slide does not show its key: %q", line)
	}
	tm.Press("esc")
	tm.WaitGone("Delete Slide")
	tm.Press("alt+shift+x")
	tm.WaitFor("Deleted slide 1")
	tm.WaitFor("Slide 1/2")
	if tm.Screen().Contains("alpha") {
		t.Fatalf("slide one is still there:\n%s", tm.Screen().Text())
	}
	quit(t, tm)
}

const ujDiagramDeck = "# Flows\n\nintro\n\n---\n\n## Pipeline\n\n```mermaid\nflowchart TD\n    a[Alpha] --> b[Beta]\n    b --> c[Gamma]\n    c --> d[Delta]\n```\n"

func TestUJOverviewAndSlidesPanelDrawDiagrams(t *testing.T) {
	t.Parallel()
	tm := start(t, launch{cols: 120, rows: 40, files: map[string]string{"flows.md": ujDiagramDeck}})
	tm.WaitFor("# Flows")
	present(tm, 2)
	tm.Press("o")
	s := tm.WaitFor("Pipeline")
	if s.Contains("flowchart") || s.Contains("-->") {
		t.Fatalf("the overview shows mermaid source:\n%s", s.Text())
	}
	tm.Press("esc")
	tm.Press("esc")
	tm.WaitFor("Ln ")
	runPalette(tm, "Deck: Slides Panel", "Deck: Slides Panel")
	s = tm.WaitFor("Pipeline")
	panel := s.Region(0, 0, 40, 40).Text()
	if strings.Contains(panel, "flowchart") {
		t.Fatalf("the slides panel shows mermaid source:\n%s", s.Text())
	}
	quit(t, tm)
}

func TestUJNotesShowTimeLeftAndPaceFromDuration(t *testing.T) {
	t.Parallel()
	tm := start(t, launch{cols: 120, rows: 40, files: map[string]string{"timed.md": "---\nduration: 10m\n---\n# One\n\n<!-- notes: hello -->\n\n---\n\n## Two\n"}})
	tm.WaitFor("# One")
	present(tm, 2)
	tm.Press("n")
	tm.WaitFor("left · on pace")
	quit(t, tm)
}
