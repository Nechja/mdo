package builtin

import (
	"fmt"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"mdoffice/internal/adapters/clipboard"
	"mdoffice/internal/adapters/config"
	"mdoffice/internal/adapters/osfs"
	"mdoffice/internal/app"
	"mdoffice/internal/core/settings"
	"mdoffice/internal/core/theme"
	"mdoffice/internal/plugin"
	"mdoffice/internal/ui"
	"mdoffice/internal/ui/keys"
)

type spy struct{ host plugin.Host }

func (s *spy) Manifest() plugin.Manifest { return plugin.Manifest{ID: "spy", Name: "Spy"} }

func (s *spy) Activate(h plugin.Host) { s.host = h }

func fullProduct(t *testing.T) plugin.Host {
	t.Helper()
	root := filepath.ToSlash(t.TempDir())
	state := t.TempDir()
	store := config.New(config.Paths{ConfigDir: state, StateDir: state})
	cfg := settings.Default()
	fsys := osfs.New(root)
	ws := app.NewWorkspace(app.Options{FS: fsys, Root: root, StateDir: state, Settings: func() settings.Settings { return cfg }})
	s := &spy{}
	ui.New(ui.Options{
		Workspace: ws, Store: store, Settings: cfg, Themes: theme.NewRegistry(), Clipboard: clipboard.NewMemory(),
		FS: fsys, Plugins: append(Plugins(), s), StateDir: state, Version: "test",
	})
	return s.host
}

func scopeLabel(c plugin.Command) string {
	switch c.Scope {
	case plugin.ScopeEditor:
		return "editor"
	case plugin.ScopeView:
		return "view " + c.View
	}
	return "global"
}

func sameScope(a, b plugin.Command) bool {
	if a.Scope != b.Scope {
		return false
	}
	return a.Scope != plugin.ScopeView || a.View == b.View || a.View == plugin.AnyView || b.View == plugin.AnyView
}

func TestNoTwoCommandsInOneScopeShareADefaultKey(t *testing.T) {
	commands := fullProduct(t).Commands()
	byKey := map[string][]plugin.Command{}
	for _, c := range commands {
		for _, k := range c.Keys {
			byKey[keys.Normalize(k)] = append(byKey[keys.Normalize(k)], c)
		}
	}
	var clashes []string
	for key, sharing := range byKey {
		for i, a := range sharing {
			for _, b := range sharing[i+1:] {
				if sameScope(a, b) && b.Enabled == nil {
					clashes = append(clashes, fmt.Sprintf("%s: %s and %s (%s)", key, a.ID, b.ID, scopeLabel(a)))
				}
			}
		}
	}
	sort.Strings(clashes)
	if len(clashes) > 0 {
		t.Fatalf("default key bindings collide within one scope:\n%s", strings.Join(clashes, "\n"))
	}
}

func TestViewCommandsNameAViewThatExists(t *testing.T) {
	h := fullProduct(t)
	known := map[string]bool{plugin.AnyView: true}
	for _, v := range h.Views() {
		known[v.ID] = true
	}
	for _, c := range h.Commands() {
		if c.Scope == plugin.ScopeView && !known[c.View] {
			t.Errorf("%s is scoped to the unknown view %q", c.ID, c.View)
		}
	}
}
