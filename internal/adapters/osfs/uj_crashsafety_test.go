//go:build unix

package osfs

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"
)

func TestUJFailedRollbackLeavesARecoverableCopyAndSaysWhere(t *testing.T) {
	original := strings.Repeat("Línea original que debe sobrevivir.\n", 30)
	for _, c := range []struct {
		name     string
		readOnly bool
	}{
		{"copy beside the note", false},
		{"copy in the temp folder", true},
	} {
		t.Run(c.name, func(t *testing.T) {
			if c.readOnly && os.Geteuid() == 0 {
				t.Skip("root ignores folder permissions")
			}
			spare := t.TempDir()
			t.Setenv("TMPDIR", spare)
			dir, a, _ := hardLinkedPair(t, original)
			saved := writeAt
			t.Cleanup(func() { writeAt = saved })
			calls := 0
			writeAt = func(file *os.File, data []byte, offset int64) (int, error) {
				if strings.HasSuffix(file.Name(), ".tmp") {
					return saved(file, data, offset)
				}
				calls++
				if calls == 1 {
					n, _ := saved(file, data[:len(data)/3], offset)
					return n, &os.PathError{Op: "write", Path: file.Name(), Err: syscall.EIO}
				}
				return 0, &os.PathError{Op: "write", Path: file.Name(), Err: syscall.EIO}
			}
			if c.readOnly {
				if err := os.Chmod(dir, 0o555); err != nil {
					t.Fatal(err)
				}
				t.Cleanup(func() { os.Chmod(dir, 0o755) })
			}
			err := New(dir).WriteFile("note.md", []byte(strings.Repeat("Texto nuevo.\n", 60)))
			if err == nil || !strings.Contains(err.Error(), "earlier text is in") {
				t.Fatalf("a failed rollback was not reported with its copy: %v", err)
			}
			where := dir
			if c.readOnly {
				where = spare
			}
			copies, _ := filepath.Glob(filepath.Join(where, "note.md.before-write-*"))
			if len(copies) != 1 {
				t.Fatalf("copies in %s: %v", where, copies)
			}
			if !strings.Contains(err.Error(), copies[0]) {
				t.Fatalf("the error does not name the copy %s: %v", copies[0], err)
			}
			got, _ := os.ReadFile(copies[0])
			if string(got) != original {
				t.Fatalf("the copy does not hold the earlier text: %q", got)
			}
			if staleTempName(filepath.Base(copies[0])) {
				t.Fatal("the copy would be swept as a stale temp file")
			}
			if torn, _ := os.ReadFile(a); string(torn) == original {
				t.Fatal("the scene did not tear the file")
			}
		})
	}
}

func TestUJCrashBetweenTempWriteAndRenameLeavesTheNoteIntact(t *testing.T) {
	dir := t.TempDir()
	note := filepath.Join(dir, "Plan für Montag.md")
	if err := os.WriteFile(note, []byte("before\n"), 0o640); err != nil {
		t.Fatal(err)
	}
	saved := renameTemp
	t.Cleanup(func() { renameTemp = saved })
	var leftover string
	renameTemp = func(from, to string) error {
		leftover = filepath.Join(filepath.Dir(from), "."+filepath.Base(to)+".424242.tmp")
		if err := os.Link(from, leftover); err != nil {
			return err
		}
		return errors.New("power lost")
	}
	fsys := New(dir)
	if err := fsys.WriteFile(filepath.Base(note), []byte("after\n")); err == nil {
		t.Fatal("a write that never renamed reported success")
	}
	if got, _ := os.ReadFile(note); string(got) != "before\n" {
		t.Fatalf("the note changed before the rename: %q", got)
	}
	if got, _ := os.ReadFile(leftover); string(got) != "after\n" {
		t.Fatalf("scene: leftover temp holds %q", got)
	}
	renameTemp = saved
	if err := fsys.WriteFile(filepath.Base(note), []byte("after\n")); err != nil {
		t.Fatal(err)
	}
	info, _ := os.Stat(note)
	if got, _ := os.ReadFile(note); string(got) != "after\n" || info.Mode().Perm() != 0o640 {
		t.Fatalf("the retry = %q mode %v", got, info.Mode().Perm())
	}
	if n := fsys.RemoveStaleTemps(time.Now().Add(staleTempAge + time.Minute)); n != 1 {
		t.Fatalf("stale temps removed = %d", n)
	}
	if _, err := os.Stat(leftover); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("the leftover temp is still there")
	}
	if got, _ := os.ReadFile(note); string(got) != "after\n" {
		t.Fatalf("sweeping temps touched the note: %q", got)
	}
}
