package git_test

import (
	"strings"
	"testing"

	"mdoffice/e2e/harness"
)

func TestUJSwitchingBranchAfterSavingDoesNotMergeTheOldBranchBack(t *testing.T) {
	t.Parallel()
	s := newRepo(t, map[string]string{"a.md": "one\ntwo\nthree\n"})
	s.git("switch", "-qc", "topic")
	s.write("a.md", "one\ntwo\nthree topic\n")
	s.git("commit", "-qam", "topic")
	s.git("switch", "-q", "main")
	tm := s.open("a.md", harness.Launch{})
	waitStatus(tm, "main")
	tm.Press("ctrl+home", "end")
	tm.Type(" main")
	tm.Press("ctrl+s")
	waitGit(t, "the edit saved", func() bool { return s.read("a.md") == "one main\ntwo\nthree\n" }, tm)
	s.git("commit", "-qam", "main edit")
	runPalette(tm, "Git: Switch Branch")
	tm.WaitFor("Create new branch")
	tm.Type("topic")
	tm.Press("enter")
	waitStatus(tm, "topic")
	tm.WaitFor("three topic")
	tm.Blur()
	tm.Focus()
	tm.ExpectNoText("Merged a change from outside")
	tm.ExpectNoText("File changed on disk")
	if got := s.git("status", "--porcelain"); got != "" || s.read("a.md") != "one\ntwo\nthree topic\n" {
		t.Fatalf("switching branch left the tree changed: %q\n%s", got, s.read("a.md"))
	}
}

func TestUJDiscardAfterSavingStaysDiscarded(t *testing.T) {
	t.Parallel()
	s := newRepo(t, map[string]string{"a.md": "one\ntwo\n"})
	tm := s.open("a.md", harness.Launch{})
	waitStatus(tm, "main")
	tm.Press("ctrl+home", "end")
	tm.Type(" more")
	tm.Press("ctrl+s")
	waitGit(t, "the edit saved", func() bool { return s.read("a.md") == "one more\ntwo\n" }, tm)
	waitStatus(tm, "main ●1")
	runPalette(tm, "Git: Discard Changes in File")
	tm.WaitFor("This cannot be undone")
	clickLast(tm, "Discard")
	waitGit(t, "the file discarded", func() bool { return s.read("a.md") == "one\ntwo\n" }, tm)
	tm.Blur()
	tm.Focus()
	tm.ExpectNoText("Merged a change from outside")
	if got := s.read("a.md"); !strings.HasPrefix(got, "one\ntwo") || strings.Contains(got, "more") {
		t.Fatalf("the discard was undone: %q", got)
	}
}
