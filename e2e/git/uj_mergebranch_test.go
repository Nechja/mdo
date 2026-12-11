package git_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"mdoffice/e2e/harness"
	"mdoffice/e2e/rig"
)

func divergedBranches(t *testing.T, conflict bool) *sandbox {
	t.Helper()
	s := newRepo(t, map[string]string{"a.md": "top\nshared\nend\n"})
	s.git("switch", "-qc", "topic")
	if conflict {
		s.write("a.md", "top\ntheirs\nend\n")
	} else {
		s.write("b.md", "from topic\n")
		s.git("add", "-A")
	}
	s.git("commit", "-qam", "topic work")
	s.git("switch", "-q", "main")
	s.write("a.md", "top\nmine\nend\n")
	s.git("commit", "-qam", "main work")
	return s
}

func TestUJMergeBranchIntoCurrentFromTheGitMenu(t *testing.T) {
	t.Parallel()
	s := divergedBranches(t, false)
	tm := s.open("a.md", harness.Launch{})
	waitStatus(tm, "main")
	openGitSubmenu(t, tm, "Branches")
	tm.WaitFor("Merge Branch Into Current…")
	tm.ClickText("Merge Branch Into Current…")
	sc := tm.WaitFor("Merge Into main")
	if !sc.Contains("topic") {
		t.Fatalf("picker lacks topic:\n%s", sc.Text())
	}
	tm.Type("topic")
	tm.Press("enter")
	tm.WaitFor("Merge topic into main?")
	tm.Press("enter")
	waitGit(t, "topic merged", func() bool { b, _ := os.ReadFile(filepath.Join(s.dir, "b.md")); return string(b) == "from topic\n" }, tm)
	tm.WaitFor("Merged topic into main")
	if got := s.git("log", "-1", "--format=%s"); !strings.Contains(got, "Merge branch 'topic'") {
		t.Fatalf("head = %q", got)
	}
}

func TestUJMergeBranchStopsAtConflictsAndCanBeAborted(t *testing.T) {
	t.Parallel()
	s := divergedBranches(t, true)
	tm := s.open("a.md", harness.Launch{})
	waitStatus(tm, "main")
	runPalette(tm, "Git: Merge Branch Into Current…")
	tm.WaitFor("Merge Into main")
	tm.Type("topic")
	tm.Press("enter")
	tm.WaitFor("Merge topic into main?")
	tm.Press("enter")
	waitStatus(tm, "1 conflict")
	tm.WaitFor("Keep Yours · Use Theirs · Keep Both")
	tm.WaitFor("conflict")
	runPalette(tm, "Git: Abort Merge")
	tm.WaitFor("put every file back")
	pressButton(tm, "Abort Merge", "put every file back")
	waitGit(t, "the merge aborted", func() bool { return !mergeHead(s) && s.read("a.md") == "top\nmine\nend\n" }, tm)
	tm.WaitForFunc("the merge over", func(sc *rig.Screen) bool { return !strings.Contains(statusLine(sc), "conflict") })
}

func TestUJMergeBranchIsFoundByEverydayWords(t *testing.T) {
	t.Parallel()
	s := divergedBranches(t, false)
	tm := s.open("a.md", harness.Launch{})
	waitStatus(tm, "main")
	tm.Press("f1")
	tm.WaitFor("Type a command")
	tm.Type("merge branch")
	tm.WaitFor("Git: Merge Branch Into Current…")
}
