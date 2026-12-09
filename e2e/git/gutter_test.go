package git_test

import (
	"strings"
	"testing"

	"mdoffice/e2e/harness"
	"mdoffice/e2e/rig"
	"mdoffice/internal/core/theme"
)

const notes = "# Notes\n\nalpha\nbeta\ngamma\ndelta\n"

func TestGutterMarksFollowTypingLive(t *testing.T) {
	t.Parallel()
	s := newRepo(t, map[string]string{"notes.md": notes})
	tm := s.open("notes.md", harness.Launch{Keyboard: rig.KeyboardKitty})
	waitStatus(tm, "main")
	tm.Press("ctrl+end")
	tm.Type("epsilon")
	waitGutter(tm, "epsilon", role(theme.CodeInserted))
	gotoLine(tm, "5")
	tm.Press("ctrl+shift+k")
	waitGutter(tm, "delta", role(theme.CodeDeleted))
	tm.Press("ctrl+z")
	waitNoGutter(tm, "gamma")
	waitNoGutter(tm, "delta")
	gotoLine(tm, "4")
	tm.Press("end")
	tm.Type("!")
	waitGutter(tm, "beta!", role(theme.GutterWarning))
	waitGutter(tm, "epsilon", role(theme.CodeInserted))
}

func TestPeekShowsTheOriginalAndRevertsTheHunk(t *testing.T) {
	t.Parallel()
	s := newRepo(t, map[string]string{"notes.md": notes})
	tm := s.open("notes.md", harness.Launch{})
	waitStatus(tm, "main")
	gotoLine(tm, "3")
	tm.Press("shift+end")
	tm.Type("ALPHA rewritten")
	waitGutter(tm, "ALPHA rewritten", role(theme.GutterWarning))
	tm.Press("alt+f3")
	sc := tm.WaitFor("Change 1 of 1")
	if !sc.Contains("- alpha") || !sc.Contains("Revert Change") || !sc.Contains("Stage Change") {
		t.Fatalf("peek:\n%s", sc.Text())
	}
	tm.ClickText("Revert Change")
	tm.WaitGone("ALPHA rewritten")
	waitNoGutter(tm, "alpha")
	tm.Press("ctrl+z")
	tm.WaitFor("ALPHA rewritten")
}

func TestStageChangeStagesOnlyThatHunk(t *testing.T) {
	t.Parallel()
	s := newRepo(t, map[string]string{"notes.md": notes})
	tm := s.open("notes.md", harness.Launch{})
	waitStatus(tm, "main")
	gotoLine(tm, "3")
	tm.Press("end")
	tm.Type(" one")
	gotoLine(tm, "6")
	tm.Press("end")
	tm.Type(" two")
	waitGutter(tm, "delta two", role(theme.GutterWarning))
	runPalette(tm, "Git: Stage Change")
	waitGit(t, "the second hunk to be staged", func() bool {
		staged := s.git("diff", "--cached")
		return strings.Contains(staged, "+delta two") && !strings.Contains(staged, "alpha one")
	}, tm)
	if strings.Contains(s.read("notes.md"), "two") {
		t.Fatal("staging a hunk saved the file")
	}
	tm.Press("ctrl+s")
	waitGit(t, "the first hunk to stay unstaged", func() bool {
		return strings.Contains(s.git("diff"), "+alpha one")
	}, tm)
}

func TestNextChangeKeysWalkHunksAndWrap(t *testing.T) {
	t.Parallel()
	body := strings.Repeat("line\n", 60)
	s := newRepo(t, map[string]string{"long.md": "top\n" + body + "bottom\n"})
	s.write("long.md", "TOP\n"+body+"BOTTOM\n")
	tm := s.open("long.md", harness.Launch{})
	waitGutter(tm, "TOP", role(theme.GutterWarning))
	tm.Press("alt+f5")
	waitStatus(tm, "Ln 62")
	tm.Press("alt+f5")
	waitStatus(tm, "Ln 1,")
	tm.Press("alt+shift+f5")
	waitStatus(tm, "Ln 62")
}

func TestCRLFFileWithAutocrlfShowsNoSpuriousChanges(t *testing.T) {
	t.Parallel()
	s := newSandbox(t)
	s.git("init", "-q")
	s.write("win.md", "one\r\ntwo\r\nthree\r\n")
	s.git("add", ".")
	s.git("commit", "-qm", "crlf")
	tm := s.open("win.md", harness.Launch{})
	waitStatus(tm, "main")
	gotoLine(tm, "2")
	tm.Press("end")
	tm.Type("!")
	waitGutter(tm, "two!", role(theme.GutterWarning))
	sc := tm.Screen()
	for _, l := range []string{"one", "three"} {
		if _, ok := gutterFg(sc, l); ok {
			t.Fatalf("spurious mark beside %q:\n%s", l, sc.Text())
		}
	}
	runPalette(tm, "Git: Stage Change")
	waitGit(t, "the CRLF hunk to stage with CRLF", func() bool {
		return strings.Contains(s.git("show", ":win.md"), "two!\r\n")
	}, tm)
}

func TestContextMenuOffersHunkActions(t *testing.T) {
	t.Parallel()
	s := newRepo(t, map[string]string{"notes.md": notes})
	tm := s.open("notes.md", harness.Launch{})
	waitStatus(tm, "main")
	gotoLine(tm, "4")
	tm.Press("end")
	tm.Type("X")
	waitGutter(tm, "betaX", role(theme.GutterWarning))
	x, y, _ := tm.Screen().Find("betaX")
	tm.RightClick(x+1, y)
	tm.WaitFor("Peek Change")
	tm.ClickText("Revert Change")
	tm.WaitGone("betaX")
	tm.WaitForFunc("beta restored", func(sc *rig.Screen) bool { return sc.Contains("beta") })
}

func gotoLine(tm *rig.Term, line string) {
	tm.Press("ctrl+g")
	tm.WaitFor("Go to Line")
	tm.Type(line)
	tm.Press("enter")
	tm.WaitGone("Go to Line")
}
