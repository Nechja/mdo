package settings

import (
	"os"
	"path/filepath"
	"testing"
)

func TestUJHomeLikeFolders(t *testing.T) {
	base := t.TempDir()
	home := filepath.Join(base, "home", "me")
	notes := filepath.Join(home, "Notes")
	if err := os.MkdirAll(notes, 0o755); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(base, "link")
	if err := os.Symlink(home, link); err != nil {
		t.Skip("symlinks unavailable:", err)
	}
	getenv := func(key string) string {
		if key == "HOME" {
			return home
		}
		return ""
	}
	for _, tc := range []struct {
		dir  string
		want bool
	}{
		{"/", true}, {base, true}, {filepath.Join(base, "home"), true}, {home, true}, {link, true}, {notes, false},
	} {
		if got := HomeLike(tc.dir, getenv); got != tc.want {
			t.Errorf("HomeLike(%s) = %v, want %v", tc.dir, got, tc.want)
		}
	}
}
