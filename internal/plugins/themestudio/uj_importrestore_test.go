package themestudio

import (
	"errors"
	"io/fs"
	"strings"
	"testing"

	"mdoffice/internal/adapters/memfs"
	"mdoffice/internal/core/theme"
	"mdoffice/internal/plugin"
	"mdoffice/internal/ports"
)

type noThemes struct{ ports.ConfigStore }

func (noThemes) LoadThemes() ([]theme.Definition, []ports.ConfigWarning) { return nil, nil }

type importHost struct {
	plugin.Host
	fs ports.FS
}

func (h importHost) FS() ports.FS              { return h.fs }
func (h importHost) SettingsPath() string      { return "/cfg/settings.toml" }
func (h importHost) Config() ports.ConfigStore { return noThemes{} }

type stuckFS struct {
	*memfs.FS
	writes int
	unread bool
}

func (f *stuckFS) WriteFile(p string, data []byte) error {
	f.writes++
	if f.writes > 1 {
		return &fs.PathError{Op: "write", Path: p, Err: errors.New("disk full")}
	}
	return f.FS.WriteFile(p, data)
}

func (f *stuckFS) ReadFile(p string) ([]byte, error) {
	if f.unread {
		return nil, &fs.PathError{Op: "read", Path: p, Err: fs.ErrPermission}
	}
	return f.FS.ReadFile(p)
}

func TestUJThemeImportSaysWhenItCouldNotPutTheOldThemeBack(t *testing.T) {
	mem := memfs.New()
	if err := mem.MkdirAll("/cfg/themes"); err != nil {
		t.Fatal(err)
	}
	mine := "id = \"dusk\"\nname = \"Crépuscule de Léa\"\n"
	if err := mem.WriteFile("/cfg/themes/dusk.toml", []byte(mine)); err != nil {
		t.Fatal(err)
	}
	fsys := &stuckFS{FS: mem}
	l := library{h: importHost{fs: fsys}}
	_, _, err := l.runImport(importPlan{id: "dusk", data: []byte("not a theme"), replaces: true})
	if err == nil || !strings.Contains(err.Error(), "put back") {
		t.Fatalf("a failed restore went unreported: %v", err)
	}
	fsys.unread = true
	if _, _, err := l.runImport(importPlan{id: "dusk", data: []byte("not a theme"), replaces: true}); err == nil || fsys.writes != 2 {
		t.Fatalf("import over a theme it could not read = %v after %d writes", err, fsys.writes)
	}
}
