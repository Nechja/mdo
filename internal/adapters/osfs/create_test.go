package osfs

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"testing"
)

func TestCreateExclusiveWritesTheWholeNote(t *testing.T) {
	dir := t.TempDir()
	if err := New(dir).CreateExclusive("new.md", []byte("# New\n\nbody\n")); err != nil {
		t.Fatal(err)
	}
	if got := readBack(t, filepath.Join(dir, "new.md")); got != "# New\n\nbody\n" {
		t.Fatalf("created %q", got)
	}
}

func TestCreateExclusiveNeverTouchesAnExistingFile(t *testing.T) {
	dir := t.TempDir()
	there := filepath.Join(dir, "there.md")
	if err := os.WriteFile(there, []byte("someone else's text\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	err := New(dir).CreateExclusive("there.md", []byte("mine\n"))
	if !errors.Is(err, fs.ErrExist) {
		t.Fatalf("err %v, want ErrExist", err)
	}
	if got := readBack(t, there); got != "someone else's text\n" {
		t.Fatalf("existing file became %q", got)
	}
}

func TestCreateExclusiveRefusesADanglingLink(t *testing.T) {
	dir := t.TempDir()
	target := filepath.Join(dir, "elsewhere", "target.md")
	if err := os.Symlink(target, filepath.Join(dir, "link.md")); err != nil {
		t.Skip("symlinks unavailable:", err)
	}
	if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := New(dir).CreateExclusive("link.md", []byte("x\n")); !errors.Is(err, fs.ErrExist) {
		t.Fatalf("err %v, want ErrExist", err)
	}
	if _, err := os.Lstat(target); !errors.Is(err, fs.ErrNotExist) {
		t.Fatal("the link target was created")
	}
}
