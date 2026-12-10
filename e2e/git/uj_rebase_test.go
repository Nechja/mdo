package git_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"mdoffice/e2e/harness"
	"mdoffice/e2e/rig"
)

func rebasing(t *testing.T) *sandbox {
	s := newRepo(t, map[string]string{"a.md": "top\nshared\nend\n"})
	s.git("switch", "-qc", "topic")
	s.write("a.md", "top\ntheirs\nend\n")
	s.git("commit", "-qam", "theirs")
	s.git("switch", "-q", "main")
	s.write("a.md", "top\nmine\nend\n")
	s.git("commit", "-qam", "mine")
	s.git("switch", "-q", "topic")
	if _, err := s.gitTry("rebase", "-q", "main"); err == nil {
		t.Fatal("rebase did not conflict")
	}
	return s
}

func rebaseDone(s *sandbox) bool {
	_, merge := os.Stat(filepath.Join(s.dir, ".git", "rebase-merge"))
	_, apply := os.Stat(filepath.Join(s.dir, ".git", "rebase-apply"))
	return os.IsNotExist(merge) && os.IsNotExist(apply)
}

func openRebase(t *testing.T, s *sandbox) *rig.Term {
	tm := s.open("a.md", harness.Launch{Cols: 140, Rows: 32})
	tm.WaitFor("Keep Yours · Use Theirs · Keep Both")
	tm.Press("ctrl+alt+g")
	sc := tm.WaitFor("Continue · Skip · Abort")
	if !sc.Contains("Rebase in progress") || !strings.Contains(statusLine(sc), "Rebasing topic 1/1 · 1 conflict") {
		t.Fatalf("no rebase row:\n%s", sc.Text())
	}
	return tm
}

func TestUJRebaseInProgressContinuesOnceResolved(t *testing.T) {
	t.Parallel()
	s := rebasing(t)
	tm := openRebase(t, s)
	sc := tm.Screen()
	x, y, _ := sc.Find("Keep Yours")
	tm.Click(x+2, y)
	tm.WaitGone("<<<<<<<")
	tm.Press("ctrl+s")
	tm.WaitFor("Staged Changes")
	tm.ClickText("Continue")
	waitGit(t, "the rebase finished", func() bool {
		return rebaseDone(s) && strings.TrimSpace(s.git("log", "--format=%s", "-2")) == "theirs\nmine"
	}, tm)
	tm.WaitGone("Rebase in progress")
	if got := s.read("a.md"); got != "top\ntheirs\nend\n" {
		t.Fatalf("rebased file %q", got)
	}
}

func TestUJRebaseInProgressCanBeAborted(t *testing.T) {
	t.Parallel()
	s := rebasing(t)
	tm := openRebase(t, s)
	sc := tm.Screen()
	x, y, _ := sc.Find("Continue · Skip · Abort")
	tm.Click(x+len("Continue · Skip · ")+1, y)
	tm.WaitFor("Stop the rebase")
	pressButton(tm, "Abort Rebase", "Stop the rebase")
	waitGit(t, "the rebase aborted", func() bool {
		return rebaseDone(s) && strings.TrimSpace(s.git("log", "--format=%s", "-1")) == "theirs"
	}, tm)
	tm.WaitGone("Rebase in progress")
	tm.WaitFor("theirs")
}
