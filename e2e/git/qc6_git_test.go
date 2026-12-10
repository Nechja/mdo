package git_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"mdoffice/e2e/harness"
	"mdoffice/internal/core/theme"
)

func slowStatusGit(t *testing.T, s *sandbox) string {
	t.Helper()
	real, err := exec.LookPath("git")
	if err != nil {
		t.Fatal(err)
	}
	bin := filepath.Join(s.root, "bin")
	harness.WriteFile(t, filepath.Join(bin, "git"), "#!/bin/sh\nfor a in \"$@\"; do [ \"$a\" = status ] && sleep 1.5; done\nexec "+real+" \"$@\"\n")
	if err := os.Chmod(filepath.Join(bin, "git"), 0o755); err != nil {
		t.Fatal(err)
	}
	return "PATH=" + bin + ":" + os.Getenv("PATH")
}

func TestQC6StagingTwoHunksBackToBackKeepsBoth(t *testing.T) {
	t.Parallel()
	s := newRepo(t, map[string]string{"notes.md": notes})
	tm := s.open("notes.md", harness.Launch{Env: []string{slowStatusGit(t, s)}})
	waitStatus(tm, "main")
	gotoLine(tm, "3")
	tm.Press("end")
	tm.Type(" one")
	gotoLine(tm, "6")
	tm.Press("end")
	tm.Type(" two")
	waitGutter(tm, "delta two", role(theme.GitModified))
	runPalette(tm, "Git: Stage Change")
	tm.WaitFor("Staged the change")
	gotoLine(tm, "3")
	runPalette(tm, "Git: Stage Change")
	waitGit(t, "the first hunk to be staged", func() bool {
		return strings.Contains(s.git("diff", "--cached"), "+alpha one")
	}, tm)
	if staged := s.git("diff", "--cached"); !strings.Contains(staged, "+delta two") {
		t.Fatalf("staging the second hunk unstaged the first:\n%s", staged)
	}
}

func TestQC6RevertRightAfterStagingKeepsTheStagedText(t *testing.T) {
	t.Parallel()
	s := newRepo(t, map[string]string{"notes.md": notes})
	tm := s.open("notes.md", harness.Launch{Env: []string{slowStatusGit(t, s)}})
	waitStatus(tm, "main")
	gotoLine(tm, "6")
	tm.Press("end")
	tm.Type(" two")
	waitGutter(tm, "delta two", role(theme.GitModified))
	runPalette(tm, "Git: Stage Change")
	tm.WaitFor("Staged the change")
	runPalette(tm, "Git: Revert Change")
	tm.WaitFor("No change on this line")
	if !tm.Screen().Contains("delta two") {
		t.Fatalf("revert undid a staged change:\n%s", tm.Screen().Text())
	}
}

func TestQC6DiscardAllNeverDeletesANestedRepository(t *testing.T) {
	t.Parallel()
	s := newRepo(t, map[string]string{"a.md": "a\n"})
	inner := filepath.Join(s.dir, "inner")
	harness.WriteFile(t, filepath.Join(inner, "work.md"), "years of history\n")
	s.gitIn(inner, "init", "-q")
	s.gitIn(inner, "add", ".")
	s.gitIn(inner, "commit", "-qm", "inner work")
	s.write("a.md", "changed\n")
	tm := s.open("a.md", harness.Launch{})
	waitStatus(tm, "main ●2")
	runPalette(tm, "Git: Discard All Changes…")
	tm.WaitFor("This cannot be undone")
	clickLast(tm, "Discard")
	waitGit(t, "a.md restored", func() bool { return s.read("a.md") == "a\n" }, tm)
	if _, err := os.Stat(filepath.Join(inner, ".git")); err != nil {
		t.Fatalf("discard deleted a nested repository: %v", err)
	}
}

func TestQC6AutoCommitDoesNotCommitOntoADetachedHead(t *testing.T) {
	t.Parallel()
	s := newBackupRepo(t, map[string]string{"a.md": "a\n"})
	s.write("a.md", "b\n")
	s.git("commit", "-qam", "second")
	s.git("switch", "-q", "--detach", "HEAD~1")
	head := s.git("rev-parse", "HEAD")
	tm := s.open("a.md", harness.Launch{Config: gitConfig + "[plugins.git]\nauto_commit = true\nshow_git_tools = true\n" + backedUp(s.dir) + "auto_commit_minutes = 0\n"})
	waitStatus(tm, "detached")
	tm.Press("ctrl+end")
	tm.Type("notes written while looking at history")
	tm.Press("ctrl+s")
	tm.WaitFor("Not backed up", 15*time.Second)
	if s.git("rev-parse", "HEAD") != head {
		t.Fatal("auto-commit committed onto a detached HEAD")
	}
}

func TestQC6ACommitMessageStartingWithAHashIsKept(t *testing.T) {
	t.Parallel()
	s := newRepo(t, map[string]string{"a.md": "a\n"})
	s.write("a.md", "b\n")
	s.git("add", ".")
	tm := s.open("a.md", harness.Launch{})
	waitStatus(tm, "main ●1")
	openPanel(tm)
	tm.Type("#42 fix the typo")
	tm.Press("enter")
	tm.WaitFor("Committed.")
	if got := strings.TrimSpace(s.git("log", "-1", "--format=%s")); got != "#42 fix the typo" {
		t.Fatalf("commit subject = %q", got)
	}
}

func TestQC6StagingAHunkKeepsOtherLinesEndingsInAMixedFile(t *testing.T) {
	t.Parallel()
	s := newRepo(t, map[string]string{"mixed.md": "head\r\nalpha\nbeta\ngamma\n"})
	tm := s.open("mixed.md", harness.Launch{})
	waitStatus(tm, "main")
	gotoLine(tm, "4")
	tm.Press("end")
	tm.Type("!")
	waitGutter(tm, "gamma!", role(theme.GitModified))
	runPalette(tm, "Git: Stage Change")
	tm.WaitFor("Staged the change")
	if got := s.git("show", ":mixed.md"); got != "head\r\nalpha\nbeta\ngamma!\n" {
		t.Fatalf("staged %q", got)
	}
}

func TestQC6AutoCommitOfAVaultInsideABiggerRepoCommitsOnlyTheVault(t *testing.T) {
	t.Parallel()
	s := newBackupRepo(t, map[string]string{"notes/a.md": "a\n", "app/main.go": "package main\n"})
	s.write("app/main.go", "package main\n\nfunc halfDone() {\n")
	s.git("add", "app/main.go")
	s.write("app/secret.env", "TOKEN=synthetic\n")
	head := s.git("rev-parse", "HEAD")
	tm := s.start(harness.Launch{Dir: filepath.Join(s.dir, "notes"), Args: []string{".", "a.md"}, Config: gitConfig + "[plugins.git]\nauto_commit = true\nshow_git_tools = true\n" + backedUp(filepath.Join(s.dir, "notes")) + "auto_commit_minutes = 0\n"})
	tm.WaitFor("a.md")
	waitStatus(tm, "main")
	tm.Press("ctrl+end")
	tm.Type("more notes")
	tm.Press("ctrl+s")
	waitGit(t, "the vault backup commit", func() bool { return s.git("rev-parse", "HEAD") != head }, tm)
	files := s.git("show", "--name-only", "--format=", "HEAD")
	if strings.TrimSpace(files) != "notes/a.md" {
		t.Fatalf("the vault backup committed files outside the vault:\n%s", files)
	}
	if !strings.Contains(s.git("diff", "--cached", "--name-only"), "app/main.go") {
		t.Fatal("the user's staged work outside the vault was unstaged")
	}
}
