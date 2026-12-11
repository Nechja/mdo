package git_test

import (
	"testing"

	"mdoffice/e2e/harness"
)

func TestUJCommitBoxHidesWhileABranchComparisonIsOpen(t *testing.T) {
	t.Parallel()
	s := reviewRepo(t)
	tm := s.open("a.go", harness.Launch{})
	waitStatus(tm, "feature")
	tm.Press("ctrl+alt+g")
	tm.WaitFor("Message (enter to commit)")
	runPalette(tm, "Git: Compare with Branch…")
	tm.WaitFor("Base branch")
	tm.Press("enter")
	tm.WaitFor("Compare: main → feature")
	tm.WaitGone("Message (enter to commit)")
	tm.ExpectNoText("Amend")
	runPalette(tm, "Git: Close Branch Comparison")
	tm.WaitGone("Compare: main → feature")
	tm.WaitFor("Message (enter to commit)")
}

func TestUJCommitDuringABranchComparisonAsksForTheMessage(t *testing.T) {
	t.Parallel()
	s := reviewRepo(t)
	s.write("a.go", reviewGo+"\n")
	tm := s.open("a.go", harness.Launch{})
	waitStatus(tm, "feature")
	tm.Press("ctrl+alt+g")
	tm.WaitFor("Message (enter to commit)")
	tm.Type("hidden words")
	runPalette(tm, "Git: Compare with Branch…")
	tm.WaitFor("Base branch")
	tm.Press("enter")
	tm.WaitFor("Compare: main → feature")
	head := s.git("rev-parse", "HEAD")
	runPalette(tm, "Git: Commit…")
	tm.WaitFor("Nothing Staged")
	pressButton(tm, "Commit All…", "Nothing Staged")
	tm.WaitFor("hidden words")
	tm.Press("esc")
	tm.WaitGone("hidden words")
	if s.git("rev-parse", "HEAD") != head {
		t.Fatal("committed a message the comparison hid")
	}
}
