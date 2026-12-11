package git_test

import (
	"path/filepath"
	"strings"
	"testing"
	"time"

	"mdoffice/e2e/harness"
	"mdoffice/e2e/rig"
)

func TestUJGitMenuAndPaletteSayGitOnce(t *testing.T) {
	t.Parallel()
	s := newRepo(t, map[string]string{"a.md": "one\ntwo\n"})
	tm := s.open("a.md", harness.Launch{})
	waitStatus(tm, "main")
	harness.ClickMenu(t, tm, "Git")
	sc := tm.WaitFor("Pull")
	if sc.Contains("Git: ") {
		t.Fatalf("Git menu repeats the prefix:\n%s", sc.Text())
	}
	tm.Press("esc")
	tm.WaitGone("Commit…")
	openGitSubmenu(t, tm, "Changes")
	sc = tm.WaitFor("Revert Change")
	for _, want := range []string{"Stage Change", "Revert Change", "Alt+Shift+S"} {
		if !sc.Contains(want) {
			t.Fatalf("Git menu lacks %q:\n%s", want, sc.Text())
		}
	}
	tm.Press("esc", "esc")
	tm.WaitGone("Commit…")
	tm.Press("f1")
	tm.WaitFor("Type a command")
	tm.Type("Git: Pull")
	sc = tm.WaitFor("Git: Pull")
	if sc.Contains("Git: Git:") {
		t.Fatalf("palette doubles the category:\n%s", sc.Text())
	}
}

func TestUJStageChangeHasAKey(t *testing.T) {
	t.Parallel()
	s := newRepo(t, map[string]string{"notes.md": notes})
	tm := s.open("notes.md", harness.Launch{})
	waitStatus(tm, "main")
	gotoLine(tm, "3")
	tm.Press("end")
	tm.Type(" staged")
	tm.Press("alt+shift+s")
	waitGit(t, "the hunk to be staged", func() bool {
		return strings.Contains(s.git("diff", "--cached"), "+alpha staged")
	}, tm)
}

func TestUJRepositoryHistoryOpensTheCommitAndCopiesTheHash(t *testing.T) {
	t.Parallel()
	s := newRepo(t, map[string]string{"a.md": "one\n"})
	s.write("b.md", "brand new line\n")
	s.git("add", "-A")
	s.git("commit", "-qm", "Add the b note")
	hash := strings.TrimSpace(s.git("rev-parse", "HEAD"))
	tm := s.open("a.md", harness.Launch{})
	waitStatus(tm, "main")
	runPalette(tm, "Git: Repository History")
	tm.WaitFor("Alt+C copies")
	tm.Type("Add the b")
	tm.WaitFor("Add the b note")
	tm.Press("enter")
	sc := tm.WaitFor("brand new line")
	if !sc.Contains("b.md") || sc.Contains("+brand new line") {
		t.Fatalf("commit view:\n%s", sc.Text())
	}
	tm.Press("esc")
	tm.WaitGone("brand new line")
	runPalette(tm, "Git: Repository History")
	tm.WaitFor("Alt+P patch")
	tm.Type("Add the b")
	tm.WaitFor("Add the b note")
	tm.Press("alt+p")
	tm.WaitFor("+brand new line")
	runPalette(tm, "Git: Repository History")
	tm.WaitFor("Alt+C copies")
	tm.Press("alt+c")
	tm.WaitFor("Copied " + hash[:7])
}

func TestUJSetUpBackupInitsCommitsCopiesAndTurnsOnAutoCommit(t *testing.T) {
	t.Parallel()
	s := newSandbox(t)
	s.write("a.md", "# A\n")
	remote := filepath.Join(s.root, "remote.git")
	s.gitIn(s.root, "init", "-q", "--bare", remote)
	tm := s.open("a.md", harness.Launch{})
	tm.WaitFor("# A")
	runPalette(tm, "Backup: Set Up Backup")
	tm.WaitFor("1 note, 0 pictures in")
	tm.Press("enter")
	tm.WaitFor("Backup is set up", 20*time.Second)
	if log := s.git("log", "--format=%s"); !strings.Contains(log, "Start backup") {
		t.Fatalf("no first commit: %q", log)
	}
	runPalette(tm, "Backup: Copy Backup to Another Place")
	tm.WaitFor("e.g. https://github.com/you/notes.git")
	tm.Type(remote)
	tm.Press("enter")
	tm.WaitFor("Your notes are copied there", 20*time.Second)
	if got := s.gitIn(s.root, "--git-dir", remote, "log", "--format=%s", "main"); !strings.Contains(got, "Start backup") {
		t.Fatalf("remote not pushed: %q", got)
	}
	waitStatus(tm, "Backed up")
	tm.Press("ctrl+end")
	tm.Type("more")
	tm.Press("ctrl+s")
	tm.Press("ctrl+q")
	tm.WaitExit()
	if log := s.git("log", "--format=%s"); strings.Count(log, "\n") < 2 {
		t.Fatalf("auto-commit did not run after setup: %q", log)
	}
}

func TestUJAutoCommitLeavesNewPDFsOutAndShowsTheLastBackup(t *testing.T) {
	t.Parallel()
	s := newBackupRepo(t, map[string]string{"a.md": "one\n"})
	tm := s.open("a.md", harness.Launch{Config: gitConfig + "[plugins.git]\nauto_commit = true\nshow_git_tools = true\n" + backedUp(s.dir) + "auto_commit_minutes = 0\n"})
	waitStatus(tm, "last backup")
	s.write("a.pdf", "%PDF-1.4\n")
	tm.Press("ctrl+end")
	tm.Type("two")
	tm.Press("ctrl+s")
	waitGit(t, "the note to be committed", func() bool {
		return strings.Contains(s.git("log", "--format=%s"), "a.md")
	}, tm)
	if files := s.git("ls-files"); strings.Contains(files, "a.pdf") {
		t.Fatalf("auto-commit took the export: %q", files)
	}
	tm.WaitForFunc("status to show a backup time", func(sc *rig.Screen) bool {
		return strings.Contains(statusLine(sc), "last backup")
	})
}
