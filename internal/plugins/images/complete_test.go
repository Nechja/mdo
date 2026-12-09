package images

import (
	"path/filepath"
	"slices"
	"testing"

	"mdoffice/internal/adapters/memfs"
	"mdoffice/internal/plugin"
	"mdoffice/internal/ports"
)

type pathHost struct {
	plugin.Host
	fs ports.FS
}

func (h pathHost) FS() ports.FS      { return h.fs }
func (h pathHost) VaultRoot() string { return "/vault" }

func completer(t testing.TB) *Plugin {
	files := memfs.New()
	for _, f := range []string{"/vault/pics/a.png", "/vault/pics/b.txt", "/vault/.hidden/c.png", "/home/me/Pictures/d.png"} {
		if err := files.MkdirAll(filepath.Dir(f)); err != nil {
			t.Fatal(err)
		}
		if err := files.WriteFile(f, []byte("x")); err != nil {
			t.Fatal(err)
		}
	}
	p := New()
	p.h = pathHost{fs: files}
	p.getenv = func(key string) string {
		if key == "HOME" {
			return "/home/me"
		}
		return ""
	}
	return p
}

func TestPathCompletionKeepsWhatWasTyped(t *testing.T) {
	p := completer(t)
	cases := map[string][]string{
		"pics/":       {"pics/a.png"},
		"pic":         {"pics/"},
		"~/Pictures/": {"~/Pictures/d.png"},
		"~/Pic":       {"~/Pictures/"},
		"":            {"~/Pictures/"},
		"~":           {"~/Pictures/"},
		"/vault/pi":   {"/vault/pics/"},
	}
	for typed, want := range cases {
		if got := p.completePath(typed); !slices.Equal(got, want) {
			t.Errorf("completePath(%q) = %q, want %q", typed, got, want)
		}
	}
}

func FuzzPathCompletionNeverPanics(f *testing.F) {
	for _, seed := range []string{"", "~", "~/", ".", "./", "..", "../", "/", "//", "pics/", "~x", " ~/ ", "a/b/../"} {
		f.Add(seed)
	}
	p := completer(f)
	f.Fuzz(func(t *testing.T, typed string) {
		p.completePath(typed)
	})
}
