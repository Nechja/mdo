package git_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"mdoffice/e2e/harness"
	"mdoffice/e2e/rig"
)

func openPanel(tm *rig.Term) *rig.Screen {
	tm.Press("ctrl+alt+g")
	return tm.WaitFor("Message (enter to commit)")
}

func TestStageFromPanelAndCommitWithEnter(t *testing.T) {
	t.Parallel()
	s := newRepo(t, map[string]string{"a.md": "a\n", "b.md": "b\n"})
	s.write("a.md", "a changed\n")
	s.write("b.md", "b changed\n")
	tm := s.open("a.md", harness.Launch{})
	waitStatus(tm, "main ●2")
	openPanel(tm)
	tm.Press("down")
	tm.Press("space")
	tm.WaitFor("Staged Changes")
	tm.Press("tab")
	tm.Type("Update a")
	tm.WaitFor("8/72")
	tm.Press("enter")
	tm.WaitFor("Committed.")
	waitGit(t, "a commit with only a.md", func() bool {
		return strings.Contains(s.git("log", "-1", "--format=%s", "--name-only"), "Update a\n\na.md")
	}, tm)
	waitStatus(tm, "main ●1")
	sc := tm.Screen()
	if x, y, ok := sc.Find("Message (enter to commit)"); !ok || x < 0 || y < 0 {
		t.Fatalf("message box not cleared:\n%s", sc.Text())
	}
}

func TestCommitWithNothingStagedAsksThenCommitsAll(t *testing.T) {
	t.Parallel()
	s := newRepo(t, map[string]string{"a.md": "a\n"})
	s.write("a.md", "a2\n")
	s.write("new.md", "new\n")
	tm := s.open("a.md", harness.Launch{})
	waitStatus(tm, "main ●2")
	openPanel(tm)
	tm.Press("enter")
	tm.WaitFor("Type a commit message first")
	tm.Type("Everything")
	tm.Press("enter")
	tm.WaitFor("Nothing Staged")
	tm.ClickText("Commit All")
	tm.WaitFor("Committed.")
	waitGit(t, "a clean tree", func() bool { return s.git("status", "--porcelain") == "" }, tm)
}

func TestNothingToCommitIsFriendly(t *testing.T) {
	t.Parallel()
	s := newRepo(t, map[string]string{"a.md": "a\n"})
	tm := s.open("a.md", harness.Launch{})
	waitStatus(tm, "main")
	openPanel(tm)
	tm.Type("Nothing here")
	tm.Press("enter")
	tm.WaitFor("Nothing to commit")
}

func TestFailingHookShowsItsOutput(t *testing.T) {
	t.Parallel()
	s := newRepo(t, map[string]string{"a.md": "a\n"})
	hook := filepath.Join(s.dir, ".git", "hooks", "pre-commit")
	harness.WriteFile(t, hook, "#!/bin/sh\necho 'lint: a.md has a trailing space' >&2\nexit 1\n")
	if err := os.Chmod(hook, 0o755); err != nil {
		t.Fatal(err)
	}
	s.write("a.md", "a \n")
	s.git("add", ".")
	tm := s.open("a.md", harness.Launch{})
	waitStatus(tm, "main ●1")
	openPanel(tm)
	tm.Type("Try")
	tm.Press("enter")
	tm.WaitFor("A git hook rejected the commit")
	tm.WaitFor("lint: a.md has a trailin")
	if !strings.Contains(s.git("log", "--oneline"), "Initial notes") || strings.Contains(s.git("log", "--oneline"), "Try") {
		t.Fatal("commit happened despite the hook")
	}
}

func TestAmendRewritesTheLastCommit(t *testing.T) {
	t.Parallel()
	s := newRepo(t, map[string]string{"a.md": "a\n"})
	tm := s.open("a.md", harness.Launch{})
	waitStatus(tm, "main")
	openPanel(tm)
	tm.ClickText("[ ] Amend")
	tm.WaitFor("Initial notes")
	tm.Press("ctrl+a")
	tm.Type("Better first message")
	tm.ClickText(" Amend ")
	tm.WaitFor("Committed.")
	waitGit(t, "the amended message", func() bool {
		return strings.TrimSpace(s.git("log", "--format=%s")) == "Better first message"
	}, tm)
}

func TestCommitWithCtrlEnterInKittyKeyboard(t *testing.T) {
	t.Parallel()
	s := newRepo(t, map[string]string{"a.md": "a\n"})
	s.write("a.md", "b\n")
	s.git("add", ".")
	tm := s.open("a.md", harness.Launch{Keyboard: rig.KeyboardKitty})
	waitStatus(tm, "main ●1")
	openPanel(tm)
	tm.Type("Kitty commit")
	tm.Press("ctrl+enter")
	tm.WaitFor("Committed.")
}

func TestDiscardAlwaysConfirms(t *testing.T) {
	t.Parallel()
	s := newRepo(t, map[string]string{"a.md": "a\n"})
	s.write("a.md", "lost work\n")
	tm := s.open("a.md", harness.Launch{})
	waitStatus(tm, "main ●1")
	openPanel(tm)
	tm.Press("down")
	tm.Press("d")
	tm.WaitFor("Discard your changes to a.md?")
	tm.Press("esc")
	tm.WaitGone("Discard your changes")
	if s.read("a.md") != "lost work\n" {
		t.Fatal("discarded without confirmation")
	}
	tm.Press("d")
	tm.WaitFor("Discard your changes to a.md?")
	clickLast(tm, "Discard")
	waitGit(t, "a.md restored", func() bool { return s.read("a.md") == "a\n" }, tm)
	tm.WaitForFunc("editor reloaded", func(sc *rig.Screen) bool { return !sc.Contains("lost work") })
}

func TestPanelMouseStagesAndOpensDiff(t *testing.T) {
	t.Parallel()
	s := newRepo(t, map[string]string{"a.md": "one\ntwo\n"})
	s.write("a.md", "one\nTWO\n")
	tm := s.open("a.md", harness.Launch{})
	waitStatus(tm, "main ●1")
	sc := openPanel(tm)
	x, y, _ := sc.Find("a.md  ")
	if x < 0 {
		t.Fatal("row")
	}
	tm.Click(x+1, y)
	sc = tm.WaitFor("change 1 of 1")
	if !sc.Contains("TWO") || !sc.Contains("two") {
		t.Fatalf("diff:\n%s", sc.Text())
	}
	tm.Press("esc")
	tm.WaitGone("change 1 of 1")
	_, y, _ = tm.Screen().Find("Changes")
	tm.MouseMove(5, y+1)
	sc = tm.WaitForFunc("row actions", func(sc *rig.Screen) bool { return strings.Contains(sc.Line(y+1), " + ") })
	plus := strings.LastIndex(sc.Line(y+1), " + ")
	tm.Click(len([]rune(sc.Line(y + 1)[:plus+1])), y+1)
	tm.WaitFor("Staged Changes")
}

func clickLast(tm *rig.Term, text string) {
	all := tm.Screen().FindAll(text)
	at := all[len(all)-1]
	tm.Click(at.X+1, at.Y)
}
