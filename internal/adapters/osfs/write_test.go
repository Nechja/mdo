package osfs

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func readBack(t *testing.T, p string) string {
	t.Helper()
	data, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func TestWritingAHardlinkedNoteKeepsBothNamesTogether(t *testing.T) {
	dir := t.TempDir()
	a, b := filepath.Join(dir, "a.md"), filepath.Join(dir, "b.md")
	if err := os.WriteFile(a, []byte("old old old\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Link(a, b); err != nil {
		t.Skip("hard links unavailable:", err)
	}
	if err := New(dir).WriteFile("a.md", []byte("new\n")); err != nil {
		t.Fatal(err)
	}
	if got := readBack(t, b); got != "new\n" {
		t.Fatalf("the other name still reads %q", got)
	}
	ai, _ := os.Stat(a)
	bi, _ := os.Stat(b)
	if !os.SameFile(ai, bi) {
		t.Fatal("the save split the hard link")
	}
}

func TestWritingThroughADanglingSymlinkKeepsTheLink(t *testing.T) {
	dir := t.TempDir()
	link := filepath.Join(dir, "note.md")
	if err := os.Symlink("real/note.md", link); err != nil {
		t.Skip("symlinks unavailable:", err)
	}
	if err := os.MkdirAll(filepath.Join(dir, "real"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := New(dir).WriteFile("note.md", []byte("hello\n")); err != nil {
		t.Fatal(err)
	}
	if li, err := os.Lstat(link); err != nil || li.Mode()&os.ModeSymlink == 0 {
		t.Fatalf("the symlink was replaced: %v", err)
	}
	if got := readBack(t, filepath.Join(dir, "real", "note.md")); got != "hello\n" {
		t.Fatalf("target holds %q", got)
	}
}

func TestWritingInPlaceShrinksTheFileOnlyAfterTheNewTextIsIn(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "a.md")
	if err := os.WriteFile(p, []byte("a much longer original text\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := writeInPlace(p, []byte("short\n")); err != nil {
		t.Fatal(err)
	}
	if got := readBack(t, p); got != "short\n" {
		t.Fatalf("got %q", got)
	}
}

func TestStaleTempFilesFromAKilledSaveAreCleanedUp(t *testing.T) {
	dir := t.TempDir()
	now := time.Now()
	files := map[string]time.Time{
		".a.md.123456.tmp":   now.Add(-time.Hour),
		"sub/.b.md.987.tmp":  now.Add(-time.Hour),
		".fresh.md.42.tmp":   now.Add(-time.Minute),
		"notes.tmp":          now.Add(-time.Hour),
		".hidden.md.tmp":     now.Add(-time.Hour),
		".git/.c.md.1.tmp":   now.Add(-time.Hour),
		".plan.md.draft.tmp": now.Add(-time.Hour),
	}
	for name, mod := range files {
		p := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
		if err := os.Chtimes(p, mod, mod); err != nil {
			t.Fatal(err)
		}
	}
	if n := New(dir).RemoveStaleTemps(now); n != 2 {
		t.Fatalf("removed %d files", n)
	}
	for name := range files {
		_, err := os.Stat(filepath.Join(dir, name))
		gone := errors.Is(err, os.ErrNotExist)
		if gone != (name == ".a.md.123456.tmp" || name == "sub/.b.md.987.tmp") {
			t.Errorf("%s gone=%v", name, gone)
		}
	}
}
