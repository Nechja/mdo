package git

import (
	"context"
	"path/filepath"
	"testing"
)

func TestUJMergeBaseAndDiffNames(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	dir := t.TempDir()
	write(t, filepath.Join(dir, "keep.md"), "one\ntwo\nthree\nfour\nfive\n")
	write(t, filepath.Join(dir, "gone.md"), "bye\n")
	sh(t, dir, "init", "-q", "-b", "main")
	sh(t, dir, "add", "-A")
	sh(t, dir, "-c", "user.name=A", "-c", "user.email=a@example.com", "commit", "-qm", "base")
	sh(t, dir, "switch", "-q", "-c", "feature")
	sh(t, dir, "mv", "keep.md", "moved.md")
	sh(t, dir, "rm", "-q", "gone.md")
	write(t, filepath.Join(dir, "new.go"), "package main\n")
	sh(t, dir, "add", "-A")
	sh(t, dir, "-c", "user.name=A", "-c", "user.email=a@example.com", "commit", "-qm", "work")
	r, err := New().Open(ctx, dir)
	if err != nil {
		t.Fatal(err)
	}
	base, err := r.MergeBase(ctx, "main", "HEAD")
	if err != nil || len(base) < 40 {
		t.Fatalf("merge-base %q %v", base, err)
	}
	files, err := r.DiffNames(ctx, base, "HEAD")
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]string{}
	for _, f := range files {
		got[f.Path] = string(f.Status) + f.Orig
	}
	if got["moved.md"] != "Rkeep.md" || got["gone.md"] != "D" || got["new.go"] != "A" || len(got) != 3 {
		t.Fatalf("files %+v", files)
	}
}
