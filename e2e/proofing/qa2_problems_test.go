package proofing

import (
	"strings"
	"testing"

	"mdoffice/e2e/rig"
)

const qa2NestedNote = "# Model\n\nShe dont like apples.\nA teh here.\nWe could of won.\n"

func TestQA2F7VisitsASpellingErrorInsideAGrammarIssueBothWays(t *testing.T) {
	t.Parallel()
	for _, s := range []session{
		{},
		{cols: 60, rows: 16, theme: "paper", keyboard: rig.KeyboardKitty},
	} {
		f := newFakeModelServer(t, testModel)
		s.files = map[string]string{"Model.md": qa2NestedNote}
		s.open = "Model.md"
		s.config = modelConfig(f.base(), testModel)
		tm := s.start(t)
		tm.WaitFor("# Model")
		tm.Press("f6")
		waitGrammar(tm, "could of won", 8, themeOr(s.theme))
		waitSquiggle(tm, "teh", 3, themeOr(s.theme))
		forward := []string{"Ln 3, Col 9", "Ln 3, Col 9", "Ln 4, Col 6", "Ln 5, Col 12", "Ln 3, Col 9"}
		for i, position := range forward {
			tm.Press("f7")
			status := []string{"Problem 1 of 4", "Problem 2 of 4", "Problem 3 of 4", "Problem 4 of 4", "Problem 1 of 4 (wrapped to the first)"}[i]
			waitStatus(tm, status)
			waitStatus(tm, position)
		}
		waitStatus(tm, "8 selected")
		for _, status := range []string{"Problem 4 of 4 (wrapped to the last)", "Problem 3 of 4", "Problem 2 of 4", "Problem 1 of 4"} {
			tm.Press("shift+f7")
			waitStatus(tm, status)
		}
		tm.Close()
	}
}

func qa2EnterJumpsTo(t testing.TB, tm *rig.Term, position string) {
	t.Helper()
	tm.Press("alt+p")
	tm.WaitGone("Spelling 2")
	tm.Press("alt+p")
	tm.WaitFor("Grammar ")
	tm.Press("enter")
	waitStatus(tm, position)
}

func TestQA2ProblemsPanelSelectionStaysOnItsProblemWhileIssuesChange(t *testing.T) {
	t.Parallel()
	for _, s := range []session{{}, {cols: 60, rows: 16, theme: "lesbian-light", keyboard: rig.KeyboardKitty}} {
		tm := mixed(t, s)
		tm.Press("alt+p")
		tm.WaitFor("All 4")
		tm.Press("down", "down", "enter")
		waitStatus(tm, "Ln 5, Col 9")

		tm.Press("ctrl+home", "end")
		tm.Type(" zzqx.")
		tm.WaitFor("All 5")
		qa2EnterJumpsTo(t, tm, "Ln 5, Col 9")

		tm.Press("ctrl+home", "end", "backspace", "backspace", "backspace", "backspace", "backspace", "backspace")
		tm.WaitFor("All 4")
		qa2EnterJumpsTo(t, tm, "Ln 5, Col 9")

		tm.Press("ctrl+end")
		tm.Type("Last qqzx.")
		tm.WaitFor("All 5")
		qa2EnterJumpsTo(t, tm, "Ln 5, Col 9")

		tm.Press("ctrl+home")
		tm.Press("enter")
		tm.WaitFor("All 5")
		qa2EnterJumpsTo(t, tm, "Ln 6, Col 9")

		tm.Press("alt+p")
		tm.WaitGone("Spelling 2")
		tm.Press("alt+p")
		tm.WaitFor("Grammar ")
		tm.Type("f")
		tm.WaitFor("And word there.")
		tm.WaitFor("All 4")
		tm.Press("enter")
		waitStatus(tm, "Ln 7, Col 11")
		tm.Close()
	}
}

func TestQA2ProblemsFilterChipsByMouseAtTheirEdges(t *testing.T) {
	t.Parallel()
	tm := mixed(t, session{cols: 60, rows: 16, theme: "paper", keyboard: rig.KeyboardKitty})
	tm.Press("alt+p")
	s := tm.WaitFor("All 4")
	x, y := find(t, s, "Grammar 2")
	tm.Click(x+len("Grammar 2"), y)
	tm.WaitForFunc("only grammar rows", func(s *rig.Screen) bool {
		return strings.Contains(s.Text(), "Repeated word") && !strings.Contains(s.Text(), "Not in the dictionary")
	})
	sx, sy := find(t, tm.Screen(), "Spelling 2")
	tm.Click(sx-2, sy)
	tm.WaitStable(settle)
	tm.ExpectNoText("Not in the dictionary")
	tm.Click(sx-1, sy)
	tm.WaitForFunc("only spelling rows", func(s *rig.Screen) bool {
		return !strings.Contains(s.Text(), "Repeated word") && strings.Contains(s.Text(), "Not in the dictionary")
	})
	ax, ay := find(t, tm.Screen(), "All 4")
	tm.Click(ax+len("All 4"), ay)
	tm.WaitFor("Repeated word")
	tm.WaitFor("Not in the dictionary")
	tm.Close()
}
