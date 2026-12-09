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

func backupConfig(folders ...string) string {
	quoted := make([]string, len(folders))
	for i, f := range folders {
		quoted[i] = "\"" + filepath.ToSlash(f) + "\""
	}
	return gitConfig + "[plugins.git]\nauto_commit = true\nauto_commit_minutes = 0\npush_after_commit = true\nbackup_folders = [" + strings.Join(quoted, ", ") + "]\n"
}

func backedUp(folder string) string {
	return "backup_folders = [\"" + filepath.ToSlash(folder) + "\"]\n"
}

func TestUJBackupRefusesTheHomeFolder(t *testing.T) {
	t.Parallel()
	s := newSandbox(t)
	s.write("a.md", "# A\n")
	s.write(".ssh/id_ed25519", "synthetic key\n")
	s.write(".bashrc", "export X=1\n")
	tm := s.start(harness.Launch{Home: s.dir, Args: []string{".", "a.md"}})
	tm.WaitFor("# A")
	runPalette(tm, "Git: Set Up Vault Backup")
	tm.WaitFor("Pick a notes folder, not your whole home")
	if _, err := os.Stat(filepath.Join(s.dir, ".git")); err == nil {
		t.Fatal("backup set up a repository in the home folder")
	}
}

func TestUJBackupCommitsOnlyNotesAndPictures(t *testing.T) {
	t.Parallel()
	s := newSandbox(t)
	s.write("a.md", "# A\n")
	s.write("journal/b.md", "b\n")
	s.write("pics/cat.png", "png\n")
	s.write(".ssh/id_ed25519", "synthetic key\n")
	s.write(".config/mdo/config.toml", "api_key = \"synthetic\"\n")
	s.write("exports/a.html", "<p>A</p>\n")
	s.write("exports/a.md", "# A copy\n")
	s.write("manual.pdf", "%PDF-1.4\n")
	s.write("tool.sh", "echo hi\n")
	tm := s.open("a.md", harness.Launch{})
	tm.WaitFor("# A")
	runPalette(tm, "Git: Set Up Vault Backup")
	tm.WaitFor("2 notes, 1 picture in")
	tm.Press("enter")
	tm.WaitFor("Also copy your notes to another place")
	tm.Press("enter")
	tm.WaitFor("Backup is set up", 20*time.Second)
	files := strings.Fields(s.git("ls-files"))
	want := []string{".gitignore", "a.md", "journal/b.md", "pics/cat.png"}
	if strings.Join(files, " ") != strings.Join(want, " ") {
		t.Fatalf("first commit holds %v, want %v", files, want)
	}
	runPalette(tm, "Git: Turn Off Vault Backup")
	tm.WaitFor("Backup is off")
	head := s.git("rev-parse", "HEAD")
	tm.Press("ctrl+end")
	tm.Type("more")
	tm.Press("ctrl+s")
	time.Sleep(4 * time.Second)
	tm.Press("ctrl+q")
	tm.WaitExit()
	if got := s.git("rev-parse", "HEAD"); got != head {
		t.Fatalf("committed after backup was turned off:\n%s", s.git("log", "--format=%s"))
	}
}

func TestUJBackupWorksWithoutAGitIdentity(t *testing.T) {
	t.Parallel()
	s := newSandbox(t)
	harness.WriteFile(t, filepath.Join(s.root, "gitconfig"), "[user]\n\tuseConfigOnly = true\n[init]\n\tdefaultBranch = main\n[commit]\n\tgpgsign = false\n")
	s.write("a.md", "# A\n")
	tm := s.open("a.md", harness.Launch{})
	tm.WaitFor("# A")
	runPalette(tm, "Git: Set Up Vault Backup")
	tm.WaitFor("1 note, 0 pictures in")
	tm.Press("enter")
	tm.WaitFor("Also copy your notes to another place")
	tm.Press("enter")
	tm.WaitFor("Backup is set up", 20*time.Second)
	if log := s.git("log", "--format=%an %s"); !strings.Contains(log, "MDO backup Start vault backup") {
		t.Fatalf("first commit: %q", log)
	}
}

func TestUJBackupResumesAHalfMadeRepository(t *testing.T) {
	t.Parallel()
	s := newSandbox(t)
	s.write("a.md", "# A\n")
	s.write(".ssh/id_ed25519", "synthetic key\n")
	s.git("init", "-q")
	s.git("add", "-A")
	tm := s.open("a.md", harness.Launch{})
	waitStatus(tm, "main")
	runPalette(tm, "Git: Set Up Vault Backup")
	tm.WaitFor("1 note, 0 pictures in")
	tm.Press("enter")
	tm.WaitFor("Also copy your notes to another place")
	tm.Press("enter")
	tm.WaitFor("Backup is set up", 20*time.Second)
	if files := strings.Fields(s.git("ls-files")); strings.Join(files, " ") != ".gitignore a.md" {
		t.Fatalf("resumed commit holds %v", files)
	}
}

func TestUJAutoCommitLeavesAnUnrelatedRepositoryAlone(t *testing.T) {
	t.Parallel()
	s := newRepo(t, map[string]string{"README.md": "work\n"})
	remote := filepath.Join(s.root, "remote.git")
	s.gitIn(s.root, "init", "-q", "--bare", remote)
	s.git("remote", "add", "origin", remote)
	s.git("push", "-q", "-u", "origin", "main")
	head := strings.TrimSpace(s.git("rev-parse", "HEAD"))
	notes := filepath.Join(s.root, "notes")
	tm := s.open("README.md", harness.Launch{Config: backupConfig(notes)})
	waitStatus(tm, "main")
	tm.Press("ctrl+end")
	tm.Type("more work")
	tm.Press("ctrl+s")
	time.Sleep(4 * time.Second)
	if got := strings.TrimSpace(s.git("rev-parse", "HEAD")); got != head {
		t.Fatalf("auto-commit ran in an unrelated repository:\n%s", s.git("log", "--format=%s"))
	}
	runPalette(tm, "Git: Commit Vault Now")
	waitGit(t, "the explicit commit", func() bool { return strings.TrimSpace(s.git("rev-parse", "HEAD")) != head }, tm)
	time.Sleep(2 * time.Second)
	if sc := tm.Screen(); strings.Contains(statusLine(sc), "last backup") || strings.Contains(statusLine(sc), "Backed up") {
		t.Fatalf("an unrelated repository shows a backup time:\n%s", statusLine(sc))
	}
	tm.Type(" again")
	tm.Press("ctrl+s")
	tm.Press("ctrl+q")
	tm.WaitExit()
	if n := strings.Count(s.git("log", "--format=%s", head+"..HEAD"), "\n"); n != 1 {
		t.Fatalf("auto-commit ran in an unrelated repository:\n%s", s.git("log", "--format=%s"))
	}
	if got := strings.TrimSpace(s.gitIn(s.root, "--git-dir", remote, "rev-parse", "main")); got != head {
		t.Fatal("pushed from an unrelated repository")
	}
}

func TestUJCommitVaultNowNeedsARepository(t *testing.T) {
	t.Parallel()
	s := newSandbox(t)
	s.write("a.md", "# A\n")
	tm := s.open("a.md", harness.Launch{})
	tm.WaitFor("# A")
	tm.Press("f1")
	tm.WaitFor("Type a command")
	tm.Type("backup")
	sc := tm.WaitForFunc("Set Up Vault Backup in the palette", func(sc *rig.Screen) bool { return sc.Contains("Set Up Vault Backup") })
	if sc.Contains("Commit Vault Now") {
		t.Fatalf("Commit Vault Now offered outside a repository:\n%s", sc.Text())
	}
}

func TestUJBackupRefusesANotesFolderInsideAHomeRepository(t *testing.T) {
	t.Parallel()
	s := newSandbox(t)
	s.write("Notes/a.md", "# A\n")
	s.write(".ssh/id_ed25519", "synthetic key\n")
	s.git("init", "-q")
	s.git("add", "-A")
	tm := s.start(harness.Launch{Home: s.dir, Dir: filepath.Join(s.dir, "Notes"), Args: []string{".", "a.md"}})
	tm.WaitFor("# A")
	waitStatus(tm, "main")
	runPalette(tm, "Git: Set Up Vault Backup")
	tm.WaitFor("Pick a notes folder, not your whole home")
	if out, err := s.gitTry("rev-parse", "--verify", "HEAD"); err == nil {
		t.Fatalf("committed in the home repository: %s", out)
	}
}

func TestUJOldAutoCommitSettingKeepsBackingUpTheConfiguredVaultOnly(t *testing.T) {
	t.Parallel()
	s := newRepo(t, map[string]string{"a.md": "one\n"})
	head := strings.TrimSpace(s.git("rev-parse", "HEAD"))
	other := filepath.Join(s.root, "notes")
	config := gitConfig + "[vault]\nroot = \"" + filepath.ToSlash(other) + "\"\n[plugins.git]\nauto_commit = true\nauto_commit_minutes = 0\n"
	tm := s.open("a.md", harness.Launch{Config: config})
	waitStatus(tm, "main")
	tm.Press("ctrl+end")
	tm.Type("two")
	tm.Press("ctrl+s")
	time.Sleep(4 * time.Second)
	if got := strings.TrimSpace(s.git("rev-parse", "HEAD")); got != head {
		t.Fatalf("auto-committed a folder that was never set up:\n%s", s.git("log", "--format=%s"))
	}
	tm.Press("ctrl+q")
	tm.WaitExit()
	if got := strings.TrimSpace(s.git("rev-parse", "HEAD")); got != head {
		t.Fatal("quit committed a folder that was never set up")
	}
	if got := harness.ReadFile(t, filepath.Join(tm.ConfigDir(), "config.toml")); !strings.Contains(got, filepath.ToSlash(other)) || !strings.Contains(got, "backup_folders") {
		t.Fatalf("the configured vault was not kept as the backed-up folder:\n%s", got)
	}
}

func TestUJOldAutoCommitSettingStillBacksUpTheConfiguredVault(t *testing.T) {
	t.Parallel()
	s := newRepo(t, map[string]string{"a.md": "one\n"})
	head := strings.TrimSpace(s.git("rev-parse", "HEAD"))
	config := gitConfig + "[vault]\nroot = \"" + filepath.ToSlash(s.dir) + "\"\n[plugins.git]\nauto_commit = true\nauto_commit_minutes = 0\n"
	tm := s.open("a.md", harness.Launch{Config: config})
	waitStatus(tm, "main")
	tm.Press("ctrl+end")
	tm.Type("two")
	tm.Press("ctrl+s")
	waitGit(t, "the configured vault to be backed up", func() bool { return strings.TrimSpace(s.git("rev-parse", "HEAD")) != head }, tm)
}

func TestUJAutoCommitWithNoBackedUpFolderOffersToBackUpThisOne(t *testing.T) {
	t.Parallel()
	s := newRepo(t, map[string]string{"a.md": "one\n"})
	tm := s.open("a.md", harness.Launch{Config: gitConfig + "[plugins.git]\nauto_commit = true\n"})
	waitStatus(tm, "main")
	tm.WaitFor("Back Up This Folder")
}

func TestUJBackedUpNotesFolderStillOffersSetUpThisFolder(t *testing.T) {
	t.Parallel()
	s := newSandbox(t)
	s.git("init", "-q")
	s.write("memo.md", "# Memo\n")
	s.git("add", "-A")
	s.git("-c", "user.name=MDO backup", "-c", "user.email=mdo@localhost", "commit", "-qm", "Start vault backup")
	tm := s.start(harness.Launch{Config: gitConfig + "[plugins.git]\nauto_commit = true\n" + backedUp(s.dir), Cols: 140, Rows: 44})
	tm.WaitFor("Set Up This Folder…")
}
