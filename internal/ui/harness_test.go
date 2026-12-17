package ui

import (
	"os"
	"path/filepath"
	"testing"

	tea "charm.land/bubbletea/v2"

	"mdoffice/internal/adapters/clipboard"
	"mdoffice/internal/adapters/config"
	"mdoffice/internal/adapters/history"
	"mdoffice/internal/adapters/osfs"
	"mdoffice/internal/app"
	"mdoffice/internal/core/settings"
	"mdoffice/internal/core/theme"
	"mdoffice/internal/plugin"
)

type harness struct {
	t     testing.TB
	m     *Model
	root  string
	store *config.Store
}

func newHarness(t testing.TB, files map[string]string, plugins ...plugin.Plugin) *harness {
	t.Helper()
	return newHarnessWith(t, files, func(*Options) {}, plugins...)
}

func newHarnessWith(t testing.TB, files map[string]string, adjust func(*Options), plugins ...plugin.Plugin) *harness {
	t.Helper()
	root := filepath.ToSlash(t.TempDir())
	for name, content := range files {
		path := filepath.Join(root, name)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	state := t.TempDir()
	store := config.New(config.Paths{ConfigDir: state, StateDir: state})
	cfg := settings.Default()
	cfg.UI.ReducedMotion = true
	fsys := osfs.New(root)
	var m *Model
	ws := app.NewWorkspace(app.Options{FS: fsys, Root: root, StateDir: state, History: history.New(fsys, state), Settings: func() settings.Settings {
		if m == nil {
			return cfg
		}
		return m.settings
	}})
	opts := Options{
		Workspace: ws, Store: store, Settings: cfg, Themes: theme.NewRegistry(), Clipboard: clipboard.NewMemory(),
		FS: fsys, Plugins: plugins, StateDir: state, Version: "test",
	}
	adjust(&opts)
	m = New(opts)
	h := &harness{t: t, m: m, root: root, store: store}
	t.Cleanup(func() {
		m.sessionWriter.wait()
		ws.FlushRecovery()
	})
	h.send(tea.WindowSizeMsg{Width: 100, Height: 30})
	return h
}

func (h *harness) send(msg tea.Msg) {
	h.m.Update(msg)
	h.m.View()
}

func (h *harness) key(code rune, mod tea.KeyMod, text string) {
	h.send(tea.KeyPressMsg{Code: code, Mod: mod, Text: text})
}

func (h *harness) typeText(s string) {
	for _, r := range s {
		h.key(r, 0, string(r))
	}
}

func (h *harness) screen() string { return h.m.render().PlainText() }

func (h *harness) click(x, y int) {
	h.send(tea.MouseClickMsg{X: x, Y: y, Button: tea.MouseLeft})
	h.send(tea.MouseReleaseMsg{X: x, Y: y, Button: tea.MouseLeft})
}
