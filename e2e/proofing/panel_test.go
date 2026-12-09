package proofing

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"mdoffice/e2e/harness"
	"mdoffice/e2e/rig"
	"mdoffice/internal/core/theme"
)

const (
	rulesConfig = "[grammar]\nenabled = true\nprovider = \"rules\"\n"
	mixedNote   = "# Mixed\n\nA teh here.\nIt is is fine.\nAnd wrod there.\nThis is an test.\n"
)

func mixed(t testing.TB, s session) *rig.Term {
	t.Helper()
	s.files = map[string]string{"Mixed.md": mixedNote}
	s.open = "Mixed.md"
	s.config += rulesConfig
	tm := s.start(t)
	tm.WaitFor("# Mixed")
	waitSquiggle(tm, "teh here", 3, themeOr(s.theme))
	waitGrammar(tm, "is is fine", 5, themeOr(s.theme))
	return tm
}

func themeOr(id string) string {
	if id == "" {
		return darkTheme
	}
	return id
}

func TestProblemsNextAndPreviousVisitEveryKindInDocumentOrder(t *testing.T) {
	t.Parallel()
	tm := mixed(t, session{})
	stops := []struct{ position, status, hover string }{
		{"Ln 3, Col 6", "Problem 1 of 4", "Not in the dictionary"},
		{"Ln 4, Col 9", "Problem 2 of 4", "Repeated word “is”"},
		{"Ln 5, Col 9", "Problem 3 of 4", "Not in the dictionary"},
		{"Ln 6, Col 11", "Problem 4 of 4", "Use “a” before a consonant sound"},
	}
	for i, stop := range stops {
		tm.Press("f7")
		waitStatus(tm, stop.position)
		waitStatus(tm, stop.status)
		tm.WaitFor(stop.hover)
		if i == 1 {
			tm.SnapshotPNG("next-problem")
			tm.ExpectText("Suggestion: is")
			tm.ExpectText("Alt+J for quick fixes")
		}
	}
	tm.Press("f7")
	waitStatus(tm, "Problem 1 of 4 (wrapped to the first)")
	waitStatus(tm, "3 selected")
	tm.Press("shift+f7")
	waitStatus(tm, "Problem 4 of 4 (wrapped to the last)")
	tm.Press("shift+f7")
	waitStatus(tm, "Problem 3 of 4")
	waitStatus(tm, "Ln 5, Col 9")
	tm.Press("shift+f7")
	waitStatus(tm, "Ln 4, Col 9")

	tm.Press("alt+j")
	tm.WaitFor("Replace with “is”")
	tm.Press("esc")
	tm.Press("ctrl+home")
	menu(t, tm, "Tools", "Next Problem")
	waitStatus(tm, "Ln 3, Col 6")
	palette(tm, "Previous Problem")
	waitStatus(tm, "Problem 4 of 4 (wrapped to the last)")
	harness.Quit(t, tm)
}

func TestProblemsNavigationWithNothingToVisit(t *testing.T) {
	t.Parallel()
	tm := session{files: map[string]string{"Clean.md": "# Clean\n\nNothing is wrong here.\n"}, open: "Clean.md"}.start(t)
	waitStatus(tm, "Spelling: OK")
	tm.Press("f7")
	waitStatus(tm, "No spelling or grammar problems")
	tm.Press("shift+f7")
	waitStatus(tm, "No spelling or grammar problems")
	tm.Press("alt+p")
	tm.WaitFor("No problems in this document")
	tm.WaitFor("All 0")
}

func panelRow(t testing.TB, s *rig.Screen, text string) int {
	t.Helper()
	_, top := find(t, s, "Spelling 2")
	lines := s.Lines()
	for y := top + 1; y < len(lines)-1; y++ {
		if strings.Contains(lines[y], text) {
			return y
		}
	}
	t.Fatalf("no problems row with %q:\n%s", text, s.Text())
	return 0
}

func TestProblemsPanelListsFiltersJumpsAndFixes(t *testing.T) {
	t.Parallel()
	tm := mixed(t, session{})
	tm.Press("alt+p")
	s := tm.WaitFor("All 4")
	tm.WaitFor("the")
	s = tm.WaitFor("word")
	tm.SnapshotPNG("panel")
	find(t, s, "Spelling 2")
	find(t, s, "Grammar 2")
	find(t, s, "Problems")
	rows := []string{"teh", "is is", "wrod", "an"}
	previous := 0
	for _, excerpt := range rows {
		y := panelRow(t, s, excerpt)
		if y <= previous {
			t.Fatalf("row %q is out of document order:\n%s", excerpt, s.Text())
		}
		previous = y
	}
	if line := s.Line(panelRow(t, s, "is is")); !strings.Contains(line, "4  is is") || !strings.Contains(line, "Repeated word “is” › is") {
		t.Fatalf("the grammar row lacks line, excerpt, message and suggestion: %q", line)
	}
	if line := s.Line(panelRow(t, s, "teh")); !strings.Contains(line, "3  teh") || !strings.Contains(line, "Not in the dictionary › the") {
		t.Fatalf("the spelling row lacks line, excerpt, message and suggestion: %q", line)
	}
	selected := rgb(themed(darkTheme).Style(theme.PickerItemSelected).BG)
	x, y := find(t, s, "3  teh")
	if s.Cell(x, y).Bg != selected {
		t.Fatalf("the first problem is not selected in the focused panel")
	}

	tm.Press("down", "enter")
	waitStatus(tm, "Ln 4, Col 9")
	tm.Type("X")
	tm.WaitFor("It X fine.")
	tm.WaitFor("All 3")
	tm.Press("ctrl+z")
	tm.WaitFor("All 4")

	tm.Press("alt+p")
	tm.WaitGone("All 4")
	tm.Press("alt+p")
	tm.WaitFor("All 4")
	tm.Press("tab")
	s = tm.WaitForFunc("only spelling rows", func(s *rig.Screen) bool {
		return !strings.Contains(s.Text(), "Repeated word") && strings.Contains(s.Text(), "3  teh")
	})
	tm.SnapshotPNG("panel-spelling")
	tm.Press("tab")
	tm.WaitForFunc("only grammar rows", func(s *rig.Screen) bool {
		return strings.Contains(s.Text(), "Repeated word") && !strings.Contains(s.Text(), "Not in the dictionary")
	})
	tm.Type("f")
	tm.WaitFor("It is fine.")
	tm.WaitFor("Grammar 1")
	tm.Type("d")
	tm.WaitFor("Grammar 0")
	tm.WaitFor("No grammar problems")
	tm.ExpectText("This is an test.")
	tm.Press("shift+tab")
	tm.WaitFor("3  teh")
	tm.Type("f")
	tm.WaitFor("A the here.")
	tm.WaitFor("Spelling 1")
	tm.Type("d")
	tm.WaitFor("No spelling problems")
	waitPlain(tm, "wrod there")
	tm.Type("1")
	tm.WaitFor("No problems in this document")
	tm.Press("esc")
	tm.Press("ctrl+z")
	tm.WaitFor("A teh here.")
	tm.Press("ctrl+z")
	tm.WaitFor("It is is fine.")
	save(t, tm, "Mixed.md", "A teh here.\nIt is is fine.\n")
	harness.Quit(t, tm)
}

func TestProblemsPanelByMouseAndMenu(t *testing.T) {
	t.Parallel()
	tm := mixed(t, session{theme: lightTheme})
	menu(t, tm, "View", "Problems Panel")
	s := tm.WaitFor("All 4")
	tm.SnapshotPNG("panel-light")
	x, y := find(t, s, "Grammar 2")
	tm.Click(x+1, y)
	tm.WaitForFunc("only grammar rows", func(s *rig.Screen) bool {
		return strings.Contains(s.Text(), "Repeated word") && !strings.Contains(s.Text(), "Not in the dictionary")
	})
	tm.ClickText("Use “a” before a consonant sound")
	waitStatus(tm, "Ln 6, Col 11")
	waitStatus(tm, "2 selected")
	tm.Type("a")
	tm.WaitFor("This is a test.")
	tm.WaitFor("Grammar 1")
	x, y = find(t, tm.Screen(), "All 3")
	tm.Click(x+1, y)
	tm.WaitFor("3  teh")
	palette(tm, "Problems Panel")
	tm.WaitGone("All 3")
	waitFile(t, tm, configFile(tm), "bottom_panel")
}

func TestProblemsPanelInATinyTerminalAndResize(t *testing.T) {
	t.Parallel()
	tm := mixed(t, session{cols: 60, rows: 16, env: []string{"MDO_ICONS=ascii"}})
	tm.Press("alt+p")
	s := tm.WaitFor("All 4")
	tm.SnapshotPNG("tiny")
	find(t, s, "Grammar 2")
	find(t, s, "3  teh")
	tm.Resize(110, 30)
	s = tm.WaitFor("Enter jump")
	tm.SnapshotPNG("resized")
	find(t, s, "Repeated word \"is\" > is")
	tm.Resize(60, 16)
	tm.WaitFor("All 4")
	tm.Press("enter")
	waitStatus(tm, "Ln 3, Col 6")
}

func TestSpellLargeDocumentStaysResponsive(t *testing.T) {
	t.Parallel()
	var b strings.Builder
	b.WriteString("# Large\n\n")
	for i := 0; i < 50000; i++ {
		if i%1000 == 500 {
			fmt.Fprintf(&b, "Line %d has a tpyo in it.\n", i)
			continue
		}
		fmt.Fprintf(&b, "Line %d is perfectly ordinary prose about nothing much.\n", i)
	}
	tm := session{files: map[string]string{"Large.md": b.String()}, open: "Large.md"}.start(t)
	tm.WaitFor("# Large")
	waitStatus(tm, "Spelling: 50")

	started := time.Now()
	tm.Press("ctrl+end")
	tm.WaitFor("Line 49999 is")
	tm.Type("A freash wrod ")
	waitSquiggle(tm, "freash", 6, darkTheme)
	waitSquiggle(tm, "wrod", 4, darkTheme)
	tm.Press("ctrl+home")
	tm.WaitFor("# Large")
	tm.Press("f7")
	waitStatus(tm, "Ln 503, Col 20")
	tm.Press("shift+f7")
	waitStatus(tm, "Ln 50003, Col 14")
	if elapsed := time.Since(started); elapsed > 4*time.Second {
		t.Fatalf("editing and navigating a 50k-line document took %v", elapsed)
	}
	waitStatus(tm, "Spelling: 52")
	tm.Press("alt+p")
	tm.WaitFor("All 52")
	tm.Press("end", "enter")
	waitStatus(tm, "Ln 50003, Col 14")
	tm.Press("ctrl+home")
	tm.Type("zzq ")
	tm.WaitFor("All 53")
}
