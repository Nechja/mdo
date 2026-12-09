package office_test

import (
	"strings"
	"testing"

	"mdoffice/e2e/harness"
	"mdoffice/e2e/rig"
)

func gridRows(tm *rig.Term, want string) *rig.Screen { return tm.WaitFor(want + " rows × 4 columns") }

func headerRow(s *rig.Screen) string {
	for y := 0; y < 8; y++ {
		if line := s.Line(y); strings.Contains(line, " A ") && strings.Contains(line, " B ") {
			return line
		}
	}
	return ""
}

func shortcutOf(t testing.TB, s *rig.Screen, item string) string {
	t.Helper()
	x, y := find(t, s, item)
	rest := []rune(s.Line(y))[x+len([]rune(item)):]
	end := strings.IndexRune(string(rest), '│')
	if end < 0 {
		end = len(string(rest))
	}
	return strings.TrimSpace(string(rest)[:end])
}

func closeMenu(tm *rig.Term, marker string) {
	tm.Press("esc")
	tm.WaitGone(marker)
}

func TestSharedKeysGoToTheNoteFinderInWriteAndToTheSheetInTheGrid(t *testing.T) {
	t.Parallel()
	tm := openBudget(t, office{})
	tm.Press("alt+n")
	tm.WaitFor("Jump to a note by name or alias")
	tm.Press("esc")
	tm.WaitGone("Find Anything")
	tm.Press("alt+r")
	tm.WaitFor("Local Graph")
	tm.Press("esc")
	tm.WaitGone("Local Graph")
	tm.Press("ctrl+g")
	tm.WaitFor("Go to Line")
	tm.Press("esc")
	tm.WaitGone("Go to Line")
	tm.Press("ctrl+r")
	tm.WaitFor("Replace   All")
	tm.Press("esc")
	tm.WaitGone("Replace   All")

	goToLine(tm, "7")
	tm.Press("alt+a")
	tm.WaitFor("Cell A2")
	tm.Press("alt+n")
	tm.WaitFor("Name This Sheet")
	tm.ExpectNoText("Find Anything")
	tm.Press("esc")
	tm.WaitGone("Name This Sheet")
	tm.Press("alt+r")
	gridRows(tm, "5")
	tm.ExpectNoText("Local Graph")
	tm.Press("ctrl+z")
	gridRows(tm, "4")
	tm.Press("f3")
	tm.WaitFor("Function Reference")
	tm.Press("esc")
	tm.WaitGone("Function Reference")
	tm.Press("ctrl+g")
	tm.Type("a2")
	tm.Press("enter")
	tm.WaitFor("Cell A2")
	tm.ExpectNoText("Go to Line")
	narrow := headerRow(tm.Screen())
	tm.Press("alt+.")
	tm.WaitForFunc("alt+. to widen the column instead of going forward", func(s *rig.Screen) bool {
		return len(headerRow(s)) > 0 && headerRow(s) != narrow
	})
	tm.Press("alt+,")
	tm.WaitForFunc("alt+, to narrow the column instead of going back", func(s *rig.Screen) bool { return headerRow(s) == narrow })
	tm.Press("right")
	tm.WaitFor("Cell B2")
	tm.Press("ctrl+d")
	tm.Press("ctrl+r")
	tm.WaitFor("Cell B2")
	tm.ExpectNoText("Replace   All")

	tm.Press("ctrl+e")
	tm.WaitGone("Cell B2")
	tm.WaitFor("| Month | Income |")
	tm.Press("alt+n")
	tm.WaitFor("Jump to a note by name or alias")
}

func TestMenusAndPaletteShowTheBindingThatWorksWhereYouAre(t *testing.T) {
	t.Parallel()
	tm := openBudget(t, office{cols: 150, rows: 45})
	s := openMenu(t, tm, "Go", "Go to Line…")
	if got := shortcutOf(t, s, "Go to Line…"); got != "Ctrl+G" {
		t.Fatalf("in Write the Go menu offers Go to Line on Ctrl+G, got %q", got)
	}
	if got := shortcutOf(t, s, "Find Note…"); got != "Alt+N" {
		t.Fatalf("in Write Find Note is on Alt+N, got %q", got)
	}
	closeMenu(tm, "Go to Line…")
	s = openMenu(t, tm, "Edit", "Use Selection for Find")
	if got := shortcutOf(t, s, "Find Next"); got != "F3" {
		t.Fatalf("in Write Find Next is on F3, got %q", got)
	}
	closeMenu(tm, "Use Selection for Find")

	goToLine(tm, "7")
	tm.Press("alt+a")
	tm.WaitFor("Cell A2")
	s = openMenu(t, tm, "Go", "Go to Line…")
	if got := shortcutOf(t, s, "Go to Line…"); got != "" {
		t.Fatalf("in the grid Ctrl+G belongs to Go to Cell, yet Go to Line still shows %q", got)
	}
	if got := shortcutOf(t, s, "Find Note…"); got != "" {
		t.Fatalf("in the grid Alt+N names the sheet, yet Find Note still shows %q", got)
	}
	closeMenu(tm, "Go to Line…")
	s = openMenu(t, tm, "Edit", "Use Selection for Find")
	if got := shortcutOf(t, s, "Find Next"); got != "" {
		t.Fatalf("in the grid F3 opens the function reference, yet Find Next still shows %q", got)
	}
	closeMenu(tm, "Use Selection for Find")
	s = openMenu(t, tm, "Mathlines", "Go to Cell…")
	if got := shortcutOf(t, s, "Go to Cell…"); got != "Ctrl+G" {
		t.Fatalf("the Mathlines menu offers Go to Cell on Ctrl+G, got %q", got)
	}
	closeMenu(tm, "Go to Cell…")

	tm.Press("ctrl+k")
	tm.WaitFor("Command Palette")
	tm.Type("go to line")
	s = tm.WaitFor("Go: Go to Line…")
	if strings.Contains(rowWith(t, s, "Go: Go to Line…"), "Ctrl+G") {
		t.Fatalf("the palette advertises Ctrl+G for Go to Line while the grid owns it:\n%s", s.Text())
	}
	tm.Press("ctrl+a")
	tm.Type("go to cell")
	s = tm.WaitFor("Go to Cell…")
	if !strings.Contains(rowWith(t, s, "Go to Cell…"), "Ctrl+G") {
		t.Fatalf("the palette must show Ctrl+G for Go to Cell in the grid:\n%s", s.Text())
	}
}

func TestSlidesGetTheirOwnKeyNextToTheNoteFinder(t *testing.T) {
	t.Parallel()
	tm := start(t, office{open: "Talk.md", config: noSidebar})
	tm.WaitFor("# Launch")
	tm.Press("alt+shift+n")
	tm.WaitFor("Ln 7, Col")
	tm.Press("ctrl+s")
	tm.WaitFor("Saved Talk.md")
	if got := harness.ReadFile(t, tm.Dir()+"/Talk.md"); strings.Count(got, "\n---\n") != 2 {
		t.Fatalf("Alt+Shift+N adds one slide after the current one:\n%s", got)
	}
	tm.Press("alt+n")
	tm.WaitFor("Jump to a note by name or alias")
}

func TestFormattingKeysStayOutOfTheFindBarAndTheGrid(t *testing.T) {
	t.Parallel()
	tm := openBudget(t, office{})
	tm.Press("ctrl+f")
	tm.Type("jan")
	tm.WaitFor("1 of 1")
	tm.Press("alt+c")
	tm.WaitFor("No results")
	tm.Press("alt+c")
	tm.WaitFor("1 of 1")
	tm.Press("ctrl+b")
	tm.Press("alt+l")
	tm.Press("esc")
	tm.WaitGone("1 of 1")
	tm.ExpectNoText("●")
	tm.Press("alt+c")
	tm.WaitFor("`Jan`")
	tm.Press("ctrl+z")
	tm.WaitGone("`Jan`")
	tm.Press("alt+a")
	tm.WaitFor("Cell A2")
	tm.Press("alt+c")
	tm.WaitFor("4 rows × 5 columns")
	tm.Press("ctrl+z")
	tm.WaitFor("4 rows × 4 columns")
	tm.Press("alt+l")
	tm.Press("ctrl+e")
	s := tm.WaitFor("| Month")
	if s.Contains("[](") || s.Contains("`") {
		t.Fatalf("Write formatting leaked into the sheet:\n%s", s.Text())
	}
}

func TestGlobalCommandsAndChordsWorkFromInsideTheFindBar(t *testing.T) {
	t.Parallel()
	files := vault()
	files["Wide.md"] = "# Wide\n\n" + strings.Repeat("lorem ipsum ", 14) + "TAILWORD\n"
	tm := start(t, office{files: files, open: "Wide.md", config: noSidebar + "[keybindings]\n\"view.toggle-wrap\" = [\"ctrl+j w\"]\n"})
	tm.WaitFor("TAILWORD")
	tm.Press("ctrl+f")
	tm.Type("lorem")
	tm.WaitFor("1 of 14")
	tm.Press("ctrl+j")
	tm.WaitFor("Ctrl+J …")
	tm.Press("w")
	s := tm.WaitGone("TAILWORD")
	if !s.Contains("1 of 14") || strings.Contains(rowWith(t, s, "1 of 14"), "loremw") {
		t.Fatalf("the chord must run from the find bar without typing into it:\n%s", s.Text())
	}
	tm.Press("ctrl+j", "w")
	tm.WaitFor("TAILWORD")
	for _, key := range []string{"ctrl+k", "f1"} {
		tm.Press(key)
		tm.WaitFor("Command Palette")
		tm.Press("esc")
		s = tm.WaitGone("Command Palette")
		if !s.Contains("1 of 14") {
			t.Fatalf("closing the palette opened by %s returns to the find bar:\n%s", key, s.Text())
		}
	}
	tm.Type("x")
	tm.WaitFor("No results")
	tm.Press("backspace")
	tm.WaitFor("1 of 14")
	tm.Press("esc")
	tm.WaitGone("1 of 14")
	tm.Press("end")
	tm.Type("!")
	tm.WaitFor("●")
	tm.Press("ctrl+f")
	tm.WaitFor("of 14")
	tm.Press("ctrl+s")
	s = tm.WaitFor("Saved Wide.md")
	if !s.Contains("of 14") {
		t.Fatalf("saving keeps the find bar open:\n%s", s.Text())
	}
	tm.Press("alt+n")
	tm.WaitFor("Jump to a note by name or alias")
	tm.Press("esc")
	tm.WaitGone("Find Anything")
	tm.Press("ctrl+q")
	if code := tm.WaitExit(); code != 0 {
		t.Fatalf("Ctrl+Q from the find bar quits cleanly, exit code %d", code)
	}
}
