package git_test

import (
	"path/filepath"
	"strings"
	"testing"
	"time"

	"mdoffice/e2e/harness"
	"mdoffice/e2e/rig"
)

func mdoRepo(t *testing.T, files map[string]string) *sandbox {
	t.Helper()
	s := newSandbox(t)
	s.git("init", "-q")
	for name, content := range files {
		s.write(name, content)
	}
	s.git("add", "-A")
	s.git("-c", "user.name=MDO backup", "-c", "user.email=mdo@localhost", "commit", "-qm", "Start backup")
	return s
}

func menuBar(tm *rig.Term) string { return tm.Screen().Line(0) }

func TestUJBackupStaysOutOfACodeRepository(t *testing.T) {
	t.Parallel()
	s := newRepo(t, map[string]string{"README.md": "# Tool\n", "main.go": "package main\n"})
	s.git("switch", "-q", "-c", "feature")
	head := strings.TrimSpace(s.git("rev-parse", "HEAD"))
	tm := s.open("README.md", harness.Launch{Config: gitConfig + "[plugins.git]\nauto_commit = true\n"})
	waitStatus(tm, "feature")
	tm.WaitStable(250 * time.Millisecond)
	if strings.Contains(tm.Screen().Text(), "Back Up This Folder") {
		t.Fatalf("offered to back up a code repository:\n%s", tm.Screen().Text())
	}
	for _, word := range []string{"backup", "back up", "commit vault"} {
		for _, row := range paletteRows(t, tm, word) {
			for _, gone := range []string{"Set Up Backup", "Back Up Now", "Commit Vault Now", "Turn Off Backup", "Copy Backup"} {
				if strings.Contains(row, gone) {
					t.Errorf("%q offers %q in a code repository", word, row)
				}
			}
		}
	}
	tm.Press("ctrl+end")
	tm.Type("more")
	tm.Press("ctrl+s")
	tm.Press("ctrl+q")
	tm.WaitExit()
	if got := strings.TrimSpace(s.git("rev-parse", "HEAD")); got != head {
		t.Fatalf("committed onto feature:\n%s", s.git("log", "--format=%an %s"))
	}
}

func TestUJBackupStaysOutOfADocsFolderInsideACodeRepository(t *testing.T) {
	t.Parallel()
	s := newRepo(t, map[string]string{"main.go": "package main\n", "docs/guide.md": "# Guide\n"})
	tm := s.start(harness.Launch{Dir: filepath.Join(s.dir, "docs"), Args: []string{".", "guide.md"}})
	tm.WaitFor("# Guide")
	waitStatus(tm, "main")
	tm.WaitStable(250 * time.Millisecond)
	expectAbsent(t, "backup", paletteRows(t, tm, "backup"), "Set Up Backup")
}

func TestUJBackupCommitsAsMDOBackupOnly(t *testing.T) {
	t.Parallel()
	s := newSandbox(t)
	s.write("a.md", "# A\n")
	tm := s.open("a.md", harness.Launch{})
	tm.WaitFor("# A")
	runPalette(tm, "Backup: Set Up Backup")
	tm.WaitFor("1 note, 0 pictures in")
	tm.Press("enter")
	sc := tm.WaitFor("Backup enabled", 20*time.Second)
	for _, stale := range []string{"Also copy your notes", "earlier versions are kept from now on", "vault", "Vault"} {
		if sc.Contains(stale) {
			t.Errorf("setup still shows %q:\n%s", stale, sc.Text())
		}
	}
	tm.Press("ctrl+end")
	tm.Type("more")
	tm.Press("ctrl+s")
	runPalette(tm, "Backup: Back Up Now")
	waitGit(t, "a second backup", func() bool { return strings.Count(s.git("log", "--format=%s"), "\n") == 2 }, tm)
	if log := s.git("log", "--format=%an <%ae> %cn|%s"); strings.Count(log, "MDO backup <mdo@localhost> MDO backup|") != 2 || strings.Contains(log, "vault") || !strings.Contains(log, "|backup: ") || !strings.Contains(log, "|Start backup") {
		t.Fatalf("backup commits:\n%s", log)
	}
	if cfg := s.read(".git/config"); strings.Contains(cfg, "[user]") {
		t.Fatalf("backup wrote an identity into the repository:\n%s", cfg)
	}
}

func TestUJTurningBackupOffKeepsGitHiddenInAnMDOFolder(t *testing.T) {
	t.Parallel()
	s := mdoRepo(t, map[string]string{"memo.md": "# Memo\n"})
	config := gitConfig + "[plugins.git]\nauto_commit = true\nauto_commit_minutes = 0\n" + backedUp(s.dir)
	tm := s.open("memo.md", harness.Launch{Config: config, Cols: 140})
	tm.WaitFor("# Memo")
	tm.WaitForFunc("the Backup menu", func(*rig.Screen) bool { return strings.Contains(menuBar(tm), " Backup ") })
	runPalette(tm, "Backup: Turn Off Backup")
	tm.WaitFor("Backup disabled")
	tm.Press("ctrl+end")
	tm.Type("more")
	tm.Press("ctrl+s")
	tm.WaitStable(500 * time.Millisecond)
	sc := tm.Screen()
	if line := statusLine(sc); strings.Contains(line, "main") {
		t.Errorf("turning backup off shows the branch: %q", line)
	}
	if bar := menuBar(tm); strings.Contains(bar, " Git ") || !strings.Contains(bar, " Backup ") {
		t.Errorf("turning backup off brought back the Git menu: %q", bar)
	}
	if strings.Contains(sc.Text(), "memo.md M") || strings.Contains(sc.Line(2), "⎇") {
		t.Errorf("turning backup off brought back git badges or Source Control:\n%s", sc.Text())
	}
	expectAbsent(t, "commit", paletteRows(t, tm, "commit"), "Git: ")
	harness.ClickMenu(t, tm, "Backup")
	tm.WaitFor("Set Up Backup…")
}

func TestUJBackupOnlyMenuIsCalledBackup(t *testing.T) {
	t.Parallel()
	s := mdoRepo(t, map[string]string{"memo.md": "# Memo\n"})
	config := gitConfig + "[plugins.git]\nauto_commit = true\nauto_commit_minutes = 0\n" + backedUp(s.dir)
	tm := s.open("memo.md", harness.Launch{Config: config, Cols: 140})
	waitStatus(tm, "Backed up")
	tm.WaitForFunc("the Backup menu", func(*rig.Screen) bool { return strings.Contains(menuBar(tm), " Backup ") })
	if strings.Contains(menuBar(tm), " Git ") {
		t.Fatalf("a backed-up notes folder still has a Git menu: %q", menuBar(tm))
	}
	harness.ClickMenu(t, tm, "Backup")
	menu := tm.WaitFor("Back Up Now")
	for _, want := range []string{"Turn Off Backup", "Copy Backup to Another Place…"} {
		if !menu.Contains(want) {
			t.Errorf("the Backup menu lacks %q:\n%s", want, menu.Text())
		}
	}
	for _, gone := range []string{"Vault", "vault", "remote", "master"} {
		if menu.Contains(gone) {
			t.Errorf("the Backup menu says %q:\n%s", gone, menu.Text())
		}
	}
	tm.Press("esc")
	runPalette(tm, "Preferences: Folder for new notes")
	sc := tm.WaitFor("Saved in")
	for _, gone := range []string{"Vault", "vault", "remote", "Keep earlier versions of my notes"} {
		if sc.Contains(gone) {
			t.Errorf("Preferences says %q to a backup-only user:\n%s", gone, sc.Text())
		}
	}
}

func TestUJCopyBackupElsewhereSetsTheOtherPlace(t *testing.T) {
	t.Parallel()
	s := mdoRepo(t, map[string]string{"a.md": "# A\n"})
	remote := filepath.Join(s.root, "remote.git")
	s.gitIn(s.root, "init", "-q", "--bare", remote)
	tm := s.open("a.md", harness.Launch{Config: gitConfig + "[plugins.git]\nauto_commit = true\nauto_commit_minutes = 0\n" + backedUp(s.dir)})
	waitStatus(tm, "Backed up")
	runPalette(tm, "Backup: Copy Backup to Another Place")
	tm.WaitFor("e.g. https://github.com/you/notes.git")
	tm.Type(remote)
	tm.Press("enter")
	tm.WaitFor("Your notes are copied there", 20*time.Second)
	if got := s.gitIn(s.root, "--git-dir", remote, "log", "--format=%s", "main"); !strings.Contains(got, "Start backup") {
		t.Fatalf("not copied: %q", got)
	}
}
