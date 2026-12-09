package git_test

import (
	"path/filepath"
	"strings"
	"testing"

	"mdoffice/e2e/harness"
	"mdoffice/e2e/rig"
)

func TestDiffViewNavigatesAndTogglesSideBySide(t *testing.T) {
	t.Parallel()
	body := strings.Repeat("same\n", 40)
	s := newRepo(t, map[string]string{"long.md": "first line\n" + body + "last line\n"})
	s.write("long.md", "first LINE\n"+body+"last LINE\n")
	tm := s.open("long.md", harness.Launch{Cols: 140})
	waitStatus(tm, "main ●1")
	runPalette(tm, "Git: Open Changes")
	tm.WaitFor("change 1 of 2")
	tm.Press("n")
	tm.WaitFor("change 2 of 2")
	tm.Press("n")
	tm.WaitFor("change 1 of 2")
	tm.Press("t")
	sc := tm.WaitFor("t inline")
	_, y, _ := sc.Find("first LINE")
	if !strings.Contains(sc.Line(y), "first line") {
		t.Fatalf("side by side should pair the old and new line on one row:\n%s", sc.Text())
	}
	tm.Press("esc")
	tm.WaitGone("change 1 of 2")
	runPalette(tm, "Git: Open Changes")
	tm.WaitFor("t inline")
}

func TestBranchCreateSwitchAndDelete(t *testing.T) {
	t.Parallel()
	s := newRepo(t, map[string]string{"a.md": "a\n"})
	tm := s.open("a.md", harness.Launch{})
	waitStatus(tm, "main")
	runPalette(tm, "Git: Create Branch")
	tm.WaitFor("Create Branch")
	tm.Type("bad name")
	tm.WaitFor("can't contain spaces")
	tm.Press("ctrl+a")
	tm.Type("topic")
	tm.Press("enter")
	waitStatus(tm, "topic")
	runPalette(tm, "Git: Switch Branch")
	tm.WaitFor("Create new branch")
	tm.Type("main")
	tm.Press("enter")
	waitStatus(tm, " main")
	runPalette(tm, "Git: Delete Branch")
	tm.WaitFor("Choose a branch to delete")
	tm.Type("topic")
	tm.Press("enter")
	tm.WaitFor("Delete the branch topic?")
	clickLast(tm, "Delete")
	tm.WaitFor("Deleted topic.")
	if strings.Contains(s.git("branch"), "topic") {
		t.Fatal("branch still exists")
	}
}

func TestDetachedHeadIsShown(t *testing.T) {
	t.Parallel()
	s := newRepo(t, map[string]string{"a.md": "a\n"})
	s.git("checkout", "-q", "--detach")
	tm := s.open("a.md", harness.Launch{})
	waitStatus(tm, "(detached ")
	runPalette(tm, "Git: Push")
	tm.WaitFor("detached HEAD")
}

func TestPushPublishesANewBranchAfterConfirmAndPullFastForwards(t *testing.T) {
	t.Parallel()
	s := newRepo(t, map[string]string{"a.md": "a\n"})
	remote := filepath.Join(s.root, "remote.git")
	s.gitIn(s.root, "init", "-q", "--bare", remote)
	s.git("remote", "add", "origin", remote)
	tm := s.open("a.md", harness.Launch{})
	waitStatus(tm, "main")
	runPalette(tm, "Git: Push")
	tm.WaitFor("has no upstream. Push it to origin")
	clickLast(tm, "Publish")
	tm.WaitFor("Published main to origin.")
	if !strings.Contains(s.gitIn(remote, "branch"), "main") {
		t.Fatal("remote has no main")
	}
	other := filepath.Join(s.root, "other")
	s.gitIn(s.root, "clone", "-q", remote, other)
	harness.WriteFile(t, filepath.Join(other, "a.md"), "a from elsewhere\n")
	s.gitIn(other, "commit", "-qam", "elsewhere")
	s.gitIn(other, "push", "-q")
	runPalette(tm, "Git: Pull")
	tm.WaitFor("Pulled.")
	tm.WaitFor("a from elsewhere")
}

func TestPushAuthAndNetworkFailuresAreFriendly(t *testing.T) {
	t.Parallel()
	s := newRepo(t, map[string]string{"a.md": "a\n"})
	s.git("remote", "add", "origin", "http://127.0.0.1:9/nowhere.git")
	s.git("config", "branch.main.remote", "origin")
	s.git("config", "branch.main.merge", "refs/heads/main")
	tm := s.open("a.md", harness.Launch{})
	waitStatus(tm, "main")
	runPalette(tm, "Git: Fetch")
	tm.WaitFor("Could not reach the remote")
}

func TestRejectedPushSaysPullFirst(t *testing.T) {
	t.Parallel()
	s := newRepo(t, map[string]string{"a.md": "a\n"})
	remote := filepath.Join(s.root, "remote.git")
	s.gitIn(s.root, "init", "-q", "--bare", remote)
	s.git("remote", "add", "origin", remote)
	s.git("push", "-qu", "origin", "main")
	other := filepath.Join(s.root, "other")
	s.gitIn(s.root, "clone", "-q", remote, other)
	harness.WriteFile(t, filepath.Join(other, "b.md"), "b\n")
	s.gitIn(other, "add", ".")
	s.gitIn(other, "commit", "-qm", "theirs")
	s.gitIn(other, "push", "-q")
	s.write("c.md", "c\n")
	s.git("add", ".")
	s.git("commit", "-qm", "mine")
	tm := s.open("a.md", harness.Launch{})
	waitStatus(tm, "main ↑1")
	runPalette(tm, "Git: Push")
	tm.WaitFor("Pull first, then push again")
	runPalette(tm, "Git: Pull")
	tm.WaitFor("fast-forward pull is not")
	if strings.Contains(s.gitIn(remote, "log", "--oneline", "main"), "mine") {
		t.Fatal("pushed over the remote")
	}
}

func conflicted(t *testing.T) *sandbox {
	s := newRepo(t, map[string]string{"a.md": "top\nshared\nend\n"})
	s.git("switch", "-qc", "topic")
	s.write("a.md", "top\ntheirs\nend\n")
	s.git("commit", "-qam", "theirs")
	s.git("switch", "-q", "main")
	s.write("a.md", "top\nmine\nend\n")
	s.git("commit", "-qam", "mine")
	if _, err := s.gitTry("merge", "-q", "topic"); err == nil {
		t.Fatal("merge did not conflict")
	}
	return s
}

func TestConflictBlocksResolveByClickAndMarkResolvedStages(t *testing.T) {
	t.Parallel()
	s := conflicted(t)
	tm := s.open("a.md", harness.Launch{})
	waitStatus(tm, "▲1")
	sc := tm.WaitFor("Accept Current · Accept Incoming · Accept Both")
	x, y, _ := sc.Find("<<<<<<< HEAD")
	tm.Click(x+2, y)
	tm.WaitFor("Resolve Conflict")
	tm.Type("incoming")
	tm.Press("enter")
	tm.WaitGone("<<<<<<<")
	tm.WaitFor("theirs")
	tm.WaitFor("are resolved")
	runPalette(tm, "Git: Mark Resolved")
	waitGit(t, "the file staged as resolved", func() bool {
		return strings.HasPrefix(s.git("status", "--porcelain"), "M  a.md")
	}, tm)
	if got := s.read("a.md"); got != "top\ntheirs\nend\n" {
		t.Fatalf("resolved file %q", got)
	}
}

func TestAcceptBothFromContextMenu(t *testing.T) {
	t.Parallel()
	s := conflicted(t)
	tm := s.open("a.md", harness.Launch{})
	sc := tm.WaitFor("Accept Current · Accept Incoming")
	x, y, _ := sc.Find("mine")
	tm.RightClick(x+1, y)
	tm.WaitFor("Accept Both Changes")
	tm.ClickText("Accept Both Changes")
	tm.WaitGone("=======")
	tm.Press("ctrl+s")
	waitGit(t, "both sides kept", func() bool { return s.read("a.md") == "top\nmine\ntheirs\nend\n" }, tm)
}

func TestBlameShowsAuthorOnTheCursorLine(t *testing.T) {
	t.Parallel()
	s := newRepo(t, map[string]string{"a.md": "first\nsecond\n"})
	tm := s.open("a.md", harness.Launch{})
	waitStatus(tm, "main")
	runPalette(tm, "Git: Toggle Blame")
	tm.WaitFor("Ada Tester,")
	tm.WaitFor("Initial notes")
	tm.Press("ctrl+end")
	tm.Type("third")
	tm.WaitFor("You · uncommitted change")
	runPalette(tm, "Git: Toggle Blame")
	tm.WaitGone("You · uncommitted change")
}

func TestFileHistoryOpensARevisionAsAReadOnlyTab(t *testing.T) {
	t.Parallel()
	s := newRepo(t, map[string]string{"a.md": "# version one\n"})
	s.write("a.md", "# version two\n")
	s.git("commit", "-qam", "Second version")
	first := strings.TrimSpace(s.git("rev-list", "--max-parents=0", "HEAD"))[:7]
	tm := s.open("a.md", harness.Launch{})
	waitStatus(tm, "main")
	runPalette(tm, "Git: File History")
	tm.WaitFor("Second version")
	tm.Type("Initial")
	tm.Press("enter")
	tm.WaitFor("Open File at This Revision")
	tm.Press("enter")
	sc := tm.WaitFor("a.md @ " + first)
	if !sc.Contains("# version one") {
		t.Fatalf("revision tab:\n%s", sc.Text())
	}
	tm.Type("x")
	tm.Press("ctrl+s")
	tm.WaitForFunc("the revision text to stay untouched", func(sc *rig.Screen) bool {
		return sc.Contains("# version one") && !sc.Contains("x# version one")
	})
	if s.read("a.md") != "# version two\n" {
		t.Fatal("the revision tab wrote to the working file")
	}
	runPalette(tm, "Git: File History")
	tm.WaitFor("Second version")
	tm.Type("Initial")
	tm.Press("enter")
	tm.WaitFor("Open File at This Revision")
	tm.Press("enter")
	tm.WaitForFunc("the same tab reused", func(sc *rig.Screen) bool { return strings.Count(sc.Line(1), "a.md @ "+first) == 1 })
}

func TestOpenFileAtHeadIsATab(t *testing.T) {
	t.Parallel()
	s := newRepo(t, map[string]string{"code.go": "package main\n\nfunc main() {}\n"})
	s.write("code.go", "package main\n\nfunc main() { println() }\n")
	tm := s.open("code.go", harness.Launch{})
	waitStatus(tm, "main ●1")
	runPalette(tm, "Git: Open File at HEAD")
	sc := tm.WaitFor("code.go @ HEAD")
	if !sc.Contains("func main() {}") {
		t.Fatalf("HEAD tab:\n%s", sc.Text())
	}
	gotoLine(tm, "3")
	s.git("commit", "-qam", "Print")
	clickTab(t, tm, "code.go ×")
	waitStatus(tm, "main ")
	tm.WaitForFunc("the commit to be noticed", func(sc *rig.Screen) bool { return !strings.Contains(statusLine(sc), "●") })
	clickTab(t, tm, "code.go @ HEAD")
	tm.WaitForFunc("the HEAD tab refreshed in place", func(sc *rig.Screen) bool {
		return strings.HasPrefix(strings.TrimSpace(statusLine(sc)), "code.go @ HEAD") && sc.Contains("func main() { println() }") && strings.Contains(statusLine(sc), "Ln 3,")
	})
}

func clickTab(t *testing.T, tm *rig.Term, name string) {
	t.Helper()
	for _, at := range tm.Screen().FindAll(name) {
		if at.Y == 1 {
			tm.Click(at.X+1, at.Y)
			return
		}
	}
	t.Fatalf("no tab %q:\n%s", name, tm.Screen().Text())
}

func TestDiffTabRefreshesWhenActivatedAndKeepsTheCursorLine(t *testing.T) {
	t.Parallel()
	body := strings.Repeat("same\n", 20)
	s := newRepo(t, map[string]string{"n.md": "alpha\n" + body})
	s.write("n.md", "ALPHA\n"+body)
	tm := s.open("n.md", harness.Launch{})
	waitStatus(tm, "main ●1")
	runPalette(tm, "Git: Open Changes in Tab")
	tm.WaitFor("+ALPHA")
	gotoLine(tm, "9")
	tm.WaitFor("Ln 9,")
	clickTab(t, tm, "n.md ×")
	tm.WaitGone("+ALPHA")
	tm.Press("ctrl+end")
	tm.Type("omega")
	clickTab(t, tm, "n.md · Changes")
	tm.WaitForFunc("the diff tab refreshed in place", func(sc *rig.Screen) bool {
		return sc.Contains("+omega") && strings.Contains(statusLine(sc), "Ln 9,")
	})
}

func TestOpenChangesInTabFromAStagedTabKeepsItStaged(t *testing.T) {
	t.Parallel()
	s := newRepo(t, map[string]string{"st.md": "one\n"})
	s.write("st.md", "two\n")
	s.git("add", "st.md")
	tm := s.open("st.md", harness.Launch{})
	waitStatus(tm, "main")
	runPalette(tm, "Git: Open Staged Changes")
	tm.WaitFor("o open as tab")
	tm.Press("o")
	tm.WaitFor("st.md · Staged")
	tm.WaitFor("+two")
	s.write("st.md", "three\n")
	s.git("add", "st.md")
	s.write("st.md", "four\n")
	runPalette(tm, "Git: Open Changes in Tab")
	sc := tm.WaitFor("+three")
	if sc.Contains("+four") || sc.Contains("· Changes") {
		t.Fatalf("the staged tab turned into working-tree changes:\n%s", sc.Text())
	}
}

func TestDiffOpensAsATabWithFoldableContext(t *testing.T) {
	t.Parallel()
	body := strings.Repeat("same\n", 30)
	s := newRepo(t, map[string]string{"long.md": "first line\n" + body + "last line\n"})
	s.write("long.md", "first LINE\n"+body+"last LINE\n")
	tm := s.open("long.md", harness.Launch{})
	waitStatus(tm, "main ●1")
	runPalette(tm, "Git: Open Changes")
	tm.WaitFor("o open as tab")
	tm.Press("o")
	sc := tm.WaitFor("long.md · Changes")
	for _, want := range []string{"-first line", "+first LINE", "--- a/long.md"} {
		if !sc.Contains(want) {
			t.Fatalf("%q missing from the diff tab:\n%s", want, sc.Text())
		}
	}
	x, y, _ := sc.Find("+first LINE")
	if c := sc.Cell(x+7, y); !c.Reverse || sc.Cell(x+1, y).Reverse {
		t.Fatalf("changed word not highlighted: %+v", c)
	}
	gotoLine(tm, "7")
	tm.Press("alt+{")
	sc = tm.WaitFor("… 26 lines")
	if _, y, _ := sc.Find("+first LINE"); !strings.Contains(sc.Line(y+1), "same") || !strings.Contains(sc.Line(y+2), "same  … 26 lines") || !strings.Contains(sc.Line(y+3), " 34 ") {
		t.Fatalf("context lines around the fold should stay visible:\n%s", sc.Text())
	}
	runPalette(tm, "Unfold All")
	tm.WaitGone("… 26 lines")
	runPalette(tm, "Fold All")
	sc = tm.WaitFor("… 26 lines")
	if n := len(sc.FindAll(" lines")); n != 1 {
		t.Fatalf("Fold All should fold only the unchanged run, got %d folds:\n%s", n, sc.Text())
	}
	if _, y, _ := sc.Find("+first LINE"); strings.Contains(sc.Line(y), "…") || !strings.Contains(sc.Line(y+2), "same  … 26 lines") || !strings.Contains(sc.Line(y+3), " 34 ") {
		t.Fatalf("Fold All folded the wrong ranges:\n%s", sc.Text())
	}
	if !strings.Contains(sc.Line(35), "Diff") {
		t.Fatalf("diff tab language:\n%s", sc.Line(35))
	}
	runPalette(tm, "Git: Open Changes in Tab")
	tm.WaitForFunc("the diff tab reused", func(sc *rig.Screen) bool { return strings.Count(sc.Line(1), "long.md · Changes") == 1 })
}

func TestVaultCommitNowUsesAGeneratedMessage(t *testing.T) {
	t.Parallel()
	s := newRepo(t, map[string]string{"daily.md": "a\n"})
	s.write("daily.md", "b\n")
	tm := s.open("daily.md", harness.Launch{})
	waitStatus(tm, "main ●1")
	tm.Press("end")
	tm.Type(" unsaved")
	runPalette(tm, "Git: Commit Vault Now")
	waitGit(t, "a vault backup commit", func() bool {
		return strings.Contains(s.git("log", "-1", "--format=%s"), "vault backup: ") && s.git("status", "--porcelain") == ""
	}, tm)
	if !strings.Contains(s.read("daily.md"), "unsaved") {
		t.Fatal("unsaved edits were not saved before the commit")
	}
}

func TestLinkedWorktreeWorks(t *testing.T) {
	t.Parallel()
	s := newRepo(t, map[string]string{"a.md": "a\n"})
	wt := filepath.Join(s.root, "wt")
	s.git("worktree", "add", "-q", "-b", "side", wt)
	harness.WriteFile(t, filepath.Join(wt, "a.md"), "changed in worktree\n")
	tm := s.start(harness.Launch{Dir: wt, Args: []string{".", "a.md"}})
	waitStatus(tm, "side ●1")
	tm.WaitForFunc("gutter mark in the worktree", func(sc *rig.Screen) bool { _, ok := gutterFg(sc, "changed in worktree"); return ok })
}
