package git_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"mdoffice/e2e/harness"
	"mdoffice/e2e/rig"
)

func TestUJStatusBarCountsConflictsInWords(t *testing.T) {
	t.Parallel()
	s := conflicted(t)
	tm := s.open("a.md", harness.Launch{})
	sc := waitStatus(tm, "1 conflict")
	if strings.Contains(statusLine(sc), "▲") {
		t.Fatalf("conflicts still read like ahead: %q", statusLine(sc))
	}
}

func TestUJClickingAConflictMarkerMovesTheCaret(t *testing.T) {
	t.Parallel()
	s := conflicted(t)
	tm := s.open("a.md", harness.Launch{})
	sc := tm.WaitFor("Accept Current · Accept Incoming · Accept Both")
	x, y, _ := sc.Find("=======")
	tm.Click(x+2, y)
	tm.WaitFor("Resolve Conflict")
	tm.Press("esc")
	tm.WaitGone("Resolve Conflict")
	waitStatus(tm, "Ln 4,")
}

func TestUJAcceptActsOnTheConflictAfterTheCaret(t *testing.T) {
	t.Parallel()
	s := conflicted(t)
	tm := s.open("a.md", harness.Launch{})
	tm.WaitFor("Accept Current · Accept Incoming · Accept Both")
	waitStatus(tm, "Ln 1,")
	runPalette(tm, "Git: Accept Incoming Change")
	tm.WaitGone("<<<<<<<")
	tm.Press("ctrl+s")
	waitGit(t, "incoming kept", func() bool { return s.read("a.md") == "top\ntheirs\nend\n" }, tm)
}

func mergeHead(s *sandbox) bool {
	_, err := os.Stat(filepath.Join(s.dir, ".git", "MERGE_HEAD"))
	return err == nil
}

func TestUJAbortMergeFromThePalette(t *testing.T) {
	t.Parallel()
	s := conflicted(t)
	tm := s.open("a.md", harness.Launch{})
	waitStatus(tm, "1 conflict")
	tm.Press("f1")
	tm.WaitFor("Type a command")
	tm.Type("merge")
	tm.WaitForFunc("merge commands listed", func(sc *rig.Screen) bool {
		return sc.Contains("Git: Abort Merge") && sc.Contains("Git: Commit Merge")
	})
	tm.Press("esc")
	tm.WaitGone("Type a command")
	runPalette(tm, "Git: Abort Merge")
	tm.WaitFor("put every file back")
	tm.Press("enter")
	waitGit(t, "the merge aborted", func() bool { return !mergeHead(s) && s.read("a.md") == "top\nmine\nend\n" }, tm)
	tm.WaitForFunc("the merge over", func(sc *rig.Screen) bool { return !strings.Contains(statusLine(sc), "conflict") })
	tm.WaitFor("Merge aborted")
	tm.Press("f1")
	tm.WaitFor("Type a command")
	tm.Type("abort merge")
	tm.ExpectNoText("Git: Abort Merge")
}

func TestUJCommitMergeFromThePalette(t *testing.T) {
	t.Parallel()
	s := conflicted(t)
	tm := s.open("a.md", harness.Launch{})
	tm.WaitFor("Accept Current · Accept Incoming · Accept Both")
	runPalette(tm, "Git: Accept Both Changes")
	tm.WaitGone("<<<<<<<")
	tm.Press("ctrl+s")
	runPalette(tm, "Git: Mark Resolved")
	tm.WaitFor("All conflicts resolved")
	runPalette(tm, "Git: Commit Merge")
	waitGit(t, "the merge committed", func() bool { return !mergeHead(s) }, tm)
	if got := s.git("log", "-1", "--format=%s"); !strings.Contains(got, "Merge branch 'topic'") {
		t.Fatalf("merge commit message %q", got)
	}
}
