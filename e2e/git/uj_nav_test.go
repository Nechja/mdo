package git_test

import (
	"strings"
	"testing"

	"mdoffice/e2e/harness"
	"mdoffice/e2e/rig"
)

func TestUJAltLeftReturnsFromShowThisCommit(t *testing.T) {
	t.Parallel()
	s := reviewRepo(t)
	tm := s.open("a.go", harness.Launch{})
	waitStatus(tm, "feature")
	gotoLine(tm, "10")
	runPalette(tm, "Git: Show This Commit")
	tm.WaitFor("+   return 2")
	tm.Press("alt+left")
	tm.WaitForFunc("back in a.go at line 10", func(sc *rig.Screen) bool {
		return !sc.Contains("+   return 2") && strings.Contains(statusLine(sc), "Ln 10,")
	})
}

func dividerX(sc *rig.Screen) int {
	x, _, _ := sc.Find("│   1 ")
	return x
}

func TestUJWidenSideBarFromThePaletteAndRememberIt(t *testing.T) {
	t.Parallel()
	s := reviewRepo(t)
	home := t.TempDir()
	tm := s.open("a.go", harness.Launch{Home: home})
	waitStatus(tm, "feature")
	before := dividerX(tm.WaitFor("│   1 "))
	runPalette(tm, "View: Widen Side Bar")
	sc := tm.WaitForFunc("a wider side bar", func(sc *rig.Screen) bool { return dividerX(sc) > before })
	wide := dividerX(sc)
	harness.Quit(t, tm)
	tm = s.open("a.go", harness.Launch{Home: home})
	tm.WaitForFunc("the width remembered", func(sc *rig.Screen) bool { return dividerX(sc) == wide })
	runPalette(tm, "View: Narrow Side Bar")
	tm.WaitForFunc("narrower again", func(sc *rig.Screen) bool { return dividerX(sc) == before })
}

func TestUJMergeMessageShowsItsStart(t *testing.T) {
	t.Parallel()
	s := newRepo(t, map[string]string{"a.md": "top\nshared\nend\n"})
	s.git("switch", "-qc", "feature/a-rather-long-branch-name-for-review")
	s.write("a.md", "top\ntheirs\nend\n")
	s.git("commit", "-qam", "theirs")
	s.git("switch", "-q", "main")
	s.write("a.md", "top\nmine\nend\n")
	s.git("commit", "-qam", "mine")
	if _, err := s.gitTry("merge", "-q", "feature/a-rather-long-branch-name-for-review"); err == nil {
		t.Fatal("merge did not conflict")
	}
	tm := s.open("a.md", harness.Launch{})
	waitStatus(tm, "1 conflict")
	runPalette(tm, "Git: Show Source Control")
	tm.WaitFor("Merge in progress")
	tm.WaitFor("Merge branch 'feat")
}

func TestUJBranchComparisonOpensInTheEditor(t *testing.T) {
	t.Parallel()
	s := reviewRepo(t)
	tm := s.open("a.go", harness.Launch{})
	waitStatus(tm, "feature")
	runPalette(tm, "Git: Compare with Branch")
	tm.WaitFor("Base branch")
	tm.Press("enter")
	tm.WaitFor("Compare: main → feature")
	runPalette(tm, "Git: Open Comparison in Editor")
	sc := tm.WaitFor("+   return 2")
	if !strings.Contains(sc.Line(1), "main → feature") {
		t.Fatalf("no comparison tab:\n%s", sc.Text())
	}
	tm.Press("alt+m")
	sc = tm.WaitFor("Go to File or Hunk")
	for _, want := range []string{"a.go", "b.md", "gone.txt", "old.md → new.md"} {
		if !sc.Contains(want) {
			t.Fatalf("outline lacks %q:\n%s", want, sc.Text())
		}
	}
}

func TestUJFileHistoryAndPreviousVersionPointAtEachOther(t *testing.T) {
	t.Parallel()
	s := newRepo(t, map[string]string{"a.md": "# one\n"})
	s.write("a.md", "# two\n")
	s.git("commit", "-qam", "Second")
	tm := s.open("a.md", harness.Launch{})
	waitStatus(tm, "main")
	runPalette(tm, "Git: File History")
	tm.WaitFor("Second")
	sc := tm.WaitFor("Also saved versions")
	if !sc.Contains("Compare with Previous Version…") {
		t.Fatalf("history lacks the link:\n%s", sc.Text())
	}
	tm.ClickText("Also saved versions")
	tm.Press("enter")
	tm.WaitFor("Compare a.md with")
	tm.WaitFor("Just the commits")
	tm.WaitFor("Initial notes")
	tm.ClickText("Just the commits")
	tm.Press("enter")
	tm.WaitFor("History of a.md")
}
