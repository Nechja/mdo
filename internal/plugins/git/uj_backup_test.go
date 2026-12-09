package git

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"mdoffice/internal/core/gitstate"
	"mdoffice/internal/core/ignore"
)

func TestBackupFilterKeepsOnlyNotesAndPictures(t *testing.T) {
	f := backupFilter{skip: ignore.Globs([]string{"*.pdf", "exports/", "archive/**"}), private: []string{"state/mdo"}}
	for rel, want := range map[string]bool{
		"a.md":                     true,
		"Daily/2026-01-02.MD":      true,
		"pics/cat.png":             true,
		".ssh/id_ed25519":          false,
		".config/mdo/config.toml":  false,
		".bashrc":                  false,
		"notes/.obsidian/x.md":     false,
		"exports/a.md":             false,
		"deep/exports/a.png":       false,
		"archive/old.md":           false,
		"report.pdf":               false,
		"Downloads/setup.sh":       false,
		"state/mdo/session.toml":   false,
		"state/mdo/readme.md":      false,
		"mdo.log":                  false,
		"projects/exports-plan.md": true,
	} {
		if got := f.keeps(rel); got != want {
			t.Errorf("keeps(%q) = %v, want %v", rel, got, want)
		}
	}
}

func TestCountBackupSkipsHiddenAndSkippedFolders(t *testing.T) {
	root := t.TempDir()
	for _, name := range []string{"a.md", "b.md", "pics/c.png", ".ssh/id_ed25519", ".notes/x.md", "exports/a.md", "doc.pdf", "tool.sh"} {
		full := filepath.Join(root, name)
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte("x"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	c := countBackup(root, backupFilter{skip: ignore.Globs(append(defaultAutoSkip, "exports/"))})
	if c.notes != 2 || c.pictures != 1 {
		t.Fatalf("counted %d notes, %d pictures; want 2, 1", c.notes, c.pictures)
	}
}

func TestBackupIgnoreMergesWithAnExistingFile(t *testing.T) {
	files := map[string]string{".gitignore": "build/\n.*"}
	read := func(name string) ([]byte, error) { return []byte(files[name]), nil }
	write := func(name string, data []byte) error { files[name] = string(data); return nil }
	if err := writeBackupIgnore(read, write, "", "exports"); err != nil {
		t.Fatal(err)
	}
	got := files[".gitignore"]
	if !strings.HasPrefix(got, "build/\n.*\n") {
		t.Fatalf("existing rules lost: %q", got)
	}
	for _, rule := range []string{"!.gitignore", "exports/", "mdo.log", "session.toml"} {
		if !containsLine(got, rule) {
			t.Fatalf("missing %q in %q", rule, got)
		}
	}
	if countLine(got, ".*") != 1 {
		t.Fatalf("duplicated rule: %q", got)
	}
}

func containsLine(text, line string) bool { return countLine(text, line) > 0 }

func countLine(text, line string) int {
	n := 0
	for _, l := range strings.Split(text, "\n") {
		if l == line {
			n++
		}
	}
	return n
}

func TestUJBackupTellsPeoplesHistoryFromMDOs(t *testing.T) {
	mdo := gitstate.Commit{Author: backupName, Subject: backupMessage}
	ada := gitstate.Commit{Author: "Ada", Subject: "Fix parser"}
	old := gitstate.Commit{Author: "Ada", Subject: "vault backup: 2026-01-02 03:04 (a.md)"}
	for name, c := range map[string]struct {
		commits []gitstate.Commit
		want    authorship
	}{
		"empty":  {nil, historyEmpty},
		"mdo":    {[]gitstate.Commit{mdo, old}, historyByMDO},
		"people": {[]gitstate.Commit{mdo, ada}, historyByPeople},
	} {
		if got := historyOf(c.commits); got != c.want {
			t.Errorf("%s: %v, want %v", name, got, c.want)
		}
	}
}

func TestUJBackupRefusalNamesTheBranch(t *testing.T) {
	got := codeRepoReason("~/tool/docs", "~/tool", "main")
	for _, want := range []string{"~/tool/docs", "code repository ~/tool", "onto its branch main", "stays off"} {
		if !strings.Contains(got, want) {
			t.Errorf("%q lacks %q", got, want)
		}
	}
}

type longHistory struct {
	gitstate.Repo
	recent, roots []gitstate.Commit
}

func (r longHistory) Log(context.Context, string, int) ([]gitstate.Commit, error) {
	return r.recent, nil
}

func (r longHistory) RootCommits(context.Context) ([]gitstate.Commit, error) { return r.roots, nil }

func TestUJBackupLooksAtTheFirstCommitBehindALongRunOfBackups(t *testing.T) {
	mdo := gitstate.Commit{Author: backupName, Subject: backupMessage}
	recent := slices.Repeat([]gitstate.Commit{mdo}, historyProbe)
	ada := gitstate.Commit{Author: "Ada", Subject: "Initial commit"}
	if _, got, _ := readHistory(context.Background(), longHistory{recent: recent, roots: []gitstate.Commit{ada}}); got != historyByPeople {
		t.Fatalf("history begun by a person = %v", got)
	}
	if _, got, _ := readHistory(context.Background(), longHistory{recent: recent, roots: []gitstate.Commit{mdo}}); got != historyByMDO {
		t.Fatalf("history begun by MDO = %v", got)
	}
}
