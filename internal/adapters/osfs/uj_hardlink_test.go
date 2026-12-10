//go:build unix

package osfs

import (
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
)

func fullDiskAfter(t *testing.T, budget int, temps bool) {
	t.Helper()
	saved := writeAt
	t.Cleanup(func() { writeAt = saved })
	writeAt = func(file *os.File, data []byte, offset int64) (int, error) {
		isTemp := strings.HasSuffix(file.Name(), ".tmp")
		if isTemp != temps || len(data) <= budget {
			return saved(file, data, offset)
		}
		n, _ := saved(file, data[:budget], offset)
		return n, &os.PathError{Op: "write", Path: file.Name(), Err: syscall.ENOSPC}
	}
}

func hardLinkedPair(t *testing.T, content string) (dir, a, b string) {
	t.Helper()
	dir = t.TempDir()
	a, b = filepath.Join(dir, "note.md"), filepath.Join(dir, "linked.md")
	if err := os.WriteFile(a, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Link(a, b); err != nil {
		t.Skip("hard links unsupported here")
	}
	return dir, a, b
}

func TestUJHardLinkedNoteNeverTearsOnAFullDisk(t *testing.T) {
	original := strings.Repeat("ORIGINAL sentence that must survive.\n", 40)
	grown := strings.Repeat("NEW-HEAD paragraph pasted while disk is full.\n", 120) + original
	for name, temps := range map[string]bool{"space check fails": true, "write into place fails after the check": false} {
		dir, a, b := hardLinkedPair(t, original)
		fullDiskAfter(t, len(original)+100, temps)
		err := New(dir).WriteFile("linked.md", []byte(grown))
		if err == nil {
			t.Fatalf("%s: a write that ran out of space reported success", name)
		}
		for _, p := range []string{a, b} {
			got, _ := os.ReadFile(p)
			if string(got) != original {
				t.Fatalf("%s: %s tore: %d bytes, original intact=%v", name, filepath.Base(p), len(got), string(got) == original)
			}
		}
		entries, _ := os.ReadDir(dir)
		if len(entries) != 2 {
			t.Fatalf("%s: left temp files behind: %d entries", name, len(entries))
		}
	}
}

func TestUJHardLinkedNoteStillSharesTheInodeAfterASave(t *testing.T) {
	dir, a, b := hardLinkedPair(t, "one\n")
	if err := New(dir).WriteFile("linked.md", []byte("two, longer\n")); err != nil {
		t.Fatal(err)
	}
	got, _ := os.ReadFile(a)
	if string(got) != "two, longer\n" {
		t.Fatalf("the other link did not follow: %q", got)
	}
	ai, _ := os.Stat(a)
	bi, _ := os.Stat(b)
	if !os.SameFile(ai, bi) {
		t.Fatal("the save broke the hard link")
	}
}
