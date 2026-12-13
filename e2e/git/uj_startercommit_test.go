package git_test

import (
	"strings"
	"testing"
	"time"

	"mdoffice/e2e/harness"
)

func TestUJBackupIntoARepoWithOnlyAReadmeCommitAsksFirst(t *testing.T) {
	t.Parallel()
	s := newSandbox(t)
	s.git("init", "-q")
	s.write("README.md", "# Notes\n")
	s.write(".gitignore", "*.tmp\n")
	s.git("add", "-A")
	s.git("commit", "-qm", "Initial commit")
	s.write("a.md", "# A\n")
	home := t.TempDir()
	tm := s.open("a.md", harness.Launch{Cols: 160, Home: home})
	waitStatus(tm, "main")
	runPalette(tm, "Backup: Set Up Backup")
	tm.WaitFor("1 commit by you (Initial commit)", 15*time.Second)
	tm.Press("enter")
	tm.WaitFor("Backup enabled", 20*time.Second)
	tm.Press("ctrl+end")
	tm.Type(" more")
	tm.Press("ctrl+s")
	runPalette(tm, "Backup: Back Up Now")
	waitForBackups(t, s, 1)
	tm.Press("ctrl+q")
	tm.WaitExit()

	tm = s.open("a.md", harness.Launch{Cols: 160, Home: home})
	tm.WaitFor("# A")
	tm.WaitStable(600 * time.Millisecond)
	if tm.Screen().Contains("Backup paused") {
		t.Fatalf("backup paused after a restart:\n%s", tm.Screen().Text())
	}
	tm.Press("ctrl+end")
	tm.Type(" again")
	tm.Press("ctrl+s")
	runPalette(tm, "Backup: Back Up Now")
	waitForBackups(t, s, 2)
}

func waitForBackups(t *testing.T, s *sandbox, want int) {
	t.Helper()
	deadline := time.Now().Add(20 * time.Second)
	for strings.Count(s.git("log", "--format=%an|%ae"), "MDO backup|mdo@localhost") < want {
		if time.Now().After(deadline) {
			t.Fatalf("want %d backups:\n%s", want, s.git("log", "--format=%an|%s"))
		}
		time.Sleep(200 * time.Millisecond)
	}
}

func TestUJBackupStillRefusesARepoWithMoreHandCommits(t *testing.T) {
	t.Parallel()
	s := newSandbox(t)
	s.git("init", "-q")
	s.write("README.md", "# Notes\n")
	s.git("add", "-A")
	s.git("commit", "-qm", "Initial commit")
	s.write("a.md", "# A\n")
	s.git("add", "-A")
	s.git("commit", "-qm", "Add a")
	head := strings.TrimSpace(s.git("rev-parse", "HEAD"))
	tm := s.open("a.md", harness.Launch{Cols: 160})
	waitStatus(tm, "main")
	tm.WaitStable(300 * time.Millisecond)
	expectAbsent(t, "backup", paletteRows(t, tm, "backup"), "Set Up Backup")
	if got := strings.TrimSpace(s.git("rev-parse", "HEAD")); got != head {
		t.Fatalf("backup set up in a repository with people's history")
	}
}
