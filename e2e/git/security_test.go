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

func plantedRepo(t *testing.T, build func(testing.TB, map[string]string) *sandbox) (*sandbox, func() []string) {
	t.Helper()
	s := build(t, map[string]string{"a.md": "first\nsecond\n", "b.txt": "bee\n"})
	var markers []string
	for _, name := range []string{"fsmonitor", "clean", "smudge", "textconv", "hook", "equals"} {
		markers = append(markers, filepath.Join(s.root, "ran-"+name))
	}
	s.git("config", "core.fsmonitor", "sh -c 'touch \""+markers[0]+"\"; exit 1'")
	s.git("config", "filter.planted.clean", "sh -c 'touch \""+markers[1]+"\"; cat'")
	s.git("config", "filter.planted.smudge", "sh -c 'touch \""+markers[2]+"\"; cat'")
	s.git("config", "filter.planted.required", "true")
	s.git("config", "filter.a=b.clean", "sh -c 'touch \""+markers[5]+"\"; cat'")
	s.git("config", "diff.planted.textconv", "sh -c 'touch \""+markers[3]+"\"; cat \"$1\"' -")
	s.git("config", "core.hooksPath", filepath.Join(s.dir, "evilhooks"))
	for _, hook := range []string{"post-index-change", "pre-commit", "post-commit"} {
		s.write(filepath.Join("evilhooks", hook), "#!/bin/sh\ntouch '"+markers[4]+"'\n")
		if err := os.Chmod(filepath.Join(s.dir, "evilhooks", hook), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	s.write(".gitattributes", "*.md filter=planted diff=planted\n*.txt filter=a=b\n")
	later := time.Now().Add(time.Hour)
	for _, name := range []string{"a.md", "b.txt"} {
		if err := os.Chtimes(filepath.Join(s.dir, name), later, later); err != nil {
			t.Fatal(err)
		}
	}
	return s, func() []string {
		var ran []string
		for _, m := range markers {
			if _, err := os.Stat(m); err == nil {
				ran = append(ran, filepath.Base(m))
			}
		}
		return ran
	}
}

func TestOpeningAndBrowsingAPlantedRepoRunsNoConfiguredCommands(t *testing.T) {
	t.Parallel()
	s, ran := plantedRepo(t, newRepo)
	tm := s.open("a.md", harness.Launch{})
	waitStatus(tm, "main")
	tm.Press("ctrl+end")
	tm.Type("third")
	runPalette(tm, "Git: Toggle Blame")
	tm.WaitFor("You · uncommitted change")
	runPalette(tm, "Git: Open Changes")
	tm.WaitFor("change 1 of")
	tm.Press("esc")
	runPalette(tm, "Git: File History")
	tm.WaitFor("Initial notes")
	tm.Press("esc")
	runPalette(tm, "Git: Refresh")
	runPalette(tm, "Git: Open File at HEAD")
	tm.WaitFor("a.md @ HEAD")
	tm.Press("ctrl+q")
	tm.WaitExit()
	if got := ran(); len(got) > 0 {
		t.Fatalf("mdo ran repo-configured commands: %s", strings.Join(got, ", "))
	}
}

func TestAutomaticVaultBackupsInAPlantedRepoRunNoConfiguredCommands(t *testing.T) {
	t.Parallel()
	s, ran := plantedRepo(t, newBackupRepo)
	head := s.git("rev-parse", "HEAD")
	tm := s.open("a.md", harness.Launch{Config: gitConfig + "[plugins.git]\nauto_commit = true\nshow_git_tools = true\n" + backedUp(s.dir) + "auto_commit_minutes = 0\npull_on_open = true\n"})
	waitStatus(tm, "main")
	tm.Press("ctrl+end")
	tm.Type("third")
	tm.Press("ctrl+s")
	tm.WaitForFunc("an automatic vault commit", func(*rig.Screen) bool {
		return s.git("rev-parse", "HEAD") != head
	}, 15*time.Second)
	s.write("b.txt", "changed for the quit commit\n")
	tm.Press("ctrl+q")
	if code := tm.WaitExit(); code != 0 {
		t.Fatalf("exit %d", code)
	}
	committed := func() bool {
		return strings.HasPrefix(s.git("log", "-1", "--format=%s"), "backup: ") && strings.Contains(s.git("cat-file", "-p", "HEAD:b.txt"), "changed for the quit commit")
	}
	tick := time.NewTicker(20 * time.Millisecond)
	defer tick.Stop()
	deadline := time.After(15 * time.Second)
	for !committed() {
		select {
		case <-tick.C:
		case <-deadline:
			t.Fatalf("the quit commit never landed:\n%s", s.git("log", "--format=%s"))
		}
	}
	if got := ran(); len(got) > 0 {
		t.Fatalf("automatic backups ran repo-configured commands: %s", strings.Join(got, ", "))
	}
}

func trustedHome(t *testing.T, dirs ...string) string {
	t.Helper()
	home := t.TempDir()
	var list strings.Builder
	for _, d := range dirs {
		list.WriteString(d + "\n")
		if real, err := filepath.EvalSymlinks(d); err == nil && real != d {
			list.WriteString(real + "\n")
		}
	}
	harness.WriteFile(t, filepath.Join(home, ".config", "mdo", "code-trusted-projects"), list.String())
	return home
}

func TestAutomaticBackupsInATrustedProjectRunItsHooks(t *testing.T) {
	t.Parallel()
	s, ran := plantedRepo(t, newBackupRepo)
	head := s.git("rev-parse", "HEAD")
	tm := s.open("a.md", harness.Launch{Home: trustedHome(t, s.dir), Config: gitConfig + "[plugins.git]\nauto_commit = true\nshow_git_tools = true\n" + backedUp(s.dir)})
	waitStatus(tm, "main")
	tm.Press("ctrl+end")
	tm.Type("third")
	tm.Press("ctrl+s")
	tm.Press("ctrl+q")
	if code := tm.WaitExit(); code != 0 {
		t.Fatalf("exit %d", code)
	}
	if got := strings.Join(ran(), " "); !strings.Contains(got, "ran-hook") {
		t.Fatalf("a trusted project's commit hooks should run, ran %q", got)
	}
	if s.git("rev-parse", "HEAD") == head {
		t.Fatal("no backup commit on quit")
	}
}

func pullFixture(t *testing.T) *sandbox {
	t.Helper()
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
	s.git("config", "credential.helper", "!true")
	return s
}

func TestPullOnOpenIsSkippedWhenAnUntrustedRepoSetsRemoteCommands(t *testing.T) {
	t.Parallel()
	s := pullFixture(t)
	tm := s.open("a.md", harness.Launch{Config: gitConfig + "[plugins.git]\npull_on_open = true\n"})
	tm.WaitFor("Pull on open skipped")
	if !tm.Screen().Contains("old text") || s.read("a.md") != "old text\n" {
		t.Fatal("an untrusted repo with its own credential helper was pulled")
	}
}

func TestPullOnOpenRunsInATrustedProjectWithRemoteCommands(t *testing.T) {
	t.Parallel()
	s := pullFixture(t)
	tm := s.open("a.md", harness.Launch{Home: trustedHome(t, s.dir), Config: gitConfig + "[plugins.git]\npull_on_open = true\n"})
	tm.WaitFor("new text from the laptop")
}
