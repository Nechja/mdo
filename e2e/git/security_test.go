package git_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"mdoffice/e2e/harness"
)

func TestOpeningAndBrowsingAPlantedRepoRunsNoConfiguredCommands(t *testing.T) {
	t.Parallel()
	s := newRepo(t, map[string]string{"a.md": "first\nsecond\n"})
	var markers []string
	for _, name := range []string{"fsmonitor", "clean", "smudge", "textconv", "hook"} {
		markers = append(markers, filepath.Join(s.root, "ran-"+name))
	}
	s.git("config", "core.fsmonitor", "sh -c 'touch \""+markers[0]+"\"; exit 1'")
	s.git("config", "filter.planted.clean", "sh -c 'touch \""+markers[1]+"\"; cat'")
	s.git("config", "filter.planted.smudge", "sh -c 'touch \""+markers[2]+"\"; cat'")
	s.git("config", "filter.planted.required", "true")
	s.git("config", "diff.planted.textconv", "sh -c 'touch \""+markers[3]+"\"; cat \"$1\"' -")
	s.git("config", "core.hooksPath", filepath.Join(s.dir, "evilhooks"))
	s.write(filepath.Join("evilhooks", "post-index-change"), "#!/bin/sh\ntouch '"+markers[4]+"'\n")
	if err := os.Chmod(filepath.Join(s.dir, "evilhooks", "post-index-change"), 0o755); err != nil {
		t.Fatal(err)
	}
	s.write(".gitattributes", "*.md filter=planted diff=planted\n")
	later := time.Now().Add(time.Hour)
	if err := os.Chtimes(filepath.Join(s.dir, "a.md"), later, later); err != nil {
		t.Fatal(err)
	}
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
	var ran []string
	for _, m := range markers {
		if _, err := os.Stat(m); err == nil {
			ran = append(ran, filepath.Base(m))
		}
	}
	if len(ran) > 0 {
		t.Fatalf("mdo ran repo-configured commands: %s", strings.Join(ran, ", "))
	}
}
