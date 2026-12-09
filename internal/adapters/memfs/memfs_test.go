package memfs_test

import (
	"testing"

	"mdoffice/internal/adapters/memfs"
	"mdoffice/internal/adapters/memfs/fstest"
	"mdoffice/internal/ports"
)

func TestConformance(t *testing.T) {
	fstest.Run(t, func(*testing.T) ports.FS { return memfs.New() })
}

func TestPathSpellingsNameTheSameFile(t *testing.T) {
	f := memfs.FromMap(map[string]string{"a/b.md": "x"})
	for _, p := range []string{"/a/b.md", "./a/b.md", "a/../a/b.md", "../a/b.md"} {
		if b, err := f.ReadFile(p); err != nil || string(b) != "x" {
			t.Errorf("ReadFile(%q) = %q, %v", p, b, err)
		}
	}
}
