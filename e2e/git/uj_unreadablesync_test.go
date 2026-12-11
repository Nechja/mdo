package git_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"mdoffice/e2e/harness"
)

func TestUJSyncStopsWithEveryFileUntouchedWhenGitCannotReadMyBase(t *testing.T) {
	t.Parallel()
	s := newTeam(t, "Noor", map[string]string{"plan.md": "# Plan\n\nIntro line.\n\nEnd line.\n", "other.md": "other\n"})
	s.mateCommits("their edit", map[string]string{"plan.md": "# Plan\n\nIntro by Noor.\n\nEnd line.\n"})
	s.gitIn(s.mate, "push", "-q")
	mine := "# Plan\n\nIntro line.\n\nEnd by me.\n"
	s.write("plan.md", mine)
	s.write("other.md", "other, edited here\n")
	blob := strings.TrimSpace(s.git("rev-parse", "HEAD:plan.md"))
	object := filepath.Join(s.dir, ".git", "objects", blob[:2], blob[2:])
	if err := os.Remove(object); err != nil {
		t.Skipf("the committed copy is not a loose object here: %v", err)
	}
	head := s.git("rev-parse", "HEAD")
	tm := s.open("other.md", harness.Launch{Cols: 140})
	waitStatus(tm, "main")
	runPalette(tm, "Git: Sync")
	tm.WaitFor("git could not read plan.md")
	if got := s.read("plan.md"); got != mine {
		t.Fatalf("plan.md changed: %q", got)
	}
	if got := s.read("other.md"); got != "other, edited here\n" {
		t.Fatalf("other.md changed: %q", got)
	}
	if s.git("rev-parse", "HEAD") != head {
		t.Fatal("HEAD moved")
	}
}
