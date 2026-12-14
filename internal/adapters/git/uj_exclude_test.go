package git

import (
	"context"
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func TestUJExcludeLocallyKeepsWhatWasThereAndLeavesNoTempFiles(t *testing.T) {
	dir, r := newRepo(t)
	exclude := filepath.Join(dir, ".git", "info", "exclude")
	mine := "# mine\n/scratch/\nnotas-privadas.md"
	write(t, exclude, mine)
	if err := os.Chmod(exclude, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := r.ExcludeLocally(context.Background(), "/exports/"); err != nil {
		t.Fatal(err)
	}
	got, _ := os.ReadFile(exclude)
	if string(got) != mine+"\n/exports/\n" {
		t.Fatalf("exclude = %q", got)
	}
	if runtime.GOOS != "windows" {
		if info, _ := os.Stat(exclude); info.Mode().Perm() != 0o600 {
			t.Fatalf("mode = %v", info.Mode().Perm())
		}
	}
	if left, _ := filepath.Glob(filepath.Join(dir, ".git", "info", ".*.tmp")); len(left) > 0 {
		t.Fatalf("temp files left: %v", left)
	}
}
