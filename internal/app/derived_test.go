package app

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"mdoffice/internal/adapters/osfs"
)

func TestDerivedWritesStayInsideTheVault(t *testing.T) {
	base := t.TempDir()
	vault, outside := filepath.Join(base, "vault"), filepath.Join(base, "outside")
	for _, d := range []string{filepath.Join(vault, "notes"), outside} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	links := map[string]string{
		"escape":            outside,
		"inside":            filepath.Join(vault, "notes"),
		"notes/dangling.md": filepath.Join(outside, "new.md"),
		"notes/relative.md": "../../outside/rel.md",
	}
	for name, target := range links {
		if err := os.Symlink(target, filepath.Join(vault, name)); err != nil {
			t.Skip("symlinks unavailable:", err)
		}
	}
	w := NewWorkspace(Options{FS: osfs.New(vault), Root: vault})
	for p, ok := range map[string]bool{
		"notes/new.md":                   true,
		"fresh/deeper/today.md":          true,
		"inside/via-link.md":             true,
		"escape/new.md":                  false,
		"escape/deeper/x.md":             false,
		"notes/dangling.md":              false,
		"notes/relative.md":              false,
		"../outside/x.md":                false,
		filepath.Join(outside, "abs.md"): false,
	} {
		err := w.CheckDerivedWrite(p)
		if ok != (err == nil) || (!ok && !errors.Is(err, ErrOutsideVault)) {
			t.Errorf("CheckDerivedWrite(%q) = %v, want allowed %v", p, err, ok)
		}
	}
}
