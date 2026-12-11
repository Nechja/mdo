package git_test

import (
	"testing"

	"mdoffice/e2e/harness"
	"mdoffice/e2e/rig"
)

func r8gutterMark(s *rig.Screen, line string) string {
	x, y, ok := s.Find(line)
	if !ok {
		return ""
	}
	for gx := x - 1; gx >= 0; gx-- {
		switch c := s.Cell(gx, y).Content; c {
		case "▌", "▔", "+", "|":
			return c
		}
	}
	return ""
}

func TestUJR8NoColorGutterTellsAddedFromModified(t *testing.T) {
	t.Parallel()
	s := newRepo(t, map[string]string{"runbook.md": "# Runbook\n\nrestart nginx\ncheck disk\n"})
	tm := s.open("runbook.md", harness.Launch{Cols: 80, Rows: 24, Env: []string{"NO_COLOR=1"}})
	waitStatus(tm, "main")
	gotoLine(tm, "3")
	tm.Press("end")
	tm.Type(" gracefully")
	tm.Press("ctrl+end")
	tm.Type("rotate logs")
	sc := tm.WaitForFunc("distinct marks", func(sc *rig.Screen) bool {
		return r8gutterMark(sc, "rotate logs") != "" && r8gutterMark(sc, "nginx gracefully") != ""
	})
	added, modified := r8gutterMark(sc, "rotate logs"), r8gutterMark(sc, "nginx gracefully")
	if added == modified {
		t.Fatalf("without colour an added line (%q) must look different from a modified one (%q):\n%s", added, modified, sc.Text())
	}
	if added != "+" {
		t.Fatalf("added lines are marked +, got %q", added)
	}
}
