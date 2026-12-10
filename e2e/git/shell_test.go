package git_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"mdoffice/e2e/harness"
	"mdoffice/e2e/rig"
	"mdoffice/internal/core/theme"
)

const gitConfig = "theme = \"" + darkTheme + "\"\n[ui]\n"

func stripeX(s *rig.Screen, line string) (int, int, bool) {
	x, y, ok := s.Find(line)
	if !ok {
		return 0, 0, false
	}
	for gx := x - 1; gx >= 0; gx-- {
		if c := s.Cell(gx, y).Content; c == "▌" || c == "▔" {
			return gx, y, true
		}
	}
	return 0, 0, false
}

func TestClickingAGutterStripeOpensThePeek(t *testing.T) {
	t.Parallel()
	s := newRepo(t, map[string]string{"notes.md": notes})
	tm := s.open("notes.md", harness.Launch{})
	waitStatus(tm, "main")
	gotoLine(tm, "4")
	tm.Press("end")
	tm.Type(" edited")
	sc := waitGutter(tm, "beta edited", role(theme.GutterWarning))
	x, y, _ := stripeX(sc, "beta edited")
	tm.Click(x, y)
	sc = tm.WaitFor("Change 1 of 1")
	if !sc.Contains("- beta") {
		t.Fatalf("peek:\n%s", sc.Text())
	}
	tm.Press("r")
	tm.WaitGone("beta edited")
}

func TestGutterMarksShowWithLineNumbersOff(t *testing.T) {
	t.Parallel()
	s := newRepo(t, map[string]string{"notes.md": notes})
	tm := s.open("notes.md", harness.Launch{Config: gitConfig + "[editor]\nline_numbers = false\n"})
	waitStatus(tm, "main")
	tm.Press("ctrl+end")
	tm.Type("added")
	waitGutter(tm, "added", role(theme.CodeInserted))
	if strings.Contains(tm.Screen().Text(), "  6 added") {
		t.Fatal("line numbers are on")
	}
}

func treeCell(s *rig.Screen, name string) (rig.Cell, bool) {
	for _, at := range s.FindAll(name) {
		if at.X > 30 {
			continue
		}
		for x := at.X + len(name) + 1; x < 27; x++ {
			if c := s.Cell(x, at.Y); len(c.Content) == 1 && c.Content[0] >= 'A' && c.Content[0] <= 'Z' || c.Content == "!" {
				return c, true
			}
		}
	}
	return rig.Cell{}, false
}

func TestFileTreeShowsGitBadges(t *testing.T) {
	t.Parallel()
	s := newRepo(t, map[string]string{"notes.md": notes, "todo.md": "- one\n"})
	s.write("todo.md", "- one\n- two\n")
	s.write("fresh.md", "new\n")
	tm := s.open("notes.md", harness.Launch{})
	tm.WaitForFunc("tree badges", func(sc *rig.Screen) bool {
		m, okM := treeCell(sc, "todo.md")
		u, okU := treeCell(sc, "fresh.md")
		return okM && okU && m.Content == "M" && m.Fg == role(theme.GitModified) && u.Content == "U" && u.Fg == role(theme.GitUntracked)
	})
	s.git("add", "-A")
	s.git("commit", "-qm", "tidy")
	tm.WaitForFunc("badges cleared after an outside commit", func(sc *rig.Screen) bool {
		_, ok := treeCell(sc, "todo.md")
		return !ok
	})
}

func TestRegainingFocusRefreshesStatus(t *testing.T) {
	t.Parallel()
	s := newRepo(t, map[string]string{"a.md": "a\n"})
	tm := s.open("a.md", harness.Launch{})
	sc := waitStatus(tm, "main")
	if strings.Contains(statusLine(sc), "●") {
		t.Fatal("dirty at start")
	}
	tm.Blur()
	s.write(filepath.Join(".hidden", "unwatched.md"), "x\n")
	tm.Focus()
	waitStatus(tm, "main ●1")
}

func TestAutoCommitAfterSaveWithZeroMinutes(t *testing.T) {
	t.Parallel()
	s := newBackupRepo(t, map[string]string{"daily.md": "a\n"})
	tm := s.open("daily.md", harness.Launch{Config: gitConfig + "[plugins.git]\nauto_commit = true\nshow_git_tools = true\n" + backedUp(s.dir) + "auto_commit_minutes = 0\n"})
	waitStatus(tm, "main")
	tm.Press("ctrl+end")
	tm.Type("more")
	tm.Press("ctrl+s")
	tm.WaitForFunc("an automatic vault commit", func(*rig.Screen) bool {
		return strings.HasPrefix(s.git("log", "-1", "--format=%s"), "backup: ") && s.git("status", "--porcelain") == ""
	}, 15*time.Second)
}

func TestAutoCommitStaysOffByDefault(t *testing.T) {
	t.Parallel()
	s := newRepo(t, map[string]string{"daily.md": "a\n"})
	tm := s.open("daily.md", harness.Launch{Config: gitConfig + "[plugins.git]\nauto_commit_minutes = 0\n"})
	waitStatus(tm, "main")
	tm.Press("ctrl+end")
	tm.Type("more")
	tm.Press("ctrl+s")
	waitStatus(tm, "main ●1")
	tm.Press("ctrl+q")
	if code := tm.WaitExit(); code != 0 {
		t.Fatalf("exit %d", code)
	}
	if strings.Contains(s.git("log", "--format=%s"), "backup") {
		t.Fatal("committed without auto-commit enabled")
	}
}

func TestQuitAutoCommitsTheVault(t *testing.T) {
	t.Parallel()
	s := newBackupRepo(t, map[string]string{"daily.md": "a\n"})
	s.write("daily.md", "changed before launch\n")
	tm := s.open("daily.md", harness.Launch{Config: gitConfig + "[plugins.git]\nauto_commit = true\nshow_git_tools = true\n" + backedUp(s.dir)})
	waitStatus(tm, "main ●1")
	tm.Press("ctrl+q")
	if code := tm.WaitExit(); code != 0 {
		t.Fatalf("exit %d", code)
	}
	if got := s.git("log", "-1", "--format=%s"); !strings.HasPrefix(got, "backup: ") || s.git("status", "--porcelain") != "" {
		t.Fatalf("no commit on quit: %q", got)
	}
}

func TestPullOnOpenFastForwardsTheVault(t *testing.T) {
	t.Parallel()
	s := newRepo(t, map[string]string{"a.md": "old text\n"})
	remote := filepath.Join(s.root, "remote.git")
	s.gitIn(s.root, "init", "-q", "--bare", remote)
	s.git("remote", "add", "origin", remote)
	s.git("push", "-qu", "origin", "main")
	other := filepath.Join(s.root, "other")
	s.gitIn(s.root, "clone", "-q", remote, other)
	harness.WriteFile(t, filepath.Join(other, "a.md"), "new text from the laptop\n")
	s.gitIn(other, "commit", "-qam", "laptop")
	s.gitIn(other, "push", "-q")
	tm := s.open("a.md", harness.Launch{Config: gitConfig + "[plugins.git]\npull_on_open = true\n"})
	tm.WaitFor("new text from the laptop")
	waitStatus(tm, "main")
}

func TestQuitWithDontSaveNeverSavesOrCommitsTheEdit(t *testing.T) {
	t.Parallel()
	s := newRepo(t, map[string]string{"daily.md": "a\n"})
	head := s.git("rev-parse", "HEAD")
	tm := s.open("daily.md", harness.Launch{Config: gitConfig + "[autosave]\nmode = \"off\"\n[plugins.git]\nauto_commit = true\n" + backedUp(s.dir)})
	waitStatus(tm, "main")
	tm.Press("ctrl+end")
	tm.Type("unsaved words")
	tm.Press("ctrl+q")
	tm.WaitFor("Unsaved changes")
	tm.ClickText("Don't Save")
	if code := tm.WaitExit(); code != 0 {
		t.Fatalf("exit %d", code)
	}
	if got := s.read("daily.md"); got != "a\n" {
		t.Fatalf("Don't Save wrote the file: %q", got)
	}
	if got := s.git("rev-parse", "HEAD"); got != head {
		t.Fatalf("Don't Save committed: %s", s.git("log", "-1", "--stat"))
	}
}

func TestAStaleIndexLockIsRemovedOnlyAfterConfirming(t *testing.T) {
	t.Parallel()
	s := newRepo(t, map[string]string{"a.md": "a\n"})
	s.write("a.md", "b\n")
	lock := filepath.Join(s.dir, ".git", "index.lock")
	s.write(filepath.Join(".git", "index.lock"), "")
	old := time.Now().Add(-time.Hour)
	if err := os.Chtimes(lock, old, old); err != nil {
		t.Fatal(err)
	}
	tm := s.open("a.md", harness.Launch{})
	waitStatus(tm, "main ●1")
	runPalette(tm, "Git: Stage File")
	tm.WaitFor("Stale Git Lock")
	if _, err := os.Stat(lock); err != nil {
		t.Fatal("the lock went away before the user confirmed")
	}
	clickLast(tm, "Remove Lock")
	tm.WaitFor("Removed the stale git lock")
	if _, err := os.Stat(lock); !os.IsNotExist(err) {
		t.Fatal("lock still there")
	}
	runPalette(tm, "Git: Stage File")
	tm.WaitForFunc("the file to be staged", func(*rig.Screen) bool {
		return strings.TrimSpace(s.git("diff", "--cached", "--name-only")) == "a.md"
	})
}
