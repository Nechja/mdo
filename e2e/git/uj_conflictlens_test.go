package git_test

import (
	"testing"

	"mdoffice/e2e/harness"
)

func TestUJConflictLensWordsResolveWhenClicked(t *testing.T) {
	t.Parallel()
	for word, want := range map[string]string{
		"Accept Current":  "top\nmine\nend\n",
		"Accept Incoming": "top\ntheirs\nend\n",
		"Accept Both":     "top\nmine\ntheirs\nend\n",
	} {
		t.Run(word, func(t *testing.T) {
			t.Parallel()
			s := conflicted(t)
			tm := s.open("a.md", harness.Launch{})
			waitStatus(tm, "1 conflict")
			sc := tm.WaitFor("Accept Current · Accept Incoming · Accept Both")
			x, y, _ := sc.Find(word)
			tm.Click(x+2, y)
			tm.WaitGone("<<<<<<<")
			tm.ExpectNoText("Resolve Conflict")
			tm.Press("ctrl+s")
			waitGit(t, word+" kept", func() bool { return s.read("a.md") == want }, tm)
		})
	}
}
