package git_test

import (
	"strings"
	"testing"

	"mdoffice/e2e/harness"
)

func TestUJPatchOutlineListsEachFileOnce(t *testing.T) {
	t.Parallel()
	s := reviewRepo(t)
	tm := s.open("a.go", harness.Launch{Rows: 50})
	waitStatus(tm, "feature")
	runPalette(tm, "Git: Repository History")
	tm.WaitFor("Alt+C copies")
	tm.Type("Review me")
	tm.Press("enter")
	tm.WaitFor("+   return 2")
	tm.Press("alt+m")
	sc := tm.WaitFor("Go to File or Hunk")
	rows := 0
	for _, line := range sc.Lines() {
		if strings.Contains(line, "gone.txt") && !strings.Contains(line, "diff --git") && !strings.Contains(line, "--- a/") {
			rows++
		}
	}
	if rows != 1 {
		t.Fatalf("gone.txt listed %d times:\n%s", rows, sc.Text())
	}
}
