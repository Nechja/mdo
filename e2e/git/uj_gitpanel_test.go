package git_test

import (
	"testing"

	"mdoffice/e2e/harness"
)

func TestUJSourceControlShowsItsKeysAndAKeyboardMenu(t *testing.T) {
	t.Parallel()
	s := newRepo(t, map[string]string{"a.md": "a\n"})
	s.write("a.md", "a changed\n")
	tm := s.open("a.md", harness.Launch{})
	waitStatus(tm, "main ●1")
	openPanel(tm)
	tm.WaitFor("Space stage · D discard")
	tm.WaitFor("Alt+Enter commit")
	tm.Press("down")
	tm.Press("down")
	tm.Press("shift+f10")
	tm.WaitFor("Discard Changes…")
	tm.WaitFor("Copy Path")
	tm.Press("esc")
	tm.WaitGone("Copy Path")
	tm.Press("down")
	tm.SendRaw("\x1b[29~")
	tm.WaitFor("Copy Path")
	tm.Press("esc")
	harness.Quit(t, tm)
}
