package history

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"mdoffice/internal/adapters/osfs"
	"mdoffice/internal/ports"
)

type noChmod struct {
	ports.FS
	private interface {
		MkdirPrivate(string) error
		WritePrivate(string, []byte) error
	}
}

func (f noChmod) MkdirPrivate(p string) error           { return f.private.MkdirPrivate(p) }
func (f noChmod) WritePrivate(p string, d []byte) error { return f.private.WritePrivate(p, d) }
func (f noChmod) RenameNoReplace(from, to string) error {
	return ports.RenameNoReplace(f.FS, from, to)
}

func TestUJHistoryFilesArePrivateFromTheStart(t *testing.T) {
	state := t.TempDir()
	o := osfs.New(state)
	s := New(noChmod{FS: o, private: o}, filepath.ToSlash(state))
	if err := s.Write("k1", "v1", []byte("secret\n")); err != nil {
		t.Fatal(err)
	}
	if err := s.Move("k1", "k2"); err != nil {
		t.Fatal(err)
	}
	for name, want := range map[string]os.FileMode{"history": 0o700, "history/k2": 0o700, "history/k2/v1.md": 0o600} {
		info, err := os.Stat(filepath.Join(state, name))
		if err != nil {
			t.Fatal(err)
		}
		if runtime.GOOS != "windows" {
			if got := info.Mode().Perm(); got != want {
				t.Errorf("%s is %o, want %o", name, got, want)
			}
		}
	}
}

type failingPrivate struct{ ports.FS }

func (failingPrivate) MkdirPrivate(string) error         { return errors.New("chmod refused") }
func (failingPrivate) WritePrivate(string, []byte) error { return nil }

func TestUJHistoryWriteFailsWhenItCannotBePrivate(t *testing.T) {
	state := t.TempDir()
	s := New(failingPrivate{osfs.New(state)}, filepath.ToSlash(state))
	if err := s.Write("k1", "v1", []byte("secret\n")); err == nil {
		t.Fatal("history written into a folder that could not be made private")
	}
}
