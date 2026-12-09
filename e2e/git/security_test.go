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

func plantedRepo(t *testing.T) (*sandbox, func() []string) {
	t.Helper()
	s := newRepo(t, map[string]string{"a.md": "first\nsecond\n", "b.txt": "bee\n"})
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
	s, ran := plantedRepo(t)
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
	s, ran := plantedRepo(t)
	head := s.git("rev-parse", "HEAD")
	tm := s.open("a.md", harness.Launch{Config: gitConfig + "[plugins.git]\nauto_commit = true\nauto_commit_minutes = 0\npull_on_open = true\n"})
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
	if got := ran(); len(got) > 0 {
		t.Fatalf("automatic backups ran repo-configured commands: %s", strings.Join(got, ", "))
	}
	if !strings.HasPrefix(s.git("log", "-1", "--format=%s"), "vault backup: ") || !strings.Contains(s.git("show", "HEAD:b.txt"), "changed for the quit commit") {
		t.Fatalf("automatic backups did not commit:\n%s", s.git("log", "--format=%s"))
	}
}
