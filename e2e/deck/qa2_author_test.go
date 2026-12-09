package deck

import (
	"testing"
	"time"
)

func TestQA2SlideStatusMessagesClearWhenUndone(t *testing.T) {
	t.Parallel()
	tm := startOps(t, launch{})
	openPanel(tm)
	focus := func() { runPalette(tm, "focus slides", "Deck: Focus Slides Panel") }
	focus()
	tm.Press("alt+down")
	tm.WaitFor("Moved slide 1 to 2")
	tm.WaitFor("2 One")
	tm.Press("ctrl+z")
	tm.WaitFor("1 One")
	tm.WaitGone("Moved slide 1 to 2", 2*time.Second)
	expectOps(t, tm, opsSource, "undo in the panel")

	tm.Press("delete")
	tm.WaitFor("Deleted slide 1")
	tm.Press("esc")
	tm.Press("ctrl+z")
	tm.WaitGone("Deleted slide 1", 2*time.Second)
	expectOps(t, tm, opsSource, "undo in the editor")

	focus()
	tm.Press("alt+down")
	tm.WaitFor("Moved slide 1 to 2")
	tm.Press("alt+down")
	s := tm.WaitFor("Moved slide 2 to 3")
	if s.Contains("Moved slide 1 to 2") {
		t.Fatalf("a newer message replaces the older one:\n%s", s.Text())
	}
	tm.Press("ctrl+z", "ctrl+z")
	tm.WaitGone("Moved slide 2 to 3", 2*time.Second)
	expectOps(t, tm, opsSource, "two undos")
	quit(t, tm)
}

func TestQA2LeavingThePresenterOnTheSameSlideKeepsTheCursorAndSelection(t *testing.T) {
	t.Parallel()
	tm := startOps(t, launch{})
	goToLine(tm, 9)
	tm.Press("end", "shift+left", "shift+left")
	tm.WaitFor("Ln 9, Col 3")
	tm.Press("shift+f5")
	tm.WaitFor("2 / 3")
	tm.Press("esc")
	s := tm.WaitFor("Slide 2/3")
	if !s.Contains("Ln 9, Col 3") || !s.Contains("2 selected") {
		t.Fatalf("Esc on the slide the cursor was in must leave the cursor and selection alone:\n%s", s.Text())
	}
	tm.Press("shift+f5")
	tm.WaitFor("2 / 3")
	tm.Press("right")
	tm.WaitFor("3 / 3")
	tm.Press("esc")
	tm.WaitFor("Slide 3/3")
	tm.WaitFor("Ln 13, Col 1")
	quit(t, tm)
}

func TestQA2SlidesPanelKeepsTheCurrentMarkerBesideThreeDigitNumbers(t *testing.T) {
	t.Parallel()
	tm := start(t, launch{cols: 100, rows: 30, files: map[string]string{"many.md": numberedSlides(300)}})
	tm.WaitFor("## Slide number 001")
	runPalette(tm, "slides panel", "Deck: Slides Panel")
	tm.WaitFor("1 Slide number 001")
	runPalette(tm, "focus slides", "Deck: Focus Slides Panel")
	tm.Press("end", "enter")
	tm.WaitFor("Slide 300/300")
	s := tm.WaitFor("300 Slide number 300")
	x, y := find(t, s, "300 Slide number 300")
	marker := s.Cell(0, y).Content
	if x < 2 || marker != "▌" || s.Cell(x-1, y).Content != " " {
		t.Fatalf("the current-slide marker %q at column 0 must sit beside the number at column %d:\n%s", marker, x, s.Text())
	}
	if _, y99 := find(t, s, "299 Slide number 299"); s.Cell(x, y99).Content != "2" {
		t.Fatalf("slide numbers must line up:\n%s", s.Text())
	}
	quit(t, tm)
}
