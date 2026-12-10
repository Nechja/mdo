package deck

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"mdoffice/e2e/harness"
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
	tm.WaitFor("Exported ")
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
	for _, query := range []string{"export"} {
		tm.Press("f1")
		tm.WaitFor("Type a command")
		tm.Type(query)
		tm.WaitFor("⌕ " + query)
		s := tm.WaitGone("Deck: New Slide")
		chooser := rowOf(t, s, "File: Export…")
		deck := rowOf(t, s, "Deck: Export Slides as PDF")
		file := rowOf(t, s, "File: Export as HTML")
		if chooser > deck || deck > file {
			t.Fatalf("for %q the export chooser, then the slide exports, should lead:\n%s", query, s.Text())
		}
		tm.Press("esc")
		tm.WaitGone("Type a command")
	}
	runPalette(tm, "export as pdf", "File: Export as PDF…")
	s := tm.WaitFor("Enter export · Space style")
	if !s.Contains("One landscape page per slide.") {
		t.Fatalf("the PDF chooser did not open on the slides:\n%s", s.Text())
	}
	tm.Press("esc")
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

func exportChooser(t testing.TB, tm *rig.Term) *rig.Screen {
	t.Helper()
	clickMenu(t, tm, "File")
	tm.WaitFor("Export…")
	tm.ClickText("Export…")
	return tm.WaitFor("Plain text")
}

func TestUJNoteWithOneBreakIsNotTreatedAsADeck(t *testing.T) {
	t.Parallel()
	tm := start(t, launch{cols: 120, rows: 36, files: map[string]string{"note.md": "# Note\n\nfirst part\n\n---\n\nsecond part\n"}})
	tm.WaitFor("second part")
	s := exportChooser(t, tm)
	if s.Contains("Slides (PDF)") {
		t.Fatalf("a note with one break puts slides first:\n%s", s.Text())
	}
	tm.Press("esc")
	tm.WaitGone("Plain text")
	clickMenu(t, tm, "Format")
	s = tm.WaitFor("Bold")
	if s.Contains("Slides ") {
		t.Fatalf("a note with one break shows Format ▸ Slides:\n%s", s.Text())
	}
	tm.Press("esc")
	quit(t, tm)
}

func TestUJMarpFrontMatterMakesADeck(t *testing.T) {
	t.Parallel()
	tm := start(t, launch{cols: 120, rows: 36, files: map[string]string{"talk.md": "---\nmarp: true\n---\n\n# Talk\n\n---\n\nsecond part\n"}})
	tm.WaitFor("second part")
	s := exportChooser(t, tm)
	if rowOf(t, s, "Slides (PDF)") > rowOf(t, s, "Plain text") {
		t.Fatalf("a marp deck does not put slides first:\n%s", s.Text())
	}
	tm.Press("esc")
	quit(t, tm)
}

func TestUJPresentingMakesANoteADeck(t *testing.T) {
	t.Parallel()
	tm := start(t, launch{cols: 120, rows: 36, files: map[string]string{"note.md": "# Note\n\nfirst part\n\n---\n\nsecond part\n"}})
	tm.WaitFor("second part")
	present(tm, 2)
	tm.Press("esc")
	tm.WaitFor("second part")
	s := exportChooser(t, tm)
	if !s.Contains("Slides (PDF)") {
		t.Fatalf("a presented note does not offer slides first:\n%s", s.Text())
	}
	tm.Press("esc")
	quit(t, tm)
}

func TestUJNewPresentationFromThisDocument(t *testing.T) {
	t.Parallel()
	note := "# Plan\n\nWhy we meet.\n\n## Goals\n\n- ship\n\n## Risks\n\nTime\n"
	tm := start(t, launch{cols: 120, rows: 36, files: map[string]string{"plan.md": note}})
	tm.WaitFor("Why we meet.")
	runPalette(tm, "convert slides", "New Presentation from This Document…")
	s := tm.WaitFor("New Presentation from plan.md")
	if !s.Contains("plan slides.md") {
		t.Fatalf("the name prompt does not suggest a file:\n%s", s.Text())
	}
	tm.Press("enter")
	tm.WaitFor("Made 3 slides from plan.md")
	tm.WaitFor("plan slides.md")
	tm.WaitFor("Slide 1/3")
	got := harness.ReadFile(t, filepath.Join(tm.Dir(), "plan slides.md"))
	if want := "# Plan\n\nWhy we meet.\n\n---\n\n## Goals\n\n- ship\n\n---\n\n## Risks\n\nTime\n"; got != want {
		t.Fatalf("the new deck is\n%q", got)
	}
	if harness.ReadFile(t, filepath.Join(tm.Dir(), "plan.md")) != note {
		t.Fatal("the note changed")
	}
	quit(t, tm)
}

func TestUJSlideExportGoesToTheExportsFolderLikeDocuments(t *testing.T) {
	t.Parallel()
	tm := startOps(t, launch{cols: 120, rows: 36})
	runPalette(tm, "slides as html", "Deck: Export Slides as HTML")
	tm.WaitFor("Exported ops.html")
	tm.WaitFor("Open · Copy Path")
	runPalette(tm, "Run Last Notification Action", "Run Last Notification Action")
	tm.WaitFor("Exported ops.html")
	tm.WaitFor("Show in Folder")
	tm.Press("esc")
	tm.WaitGone("Show in Folder")
	if out := harness.ReadFile(t, filepath.Join(tm.Dir(), "exports", "ops.html")); !strings.Contains(out, "<section") {
		t.Fatal("the slides are not in exports/ops.html")
	}
	if _, err := os.Stat(filepath.Join(tm.Dir(), "ops.html")); err == nil {
		t.Fatal("the export was also written next to the source")
	}
	quit(t, tm)
}
