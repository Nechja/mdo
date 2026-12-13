package git_test

import (
	"os"
	"strconv"
	"strings"
	"testing"
	"time"

	"mdoffice/e2e/harness"
)

func peoplesRepoWithBackups(t *testing.T, backups int) *sandbox {
	t.Helper()
	s := newRepo(t, map[string]string{"memo.md": "# Memo\n"})
	for i := range backups {
		s.git("-c", "user.name=MDO backup", "-c", "user.email=mdo@localhost", "commit", "-q", "--allow-empty", "-m", "backup: "+strconv.Itoa(i))
	}
	return s
}

func TestUJBackupPausedWhenTheHistoryHasPeople(t *testing.T) {
	t.Parallel()
	for name, backups := range map[string]int{"human only": 0, "human root under 210 backups": 210} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			s := peoplesRepoWithBackups(t, backups)
			head := strings.TrimSpace(s.git("rev-parse", "HEAD"))
			config := gitConfig + "[plugins.git]\nauto_commit = true\nauto_commit_minutes = 0\n" + backedUp(s.dir)
			tm := s.open("memo.md", harness.Launch{Config: config, Cols: 140})
			tm.WaitFor("# Memo")
			tm.WaitFor("Backup paused", 15*time.Second)
			tm.Press("ctrl+end")
			tm.Type("more")
			tm.Press("ctrl+s")
			time.Sleep(4 * time.Second)
			expectAbsent(t, "back up", paletteRows(t, tm, "back up now"), "Back Up Now")
			tm.Press("esc")
			runPalette(tm, "Preferences: Folders and files to skip")
			tm.WaitFor("Paused · Turn Off…")
			tm.Press("esc", "esc")
			tm.WaitGone("Paused · Turn Off…")
			tm.Press("ctrl+q")
			tm.WaitExit()
			if got := strings.TrimSpace(s.git("rev-parse", "HEAD")); got != head {
				t.Fatalf("backed up onto a history with people:\n%s", s.git("log", "-3", "--format=%an|%s"))
			}
		})
	}
}

func TestUJBackupNotOfferedInAReadOnlyFolder(t *testing.T) {
	t.Parallel()
	s := newSandbox(t)
	s.write("plan.md", "# Plan\n")
	if err := os.Chmod(s.dir, 0o555); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(s.dir, 0o755) })
	tm := s.open("plan.md", harness.Launch{Cols: 140})
	tm.WaitFor("# Plan")
	tm.WaitStable(300 * time.Millisecond)
	expectAbsent(t, "backup", paletteRows(t, tm, "backup"), "Set Up Backup")
}

func TestUJBackupIgnoresGitIdentityVariables(t *testing.T) {
	t.Parallel()
	s := newSandbox(t)
	s.write("a.md", "# A\n")
	tm := s.open("a.md", harness.Launch{Env: []string{
		"GIT_AUTHOR_NAME=Pat Other", "GIT_AUTHOR_EMAIL=pat@example.com",
		"GIT_COMMITTER_NAME=Pat Other", "GIT_COMMITTER_EMAIL=pat@example.com",
	}})
	tm.WaitFor("# A")
	runPalette(tm, "Backup: Set Up Backup")
	tm.WaitFor("1 note, 0 pictures in")
	tm.Press("enter")
	tm.WaitFor("Backup enabled", 20*time.Second)
	tm.Press("ctrl+end")
	tm.Type("more")
	tm.Press("ctrl+s")
	runPalette(tm, "Backup: Back Up Now")
	waitGit(t, "a second backup", func() bool { return strings.Count(s.git("log", "--format=%s"), "\n") == 2 }, tm)
	if log := s.git("log", "--format=%an <%ae> %cn <%ce>"); strings.Contains(log, "Pat") {
		t.Fatalf("backup commits took the identity from the environment:\n%s", log)
	}
}
