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
