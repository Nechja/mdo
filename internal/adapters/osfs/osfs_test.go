package osfs_test

import (
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"testing"

	"mdoffice/internal/adapters/memfs/fstest"
	"mdoffice/internal/adapters/osfs"
	"mdoffice/internal/ports"
)

func TestConformance(t *testing.T) {
	fstest.Run(t, func(t *testing.T) ports.FS { return osfs.New(t.TempDir()) })
}

func TestWriteFilePreservesMode(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "secret.md")
	if err := os.WriteFile(p, []byte("old"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := osfs.New(dir).WriteFile("secret.md", []byte("new")); err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(p)
	if err != nil {
		t.Fatal(err)
	}
	if runtime.GOOS != "windows" && info.Mode().Perm() != 0o600 {
		t.Errorf("mode = %v, want 0600", info.Mode().Perm())
	}
}

func TestWriteFileKeepsSymlink(t *testing.T) {
	dir := t.TempDir()
	real := filepath.Join(dir, "real.md")
	os.WriteFile(real, []byte("old"), 0o644)
	if err := os.Symlink("real.md", filepath.Join(dir, "link.md")); err != nil {
		t.Skip("symlinks unavailable:", err)
	}
	if err := osfs.New(dir).WriteFile("link.md", []byte("new")); err != nil {
		t.Fatal(err)
	}
	if li, _ := os.Lstat(filepath.Join(dir, "link.md")); li.Mode()&fs.ModeSymlink == 0 {
		t.Error("symlink was replaced by a regular file")
	}
	if b, _ := os.ReadFile(real); string(b) != "new" {
		t.Errorf("link target holds %q", b)
	}
}

func TestWalkSurvivesSymlinkLoopsAndStaysInsideTheRoot(t *testing.T) {
	dir := t.TempDir()
	outside := t.TempDir()
	os.WriteFile(filepath.Join(outside, "ext.md"), []byte("x"), 0o644)
	os.MkdirAll(filepath.Join(dir, "a", "b"), 0o755)
	os.WriteFile(filepath.Join(dir, "a", "note.md"), []byte("x"), 0o644)
	if err := os.Symlink(dir, filepath.Join(dir, "a", "b", "up")); err != nil {
		t.Skip("symlinks unavailable:", err)
	}
	os.Symlink(filepath.Join(dir, "a"), filepath.Join(dir, "a", "self"))
	os.Symlink(outside, filepath.Join(dir, "linked"))
	os.Symlink(filepath.Join(dir, "missing"), filepath.Join(dir, "broken.md"))

	var got []string
	err := osfs.New(dir).Walk("", func(p string, _ fs.FileInfo) error {
		got = append(got, p)
		if len(got) > 100 {
			t.Fatal("walk is looping")
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"a/note.md"}; !slices.Equal(got, want) {
		t.Errorf("got %v want %v", got, want)
	}
}

func TestAbsolutePathsBypassRoot(t *testing.T) {
	root, other := t.TempDir(), t.TempDir()
	f := osfs.New(root)
	abs := filepath.ToSlash(filepath.Join(other, "x.md"))
	if err := f.WriteFile(abs, []byte("x")); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(other, "x.md")); err != nil {
		t.Errorf("absolute write landed elsewhere: %v", err)
	}
	var got []string
	f.Walk(filepath.ToSlash(other), func(p string, _ fs.FileInfo) error { got = append(got, p); return nil })
	if !slices.Equal(got, []string{abs}) {
		t.Errorf("walk of absolute root: %v", got)
	}
}
