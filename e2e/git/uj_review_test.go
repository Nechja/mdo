package git_test

import (
	"strings"
	"testing"

	"mdoffice/e2e/harness"
	"mdoffice/e2e/rig"
)

const reviewGo = "package main\n\nimport \"fmt\"\n\nfunc main() {\n\tfmt.Println(\"one\")\n}\n\nfunc helper() int {\n\treturn 1\n}\n"

func reviewRepo(t *testing.T) *sandbox {
	t.Helper()
	s := newRepo(t, map[string]string{"a.go": reviewGo, "old.md": "# Old\n\nkeep this text\nand this\n", "gone.txt": "bye\n"})
	s.git("switch", "-q", "-c", "feature")
	s.write("a.go", strings.Replace(reviewGo, "return 1", "return 2", 1))
	s.write("b.md", "# B\n\nnew note\n")
	s.git("mv", "old.md", "new.md")
	s.git("rm", "-q", "gone.txt")
	s.git("add", "-A")
	s.git("commit", "-qm", "Review me")
	return s
}

func TestUJCompareWithBranchListsTheBranchChangesAndSteps(t *testing.T) {
	t.Parallel()
	s := reviewRepo(t)
	before := s.git("status", "--porcelain")
	tm := s.open("a.go", harness.Launch{})
	waitStatus(tm, "feature")
	tm.Press("f1")
	tm.WaitFor("Type a command")
	tm.Type("review")
	tm.WaitFor("Compare with Branch")
	tm.Press("enter")
	tm.WaitFor("Base branch")
	tm.Press("enter")
	sc := tm.WaitFor("Compare: main → feature")
	for _, want := range []string{"a.go", "b.md", "gone.txt", "new.md"} {
		if !sc.Contains(want) {
			t.Fatalf("compare list lacks %q:\n%s", want, sc.Text())
		}
	}
	tm.Press("s")
	tm.Press("d")
	if got := s.git("status", "--porcelain"); got != before {
		t.Fatalf("stage/discard keys acted on a compare row: %q", got)
	}
	tm.Press("enter")
	sc = tm.WaitFor("a.go · main → feature")
	for _, want := range []string{"change 1 of 1", "]/[ next/prev file", "return 2", "return 1"} {
		if !sc.Contains(want) {
			t.Fatalf("overlay lacks %q:\n%s", want, sc.Text())
		}
	}
	tm.Press("]")
	tm.WaitFor("b.md · main → feature")
	tm.Press("[")
	tm.WaitFor("a.go · main → feature")
	tm.Press("[")
	tm.WaitFor("new.md · main → feature")
	tm.Press("]")
	tm.WaitFor("End of review · ] starts over")
	tm.Press("]")
	tm.WaitFor("a.go · main → feature")
	tm.Press("g")
	tm.WaitGone("a.go · main → feature")
	tm.WaitForFunc("a.go open at the changed line", func(sc *rig.Screen) bool {
		return strings.Contains(statusLine(sc), "Ln 10,")
	})
	runPalette(tm, "Git: Close Branch Comparison")
	tm.WaitGone("Compare: main → feature")
}

func TestUJCommitPatchHasAFileOutlineAndJumpsToTheSource(t *testing.T) {
	t.Parallel()
	s := reviewRepo(t)
	tm := s.open("a.go", harness.Launch{})
	waitStatus(tm, "feature")
	runPalette(tm, "Git: Repository History")
	tm.WaitFor("Alt+C copies")
	tm.Type("Review me")
	tm.Press("enter")
	sc := tm.WaitFor("+   return 2")
	if strings.Contains(statusLine(sc), "Slide") {
		t.Fatalf("a patch is not a slide deck: %q", statusLine(sc))
	}
	tm.Press("alt+m")
	sc = tm.WaitFor("@@ -7 +7 @@ func main() {")
	for _, want := range []string{"Go to File or Hunk", "a.go", "old.md → new.md", "gone.txt"} {
		if !sc.Contains(want) {
			t.Fatalf("outline lacks %q:\n%s", want, sc.Text())
		}
	}
	if sc.Contains("# Old") {
		t.Fatalf("outline lists markdown headings from context lines:\n%s", sc.Text())
	}
	tm.Press("esc")
	tm.WaitGone("Go to File or Hunk")
	x, y, _ := tm.Screen().Find("+   return 2")
	tm.Click(x+3, y)
	tm.Press("f12")
	tm.WaitForFunc("a.go opened at the added line", func(sc *rig.Screen) bool {
		return strings.Contains(statusLine(sc), "Ln 10,") && !sc.Contains("Save As")
	})
}

func TestUJPatchLinesKeepSyntaxColoursAndEnterOpensTheFile(t *testing.T) {
	t.Parallel()
	s := reviewRepo(t)
	tm := s.open("b.md", harness.Launch{})
	waitStatus(tm, "feature")
	runPalette(tm, "Git: Repository History")
	tm.WaitFor("Alt+C copies")
	tm.Type("Review me")
	tm.Press("enter")
	sc := tm.WaitFor("+   return 2")
	x, y, _ := sc.Find("+   return 2")
	word, num := sc.Cell(x+5, y), sc.Cell(x+12, y)
	if word.Fg == num.Fg {
		t.Fatalf("the keyword and the number share one colour on an added line")
	}
	gotoLine(tm, "1")
	tm.Click(x+3, y)
	tm.Press("enter")
	tm.WaitForFunc("a.go opened from the patch", func(sc *rig.Screen) bool {
		return strings.Contains(statusLine(sc), "Ln 10,") && strings.Contains(sc.Line(1), "a.go")
	})
}

func TestUJBlameShowsThisCommit(t *testing.T) {
	t.Parallel()
	s := reviewRepo(t)
	tm := s.open("a.go", harness.Launch{})
	waitStatus(tm, "feature")
	gotoLine(tm, "10")
	runPalette(tm, "Git: Show This Commit")
	tm.WaitFor("Review me")
	sc := tm.WaitForFunc("the shared diff view opened at a.go", func(sc *rig.Screen) bool {
		return sc.Contains("return 2") && sc.Contains("file 1 of 4") && sc.Contains("Ada Tester")
	})
	if sc.Contains("diff --git") {
		t.Fatalf("raw git show text:\n%s", sc.Text())
	}
	tm.Press("]")
	tm.WaitFor("file 2 of 4")
}

func TestUJCopyPathLineAndCodeContextMenu(t *testing.T) {
	t.Parallel()
	s := reviewRepo(t)
	tm := s.open("a.go", harness.Launch{})
	waitStatus(tm, "feature")
	gotoLine(tm, "6")
	runPalette(tm, "Copy Path:Line")
	tm.WaitFor("Copied a.go:6")
	x, y, _ := tm.Screen().Find("fmt.Println")
	tm.RightClick(x+1, y)
	sc := tm.WaitFor("Copy Path:Line")
	for _, want := range []string{"Go to Definition", "Peek Definition", "Find All References", "Toggle Blame"} {
		if !sc.Contains(want) {
			t.Fatalf("code menu lacks %q:\n%s", want, sc.Text())
		}
	}
}

func TestUJPaletteFindsDiffCommandsByEverydayWords(t *testing.T) {
	t.Parallel()
	s := reviewRepo(t)
	tm := s.open("a.go", harness.Launch{})
	waitStatus(tm, "feature")
	for _, word := range []string{"diff", "compare", "changes"} {
		tm.Press("f1")
		tm.WaitFor("Type a command")
		tm.Type(word)
		tm.WaitForFunc(word+" to find the diff commands", func(sc *rig.Screen) bool {
			return sc.Contains("Open Changes") && sc.Contains("Peek Change") && sc.Contains("Compare with Branch")
		})
		tm.Press("esc")
		tm.WaitGone("Type a command")
	}
}
