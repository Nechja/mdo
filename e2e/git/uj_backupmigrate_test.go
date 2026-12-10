package git_test

import (
	"strings"
	"testing"
	"time"

	"mdoffice/e2e/harness"
)

func backupsUnderUsersName(t *testing.T, human bool) *sandbox {
	t.Helper()
	s := newSandbox(t)
	s.git("init", "-q")
	s.write("memo.md", "# Memo\n")
	s.git("add", "-A")
	s.git("commit", "-qm", "Start backup")
	s.write("memo.md", "# Memo\n\nfirst\n")
	s.git("commit", "-qam", "backup: 2026-12-01 10:00 (memo.md)")
	if human {
		s.write("memo.md", "# Memo\n\nfirst\nedited by hand\n")
		s.git("commit", "-qam", "Tidy memo")
	}
	s.write("memo.md", "# Memo\n\nfirst\nsecond\n")
	s.git("commit", "-qam", "vault backup: 2026-12-02 10:00 (memo.md)")
	return s
}

func TestUJBackupKeepsGoingInARepoOfBackupsUnderTheUsersName(t *testing.T) {
	t.Parallel()
	s := backupsUnderUsersName(t, false)
	head := strings.TrimSpace(s.git("rev-parse", "HEAD"))
	config := gitConfig + "[plugins.git]\nauto_commit = true\nauto_commit_minutes = 0\n" + backedUp(s.dir)
	tm := s.open("memo.md", harness.Launch{Config: config, Cols: 140})
	tm.WaitFor("# Memo")
	tm.WaitFor("Backed up")
	tm.Press("ctrl+end")
	tm.Type("third")
	tm.Press("ctrl+s")
	waitGit(t, "a backup on top of the earlier ones", func() bool { return strings.TrimSpace(s.git("rev-parse", "HEAD")) != head }, tm)
	if tm.Screen().Contains("Backup is paused here") {
		t.Fatal("backup paused in a history of backups only")
	}
	if got := s.git("log", "-1", "--format=%an|%s"); !strings.HasPrefix(got, "MDO backup|backup: ") {
		t.Fatalf("new backup = %q", got)
	}
}

func TestUJBackupStaysPausedWhenTheUsersHistoryHasAHandCommit(t *testing.T) {
	t.Parallel()
	s := backupsUnderUsersName(t, true)
	head := strings.TrimSpace(s.git("rev-parse", "HEAD"))
	config := gitConfig + "[plugins.git]\nauto_commit = true\nauto_commit_minutes = 0\n" + backedUp(s.dir)
	tm := s.open("memo.md", harness.Launch{Config: config, Cols: 140})
	tm.WaitFor("# Memo")
	tm.WaitFor("Backup is paused here", 15*time.Second)
	tm.Press("ctrl+end")
	tm.Type("third")
	tm.Press("ctrl+s")
	time.Sleep(4 * time.Second)
	if got := strings.TrimSpace(s.git("rev-parse", "HEAD")); got != head {
		t.Fatalf("backed up onto a history with a hand-made commit:\n%s", s.git("log", "-3", "--format=%an|%s"))
	}
}

func TestUJBackupStaysPausedOverAHumanRootBehindManyBackupsUnderTheUsersName(t *testing.T) {
	t.Parallel()
	s := newRepo(t, map[string]string{"memo.md": "# Memo\n"})
	for i := range 210 {
		s.git("commit", "-q", "--allow-empty", "-m", "backup: 2026-12-01 "+time.Date(2026, 1, 1, i/60, i%60, 0, 0, time.UTC).Format("15:04")+" (memo.md)")
	}
	head := strings.TrimSpace(s.git("rev-parse", "HEAD"))
	config := gitConfig + "[plugins.git]\nauto_commit = true\nauto_commit_minutes = 0\n" + backedUp(s.dir)
	tm := s.open("memo.md", harness.Launch{Config: config, Cols: 140})
	tm.WaitFor("# Memo")
	tm.WaitFor("Backup is paused here", 15*time.Second)
	tm.Press("ctrl+end")
	tm.Type("third")
	tm.Press("ctrl+s")
	time.Sleep(4 * time.Second)
	if got := strings.TrimSpace(s.git("rev-parse", "HEAD")); got != head {
		t.Fatal("backed up onto a history begun by a person")
	}
}
