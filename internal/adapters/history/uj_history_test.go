package history

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"mdoffice/internal/adapters/osfs"
)

func TestUJHistoryIsPrivateToTheUser(t *testing.T) {
	state := t.TempDir()
	if err := os.MkdirAll(filepath.Join(state, "history", "k1"), 0o755); err != nil {
		t.Fatal(err)
	}
	s := New(osfs.New(state), filepath.ToSlash(state))
	if err := s.Write("k1", "v1", []byte("secret diary\n")); err != nil {
		t.Fatal(err)
	}
	if err := s.Label("k1", "/notes/diary.md"); err != nil {
		t.Fatal(err)
	}
	for name, want := range map[string]os.FileMode{
		"history":           0o700,
		"history/k1":        0o700,
		"history/k1/v1.md":  0o600,
		"history/k1/origin": 0o600,
	} {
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
	if got := s.Origins()["k1"]; got != "/notes/diary.md" {
		t.Fatalf("origin %q", got)
	}
	if err := s.Drop("k1"); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(state, "history", "k1")); !os.IsNotExist(err) {
		t.Fatalf("dropped history still there: %v", err)
	}
}
