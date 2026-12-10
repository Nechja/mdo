package git_test

import (
	"strings"
	"testing"

	"mdoffice/e2e/harness"
	"mdoffice/e2e/rig"
)

func TestUJReviewKeepsOneLayoutOnEveryFile(t *testing.T) {
	t.Parallel()
	s := reviewRepo(t)
	tm := s.open("a.go", harness.Launch{Cols: 220})
	waitStatus(tm, "feature")
	runPalette(tm, "Git: Compare with Branch…")
	tm.WaitFor("Base branch")
	tm.Press("enter")
	tm.WaitFor("Compare: main → feature")
	tm.Press("enter")
	layout := ""
	for _, name := range []string{"a.go", "b.md", "gone.txt", "new.md"} {
		sc := tm.WaitForFunc(name+" header", func(sc *rig.Screen) bool {
			return strings.Contains(sc.Line(2), name+" · main → feature") && strings.Contains(sc.Line(2), " · t ")
		})
		header := sc.Line(2)
		mode := "t inline"
		if strings.Contains(header, "t side by side") {
			mode = "t side by side"
		} else if !strings.Contains(header, "t inline") {
			t.Fatalf("%s header names no layout key:\n%s", name, header)
		}
		if layout == "" {
			layout = mode
		} else if mode != layout {
			t.Errorf("%s shows %q, the review began with %q:\n%s", name, mode, layout, header)
		}
		tm.Press("]")
	}
}

func TestUJReviewHintsAllShowAtOneHundredTwentyColumns(t *testing.T) {
	t.Parallel()
	s := reviewRepo(t)
	tm := s.open("a.go", harness.Launch{Cols: 120})
	waitStatus(tm, "feature")
	runPalette(tm, "Git: Compare with Branch…")
	tm.WaitFor("Base branch")
	tm.Press("enter")
	tm.WaitFor("Compare: main → feature")
	tm.Press("enter")
	sc := tm.WaitForFunc("a.go review header", func(sc *rig.Screen) bool {
		return strings.Contains(sc.Line(2), "a.go · main → feature")
	})
	headerHas(t, sc, "n/p next/prev", "]/[ next/prev file", "t side by side", "y copy location", "o open as tab", "Esc close")
}

func TestUJWorkingChangesHintsAllShowAtOneHundredTwentyColumns(t *testing.T) {
	t.Parallel()
	s := reviewRepo(t)
	s.write("b.md", "# B\n\nnew note, edited\n")
	tm := s.open("b.md", harness.Launch{Cols: 120})
	waitStatus(tm, "feature ●")
	runPalette(tm, "Git: Open Changes")
	sc := tm.WaitForFunc("b.md changes header", func(sc *rig.Screen) bool {
		return strings.Contains(sc.Line(2), "b.md") && strings.Contains(sc.Line(2)+sc.Line(3), "Esc close")
	})
	headerHas(t, sc, "n/p next/prev", "b take back", "a keep both", "r restore all", "y copy location", "o open as tab", "Esc close")
}

func headerHas(t *testing.T, sc *rig.Screen, hints ...string) {
	t.Helper()
	header := sc.Line(2) + "\n" + sc.Line(3)
	for _, want := range hints {
		if !strings.Contains(header, want) {
			t.Errorf("the header at 120 columns lacks %q:\n%s", want, header)
		}
	}
}
