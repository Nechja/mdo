package git_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"mdoffice/e2e/harness"
	"mdoffice/e2e/rig"
)

const unifyNote = "# Plan\n\nWe leave on Friday.\n\nPack light.\n"

func TestUJGitOpenChangesTakesBackAChangeAndAltLeftReturns(t *testing.T) {
	t.Parallel()
	s := newRepo(t, map[string]string{"plan.md": unifyNote})
	s.write("plan.md", strings.Replace(unifyNote, "Friday", "Sunday", 1)+"  Bring snacks.\n")
	tm := s.open("plan.md", harness.Launch{Cols: 160, Rows: 30, Config: "theme = \"" + darkTheme + "\"\n[autosave]\nmode = \"off\"\n"})
	waitStatus(tm, "main ●1")
	runPalette(tm, "Git: Open Changes")
	sc := tm.WaitFor("plan.md · Last commit → Now")
	for _, want := range []string{"change 1 of 2", "g go to line", "t inline", "b take back", "Esc close"} {
		if !sc.Contains(want) {
			t.Fatalf("git diff header lacks %q:\n%s", want, sc.Text())
		}
	}
	for _, unwanted := range []string{"Working Tree", "Index", "HEAD", "side-by-side"} {
		if sc.Contains(unwanted) {
			t.Fatalf("git diff header shows %q:\n%s", unwanted, sc.Text())
		}
	}
	tm.Press("b")
	tm.WaitFor("change 1 of 1")
	tm.Press("esc")
	tm.WaitGone("Last commit → Now")
	tm.WaitFor("leave on Friday")
	tm.ExpectNoText("Sunday")
	tm.Press("ctrl+z")
	tm.WaitFor("leave on Sunday")

	runPalette(tm, "Git: Open Changes")
	tm.WaitFor("Last commit → Now")
	tm.Press("n")
	tm.WaitFor("change 2 of 2")
	tm.Press("g")
	tm.WaitGone("Last commit → Now")
	tm.WaitForFunc("the cursor on the first non-blank column", func(sc *rig.Screen) bool {
		return strings.Contains(statusLine(sc), "Ln 6, Col 3")
	})
	tm.Press("alt+left")
	sc = tm.WaitFor("Last commit → Now")
	if !sc.Contains("change 2 of 2") {
		t.Fatalf("Alt+Left did not come back to the same change:\n%s", sc.Text())
	}
	tm.Press("f12")
	tm.WaitGone("Last commit → Now")
	tm.WaitForFunc("F12 opens the line too", func(sc *rig.Screen) bool {
		return strings.Contains(statusLine(sc), "Ln 6,")
	})
}

func TestUJBranchCompareListReadsBaseToHeadWithStats(t *testing.T) {
	t.Parallel()
	s := reviewRepo(t)
	tm := s.open("a.go", harness.Launch{Cols: 160, Rows: 36})
	waitStatus(tm, "feature")
	runPalette(tm, "Git: Compare with Branch")
	tm.WaitFor("Base branch")
	tm.Press("enter")
	sc := tm.WaitFor("include uncommitted? U")
	for _, want := range []string{"Committed changes only", "Compare: main → feature", "+1 −1", "same"} {
		if !sc.Contains(want) {
			t.Fatalf("compare list lacks %q:\n%s", want, sc.Text())
		}
	}
	for _, unwanted := range []string{"Space stage", "D discard"} {
		if sc.Contains(unwanted) {
			t.Fatalf("compare footer offers %q:\n%s", unwanted, sc.Text())
		}
	}
	text := sc.Text()
	if a, g, n := strings.Index(text, "a.go"), strings.Index(text, "gone.txt"), strings.Index(text, "old.md → new.md"); !(a < g && g < n) {
		t.Fatalf("compare list is not sorted by the names it shows:\n%s", text)
	}
	for range 3 {
		tm.Press("down")
	}
	tm.Press("enter")
	sc = tm.WaitFor("new.md · main → feature")
	if !sc.Contains("Renamed · content identical") || !sc.Contains("renamed from old.md") {
		t.Fatalf("identical rename not explained:\n%s", sc.Text())
	}
	tm.Press("esc")
	tm.WaitGone("new.md · main → feature")
	s.write("b.md", "# B\n\nnew note\nplus a draft line\n")
	tm.Press("u")
	sc = tm.WaitFor("Uncommitted included")
	if !sc.Contains("+4 −0") {
		t.Fatalf("uncommitted edit not counted:\n%s", sc.Text())
	}
}

func TestUJEditCompareListsCompareWithBranchInsideARepo(t *testing.T) {
	t.Parallel()
	s := newRepo(t, map[string]string{"a.md": "a\n"})
	tm := s.open("a.md", harness.Launch{})
	waitStatus(tm, "main")
	tm.ClickText("Edit")
	tm.WaitFor("Undo")
	tm.ClickText("Compare")
	tm.WaitFor("Compare with Branch…")
	tm.Press("esc")
	tm.Press("esc")
}

func TestUJMergeInProgressOffersCommitToFinish(t *testing.T) {
	t.Parallel()
	s := conflicted(t)
	tm := s.open("a.md", harness.Launch{Cols: 140, Rows: 32})
	tm.WaitFor("Keep Yours · Use Theirs · Keep Both")
	tm.Press("ctrl+alt+g")
	sc := tm.WaitFor("Commit to finish · Abort")
	if !sc.Contains("Merge in progress") || !strings.Contains(statusLine(sc), "Merging topic into main · 1 conflict") || !sc.Contains("Merge branch 'topic'") {
		t.Fatalf("no merge row or message:\n%s", sc.Text())
	}
	x, y, _ := tm.Screen().Find("mine")
	tm.Click(x+1, y)
	tm.Press("shift+f10")
	tm.WaitFor("Compare Yours and Theirs")
	clickLast(tm, "Use Theirs")
	tm.WaitGone("<<<<<<<")
	runPalette(tm, "Git: Mark Resolved")
	tm.WaitFor("All conflicts resolved")
	tm.ClickText("Commit to finish")
	tm.WaitFor("Commit Merge")
	tm.Press("enter")
	waitGit(t, "the merge committed", func() bool {
		_, err := os.Stat(filepath.Join(s.dir, ".git", "MERGE_HEAD"))
		return os.IsNotExist(err) && strings.Contains(s.git("log", "-1", "--format=%s"), "Merge branch 'topic'")
	}, tm)
	tm.WaitGone("Merge in progress")
}

func TestUJMergeInProgressCanBeAborted(t *testing.T) {
	t.Parallel()
	s := conflicted(t)
	tm := s.open("a.md", harness.Launch{Cols: 140, Rows: 32})
	waitStatus(tm, "Merging topic into main")
	tm.Press("ctrl+alt+g")
	sc := tm.WaitFor("Commit to finish · Abort")
	x, y, _ := sc.Find("Commit to finish · Abort")
	tm.Click(x+len("Commit to finish · ")+1, y)
	tm.WaitFor("put every file back")
	pressButton(tm, "Abort Merge", "put every file back")
	waitGit(t, "the merge aborted", func() bool {
		_, err := os.Stat(filepath.Join(s.dir, ".git", "MERGE_HEAD"))
		return os.IsNotExist(err) && s.read("a.md") == "top\nmine\nend\n"
	}, tm)
	tm.WaitGone("Merge in progress")
}
