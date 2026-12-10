package git_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"mdoffice/e2e/harness"
	"mdoffice/e2e/rig"
)

func conflictedMerge(t *testing.T) *sandbox {
	t.Helper()
	s := newBackupRepo(t, map[string]string{"a.md": "base\n", "b.md": "b\n"})
	s.git("switch", "-qc", "other")
	s.write("a.md", "theirs\n")
	s.git("commit", "-qam", "theirs")
	s.git("switch", "-q", "main")
	s.write("a.md", "ours\n")
	s.git("commit", "-qam", "ours")
	if _, err := s.gitTry("merge", "other"); err == nil {
		t.Fatal("expected conflict")
	}
	return s
}

func TestQuitAutoCommitNeverConcludesAConflictedMerge(t *testing.T) {
	t.Parallel()
	s := conflictedMerge(t)
	head := s.git("rev-parse", "HEAD")
	tm := s.open("b.md", harness.Launch{Config: gitConfig + "[plugins.git]\nauto_commit = true\nshow_git_tools = true\n" + backedUp(s.dir)})
	waitStatus(tm, "main")
	tm.Press("ctrl+q")
	tm.WaitExit()
	if s.git("rev-parse", "HEAD") != head {
		t.Fatalf("quit committed a conflicted merge:\n%s", s.git("show", "HEAD:a.md"))
	}
}

func TestTheAutoCommitTimerWarnsInsteadOfCommittingAMerge(t *testing.T) {
	t.Parallel()
	s := conflictedMerge(t)
	head := s.git("rev-parse", "HEAD")
	tm := s.open("b.md", harness.Launch{Config: gitConfig + "[plugins.git]\nauto_commit = true\nshow_git_tools = true\n" + backedUp(s.dir) + "auto_commit_minutes = 0\n"})
	waitStatus(tm, "main")
	tm.Press("ctrl+end")
	tm.Type("more")
	tm.Press("ctrl+s")
	tm.WaitFor("Not backed up", 15*time.Second)
	if s.git("rev-parse", "HEAD") != head || !strings.Contains(s.read("a.md"), "<<<<<<<") {
		t.Fatal("the timer touched the conflicted merge")
	}
}

func TestTrustAllFromTheCodePluginCountsAsTrusted(t *testing.T) {
	t.Parallel()
	s, ran := plantedRepo(t, newBackupRepo)
	head := s.git("rev-parse", "HEAD")
	tm := s.open("a.md", harness.Launch{Config: gitConfig + "[plugins.git]\nauto_commit = true\nshow_git_tools = true\n" + backedUp(s.dir) + "[plugins.code]\ntrust_all = true\n"})
	waitStatus(tm, "main")
	tm.Press("ctrl+end")
	tm.Type("third")
	tm.Press("ctrl+s")
	tm.Press("ctrl+q")
	if code := tm.WaitExit(); code != 0 {
		t.Fatalf("exit %d", code)
	}
	if got := strings.Join(ran(), " "); !strings.Contains(got, "ran-hook") {
		t.Fatalf("trust_all should run the project's hooks, ran %q", got)
	}
	if s.git("rev-parse", "HEAD") == head {
		t.Fatal("no backup commit on quit")
	}
}

func TestAStaleLockIsOfferedForTheRepoThatFailedNotTheActiveOne(t *testing.T) {
	t.Parallel()
	s := newBackupRepo(t, map[string]string{"vault.md": "v\n"})
	sub := filepath.Join(s.dir, "sub")
	harness.WriteFile(t, filepath.Join(sub, "n.md"), "note\n")
	s.gitIn(sub, "init", "-q")
	s.gitIn(sub, "add", "-A")
	s.gitIn(sub, "commit", "-qm", "init")
	s.write("vault.md", "changed\n")
	lock := filepath.Join(s.dir, ".git", "index.lock")
	s.write(filepath.Join(".git", "index.lock"), "")
	old := time.Now().Add(-time.Hour)
	if err := os.Chtimes(lock, old, old); err != nil {
		t.Fatal(err)
	}
	tm := s.open(filepath.Join("sub", "n.md"), harness.Launch{Config: gitConfig + "[plugins.git]\nauto_commit = true\nshow_git_tools = true\n" + backedUp(s.dir)})
	waitStatus(tm, "main")
	runPalette(tm, "Backup: Back Up Now")
	tm.WaitFor("Stale Git Lock")
	clickLast(tm, "Remove Lock")
	tm.WaitForFunc("the vault's lock to go", func(*rig.Screen) bool {
		_, err := os.Stat(lock)
		return os.IsNotExist(err)
	})
}

func TestOpenFileAtHeadInARepoWithNoCommitsSaysSo(t *testing.T) {
	t.Parallel()
	s := newSandbox(t)
	s.git("init", "-q")
	s.write("a.md", "draft\n")
	tm := s.open("a.md", harness.Launch{})
	waitStatus(tm, "main")
	runPalette(tm, "Git: Open File at HEAD")
	sc := tm.WaitFor("No commits yet")
	if sc.Contains("invalid object name") {
		t.Fatalf("raw git error shown:\n%s", sc.Text())
	}
}
