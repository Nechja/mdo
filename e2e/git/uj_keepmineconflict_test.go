package git_test

import (
	"strings"
	"testing"

	"mdoffice/e2e/harness"
)

func TestUJKeepThisVersionInAMergeConflictKeepsTheirsInsideMarkers(t *testing.T) {
	t.Parallel()
	s := newRepo(t, map[string]string{"plan.md": "top\nshared\nend\n"})
	s.git("switch", "-qc", "topic")
	s.write("plan.md", "top\ntheirs line\nend\n")
	s.git("commit", "-qam", "theirs")
	s.git("switch", "-q", "main")
	s.write("plan.md", "top\nhead line\nend\n")
	s.git("commit", "-qam", "head")
	tm := s.open("plan.md", harness.Launch{Config: "theme = \"" + darkTheme + "\"\n[autosave]\nmode = \"off\"\n"})
	tm.WaitFor("head line")
	tm.Press("ctrl+end")
	tm.Type("MINE-UNSAVED")
	tm.WaitFor("MINE-UNSAVED")
	if _, err := s.gitTry("merge", "-q", "topic"); err == nil {
		t.Fatal("merge did not conflict")
	}
	tm.Focus()
	tm.WaitFor("File changed on disk")
	tm.ClickText("Keep This Version")
	tm.WaitGone("File changed on disk")
	tm.WaitFor("<<<<<<< yours (MDO)")
	tm.WaitFor("next to theirs")
	tm.ExpectText("theirs line")
	tm.Press("ctrl+s")
	waitGit(t, "the file saved with both sides", func() bool {
		got := s.read("plan.md")
		return strings.Contains(got, "MINE-UNSAVED") && strings.Contains(got, "theirs line") && strings.Contains(got, "<<<<<<<")
	}, tm)
}
