package office_test

import (
	"strings"
	"testing"

	"mdoffice/e2e/harness"
	"mdoffice/e2e/rig"
)

const notes = `# Notes

- first

| Topic | Link |
|-------|------|
| Plan  |      |

end`

func openNotes(t testing.TB) *rig.Term {
	t.Helper()
	files := vault()
	files["Notes.md"] = notes
	tm := start(t, office{files: files, open: "Notes.md", config: noSidebar})
	tm.WaitFor("# Notes")
	return tm
}

func popupOpen(tm *rig.Term) *rig.Screen { return tm.WaitFor("▪ Roadmap") }

func popupClosed(tm *rig.Term) *rig.Screen { return tm.WaitGone("▪ Roadmap") }

func lineReads(tm *rig.Term, line int, want string) *rig.Screen {
	return tm.WaitForFunc("line "+want, func(s *rig.Screen) bool {
		got := strings.TrimSpace(s.Line(line + 1))
		return got == strings.TrimSpace(strings.Join([]string{itoa(line), want}, " "))
	})
}

func itoa(n int) string {
	if n < 10 {
		return string(rune('0' + n))
	}
	return itoa(n/10) + string(rune('0'+n%10))
}

func TestTypingTwoBracketsPairsThemAndOffersNotesAtOnce(t *testing.T) {
	t.Parallel()
	tm := openNotes(t)
	tm.Press("ctrl+end")
	tm.Type("[[")
	popupOpen(tm)
	lineReads(tm, 9, "end[[]]")
	tm.WaitFor("Ln 9, Col 6")
	tm.Type("road")
	tm.WaitGone("▪ Budget")
	tm.Press("enter")
	popupClosed(tm)
	lineReads(tm, 9, "end[[Roadmap]]")
	tm.WaitFor("Ln 9, Col 15")
	tm.Type(" [[bud")
	tm.WaitFor("▪ Budget")
	tm.Press("tab")
	lineReads(tm, 9, "end[[Roadmap]] [[Budget]]")
	tm.Type(" [[Talk]] x")
	lineReads(tm, 9, "end[[Roadmap]] [[Budget]] [[Talk]] x")
	tm.Press("ctrl+s")
	tm.WaitFor("Saved Notes.md")
	if got := harness.ReadFile(t, tm.Dir()+"/Notes.md"); strings.TrimSpace(got[strings.Index(got, "end"):]) != "end[[Roadmap]] [[Budget]] [[Talk]] x" {
		t.Fatalf("accepting a note must not leave extra brackets behind:\n%s", got)
	}
}

func TestEnterAndTabAcceptACompletionBeforeListsAndTablesSeeThem(t *testing.T) {
	t.Parallel()
	tm := openNotes(t)
	goToLine(tm, "3")
	tm.Press("end")
	tm.Type(" [[road")
	tm.WaitFor("▪ Roadmap")
	tm.Press("enter")
	popupClosed(tm)
	lineReads(tm, 3, "- first [[Roadmap]]")
	lineReads(tm, 4, "")
	tm.Press("enter")
	lineReads(tm, 4, "-")
	tm.Type("second [[bud")
	tm.WaitFor("▪ Budget")
	tm.Press("tab")
	tm.WaitGone("▪ Budget")
	lineReads(tm, 4, "- second [[Budget]]")
	tm.Press("tab")
	tm.WaitForFunc("Tab to indent the list item once the popup is gone", func(s *rig.Screen) bool {
		return strings.Contains(s.Line(5), " 4   - second [[Budget]]")
	})

	goToLine(tm, "8")
	tm.Press("end", "left", "left")
	tm.Type("[[tal")
	tm.WaitFor("▪ Launch")
	tm.Press("tab")
	tm.WaitGone("▪ Launch")
	s := tm.WaitFor("[[Talk]]")
	if row := rowWith(t, s, "[[Talk]]"); !strings.Contains(row, "| Plan") || strings.Count(row, "|") != 3 {
		t.Fatalf("Tab must accept the note inside the cell and keep the row whole: %q", row)
	}
	tm.Type(" [[road")
	tm.WaitFor("▪ Roadmap")
	tm.Press("enter")
	popupClosed(tm)
	s = tm.WaitFor("[[Talk]] [[Roadmap]]")
	if row := rowWith(t, s, "[[Talk]] [[Roadmap]]"); !strings.Contains(row, "| Plan") || strings.Count(row, "|") != 3 {
		t.Fatalf("Enter must accept the note inside the cell and keep the row whole: %q", row)
	}
	tm.Press("ctrl+s")
	tm.WaitFor("Saved Notes.md")
	got := harness.ReadFile(t, tm.Dir()+"/Notes.md")
	if strings.Contains(got, "]]]") || strings.Contains(got, "[[[") || !strings.Contains(got, "[[Talk]] [[Roadmap]]") {
		t.Fatalf("brackets were duplicated or lost:\n%s", got)
	}
}

func TestEscapePeelsOneLayerAtATime(t *testing.T) {
	t.Parallel()
	tm := openBudget(t, office{})
	tm.Press("ctrl+f")
	tm.Type("plan")
	tm.WaitFor("1 of 1")
	x, y := find(t, tm.Screen(), "[[Roadmap]]")
	tm.Click(x+4, y)
	tm.Press("ctrl+end")
	tm.Type("[[")
	tm.WaitFor("▪ Roadmap")
	tm.Press("esc")
	s := tm.WaitGone("▪ Roadmap")
	if !s.Contains("1 of 1") {
		t.Fatalf("the first Esc only closes the completion list:\n%s", s.Text())
	}
	tm.Press("backspace", "backspace", "ctrl+home", "down", "down", "end", "left", "left", "left")
	tm.Press("shift+left", "shift+left")
	tm.WaitFor("2 selected")
	tm.Press("alt+k")
	tm.WaitFor("Ship the office.")
	tm.Press("esc")
	s = tm.WaitGone("Ship the office.")
	if !s.Contains("1 of 1") || !s.Contains("2 selected") {
		t.Fatalf("Esc on a hover card leaves the find bar and the selection alone:\n%s", s.Text())
	}
	tm.Press("esc")
	s = tm.WaitGone("1 of 1")
	if !s.Contains("2 selected") {
		t.Fatalf("Esc closes the find bar before it drops the selection:\n%s", s.Text())
	}
	tm.Press("esc")
	tm.WaitGone("2 selected")
}
