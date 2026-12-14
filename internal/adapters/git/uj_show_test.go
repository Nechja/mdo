package git

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"mdoffice/internal/core/gitstate"
)

func TestUJShowTellsAMissingFileFromAGitFailure(t *testing.T) {
	dir, r := newRepo(t)
	ctx := context.Background()
	write(t, filepath.Join(dir, "notas", "año nuevo.md"), "")
	bracketName := "[draft]*.md"
	if runtime.GOOS == "windows" {
		bracketName = "[draft].md"
	}
	write(t, filepath.Join(dir, bracketName), "brackets\n")
	sh(t, dir, "add", ".")
	sh(t, dir, "commit", "-qm", "more")
	for _, c := range []struct{ rev, path, want string }{
		{"HEAD", "a.md", "one\ntwo\nthree\n"},
		{"HEAD", "notas/año nuevo.md", ""},
		{"", bracketName, "brackets\n"},
	} {
		got, err := r.Show(ctx, c.rev, c.path)
		if err != nil || string(got) != c.want {
			t.Fatalf("Show(%q, %q) = %q, %v", c.rev, c.path, got, err)
		}
	}
	for _, c := range []struct{ rev, path string }{
		{"HEAD", "gone.md"},
		{"HEAD", "notas/otro.md"},
		{"", "gone.md"},
		{"", "[draft]x.md"},
		{"HEAD~1", "notas/año nuevo.md"},
	} {
		if _, err := r.Show(ctx, c.rev, c.path); !errors.Is(err, gitstate.ErrNotInRevision) {
			t.Fatalf("Show(%q, %q) = %v, want not in revision", c.rev, c.path, err)
		}
	}
	if _, err := r.Show(ctx, "HEAD", "notas"); err == nil || errors.Is(err, gitstate.ErrNotInRevision) {
		t.Fatalf("a folder read as a file = %v", err)
	}
	if _, err := r.Show(ctx, "no-such-branch", "a.md"); err == nil || errors.Is(err, gitstate.ErrNotInRevision) {
		t.Fatalf("an unknown revision = %v, want a real error", err)
	}
	for _, c := range []struct{ rev, path string }{{"HEAD", "a.md"}, {"", "a.md"}, {"", bracketName}, {"HEAD", "notas/año nuevo.md"}} {
		if r.absent(ctx, c.rev, c.path) {
			t.Fatalf("%q in %q reads as absent", c.path, c.rev)
		}
	}
	write(t, filepath.Join(dir, "staged.md"), "staged only\n")
	sh(t, dir, "add", "staged.md")
	staged := strings.TrimSpace(sh(t, dir, "rev-parse", ":staged.md"))
	if err := os.Remove(filepath.Join(dir, ".git", "objects", staged[:2], staged[2:])); err != nil {
		t.Fatal(err)
	}
	if _, err := r.Show(ctx, "", "staged.md"); err == nil || errors.Is(err, gitstate.ErrNotInRevision) {
		t.Fatalf("a missing staged object = %v, want a real error", err)
	}
	blob := strings.TrimSpace(sh(t, dir, "rev-parse", "HEAD:a.md"))
	object := filepath.Join(dir, ".git", "objects", blob[:2], blob[2:])
	if err := os.Chmod(object, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(object, []byte("corrupt"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := r.Show(ctx, "HEAD", "a.md"); err == nil || errors.Is(err, gitstate.ErrNotInRevision) {
		t.Fatalf("a corrupt object = %v, want a real error", err)
	}
}
