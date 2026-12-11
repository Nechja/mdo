package ui

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"mdoffice/internal/adapters/config"
	"mdoffice/internal/app"
	"mdoffice/internal/core/settings"
	"mdoffice/internal/plugin"
)

type rememberingPlugin struct {
	id   string
	keys []string
	host plugin.Host
}

func (p *rememberingPlugin) Manifest() plugin.Manifest {
	return plugin.Manifest{ID: p.id, Name: "Remembering", Remembers: p.keys}
}

func (p *rememberingPlugin) Activate(h plugin.Host) { p.host = h }

func configOnDisk(t *testing.T, h *harness) (string, bool) {
	t.Helper()
	data, err := os.ReadFile(h.store.Paths().ConfigFile())
	if os.IsNotExist(err) {
		return "", false
	}
	if err != nil {
		t.Fatal(err)
	}
	return string(data), true
}

func TestUnchangedSettingsAreNotSaved(t *testing.T) {
	h := newHarness(t, map[string]string{"note.md": "Some text.\n"})
	if _, written := configOnDisk(t, h); written {
		t.Fatal("starting up wrote config.toml")
	}
	if err := h.m.updateSettings(func(*settings.Settings) {}); err != nil {
		t.Fatal(err)
	}
	h.m.storeLayout(func(*settings.Settings) {})
	h.m.storeLayout(func(s *settings.Settings) { s.Sidebar.Width = h.m.settings.Sidebar.Width })
	if _, written := configOnDisk(t, h); written {
		t.Fatal("a change that changes nothing wrote config.toml")
	}
	width := h.m.settings.Editor.TabWidth + 2
	if err := h.m.updateSettings(func(s *settings.Settings) { s.Editor.TabWidth = width }); err != nil {
		t.Fatal(err)
	}
	if saved, written := configOnDisk(t, h); !written || !strings.Contains(saved, "tab_width") {
		t.Fatalf("a real change was not saved:\n%s", saved)
	}
}

func TestUnchangedSettingsAreSavedAfterAFailedSave(t *testing.T) {
	h := newHarness(t, nil)
	path := h.store.Paths().ConfigFile()
	broken := "[editor\n"
	if err := os.WriteFile(path, []byte(broken), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := h.m.updateSettings(func(s *settings.Settings) { s.Editor.TabWidth = 6 }); err == nil {
		t.Fatal("saving over a broken config.toml should fail")
	}
	if saved, _ := configOnDisk(t, h); saved != broken {
		t.Fatalf("the broken file was touched:\n%s", saved)
	}
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	if err := h.m.updateSettings(func(*settings.Settings) {}); err != nil {
		t.Fatal(err)
	}
	if saved, written := configOnDisk(t, h); !written || !strings.Contains(saved, "tab_width = 6") {
		t.Fatalf("the change that failed to save was not written on the next try:\n%s", saved)
	}
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	if err := h.m.updateSettings(func(*settings.Settings) {}); err != nil {
		t.Fatal(err)
	}
	if _, written := configOnDisk(t, h); written {
		t.Fatal("once saved, an empty change must not write again")
	}
}

func TestRememberedOptionsMoveFromConfigToSession(t *testing.T) {
	const legacy = "# kept by hand\n[plugins.memo]\nkeep = true\nrecent = [\"b.second\", \"a.first\"]\n\n[editor]\ntab_width = 3\n"
	p := &rememberingPlugin{id: "memo", keys: []string{"recent", "hint_seen"}}
	h := newHarnessWith(t, nil, func(o *Options) {
		if err := os.WriteFile(o.Store.(*config.Store).Paths().ConfigFile(), []byte(legacy), 0o600); err != nil {
			t.Fatal(err)
		}
		o.Settings, _ = o.Store.LoadSettings()
	}, p)
	if got := p.host.Memory().Strings("recent", nil); !reflect.DeepEqual(got, []string{"b.second", "a.first"}) {
		t.Fatalf("the remembered list did not come over from config.toml: %v", got)
	}
	if _, left := h.m.settings.Plugins["memo"].Options["recent"]; left {
		t.Fatal("the moved key is still among the plugin options")
	}
	if !p.host.Options().Bool("keep", false) {
		t.Fatal("a real option of the plugin was lost")
	}
	h.send(vaultReadyMsg{})
	h.m.sessionWriter.wait()
	if saved, _ := configOnDisk(t, h); saved != legacy {
		t.Fatalf("moving the key rewrote config.toml:\n%s", saved)
	}
	session, _ := h.store.LoadSession()
	if v, ok := session.Recalled("memo", "recent"); !ok || len(v.([]any)) != 2 {
		t.Fatalf("session.toml does not hold the moved list: %v", session.Memory)
	}

	p.host.Remember("recent", []string{"c.third", "b.second"})
	p.host.Remember("hint_seen", true)
	h.m.sessionWriter.wait()
	if saved, _ := configOnDisk(t, h); saved != legacy {
		t.Fatalf("remembering rewrote config.toml:\n%s", saved)
	}
	session, _ = h.store.LoadSession()
	if v, _ := session.Recalled("memo", "hint_seen"); v != true {
		t.Fatalf("session.toml lacks the remembered flag: %v", session.Memory)
	}

	if err := h.m.updateSettings(func(s *settings.Settings) { s.Editor.TabWidth = 5 }); err != nil {
		t.Fatal(err)
	}
	saved, _ := configOnDisk(t, h)
	if strings.Contains(saved, "recent") || !strings.Contains(saved, "keep = true") || !strings.Contains(saved, "tab_width = 5") {
		t.Fatalf("a real save should drop the moved key and keep everything else:\n%s", saved)
	}
}

func TestSessionMemoryWinsOverAnOldConfigKey(t *testing.T) {
	p := &rememberingPlugin{id: "memo", keys: []string{"recent"}}
	h := newHarnessWith(t, nil, func(o *Options) {
		var s settings.Session
		s.Remember("memo", "recent", []string{"newer"}, time.Now())
		if err := o.Store.SaveSession(s); err != nil {
			t.Fatal(err)
		}
		o.Settings.Plugins = map[string]settings.Plugin{"memo": {Enabled: true, Options: map[string]any{"recent": []any{"older"}}}}
	}, p)
	if got := p.host.Memory().Strings("recent", nil); !reflect.DeepEqual(got, []string{"newer"}) {
		t.Fatalf("session.toml should win over the old config key, got %v", got)
	}
	if _, left := h.m.settings.Plugins["memo"].Options["recent"]; left {
		t.Fatal("the old config key should still be dropped from memory")
	}
}

func TestWideningTheWindowDoesNotRewriteConfig(t *testing.T) {
	p := &listeningPlugin{}
	h := newHarness(t, map[string]string{"note.md": "text"}, p)
	if _, err := h.m.openPath(filepath.Join(h.root, "note.md")); err != nil {
		t.Fatal(err)
	}
	h.resize(60, 16)
	p.host.TogglePanel("listener.right")
	h.resize(60, 16)
	if !h.m.docks[plugin.DockRight].drawer {
		t.Fatal("the right dock should open as a drawer in a narrow window")
	}
	before, _ := configOnDisk(t, h)
	for _, size := range [][2]int{{120, 30}, {200, 50}, {90, 24}} {
		h.resize(size[0], size[1])
	}
	if h.m.docks[plugin.DockRight].drawer || !h.m.docks[plugin.DockRight].visible {
		t.Fatal("with room, the open drawer should become a dock")
	}
	if after, _ := configOnDisk(t, h); after != before {
		t.Fatalf("resizing rewrote config.toml:\n--- before\n%s\n--- after\n%s", before, after)
	}
}

func TestRememberingSavesOnlyMemoryToSession(t *testing.T) {
	p := &rememberingPlugin{id: "memo", keys: []string{"recent"}}
	h := newHarness(t, map[string]string{"one.md": "one", "two.md": "two"}, p)
	stored := settings.Session{}
	stored = app.SessionWithVault(stored, h.root, []app.TabSnapshot{{Path: filepath.Join(h.root, "one.md")}}, 0)
	if err := h.store.SaveSession(stored); err != nil {
		t.Fatal(err)
	}
	if _, err := h.m.openPath(filepath.Join(h.root, "two.md")); err != nil {
		t.Fatal(err)
	}
	p.host.Remember("recent", []string{"view.zen"})
	h.m.sessionWriter.wait()
	session, _ := h.store.LoadSession()
	if v, _ := session.Recalled("memo", "recent"); !reflect.DeepEqual(v, []any{"view.zen"}) {
		t.Fatalf("the remembered value is not in session.toml: %v", session.Memory)
	}
	if !reflect.DeepEqual(session.Vaults, stored.Vaults) || !reflect.DeepEqual(session.RecentFiles, stored.RecentFiles) {
		t.Fatalf("remembering a value also rewrote the open tabs:\nwant %+v\ngot  %+v", stored.Vaults, session.Vaults)
	}
}

func TestMovedKeysLeaveConfigInAFolderWithItsOwnSettings(t *testing.T) {
	const legacy = "[plugins.memo]\nlast = \"html\"\ntitle = \"Global title\"\n"
	p := &rememberingPlugin{id: "memo", keys: []string{"last"}}
	var global *config.Store
	h := newHarnessWith(t, nil, func(o *Options) {
		global = o.Store.(*config.Store)
		root := o.Workspace.Root()
		if err := os.WriteFile(filepath.Join(root, settings.FolderFile), []byte(settings.Folder{settings.FolderNotes: "notes"}.TOML()), 0o644); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(global.Paths().ConfigFile(), []byte(legacy), 0o600); err != nil {
			t.Fatal(err)
		}
		folder := config.ForFolder(global, root)
		o.Store = folder
		o.Settings, _ = folder.LoadSettings()
	}, p)
	if got := p.host.Memory().String("last", ""); got != "html" {
		t.Fatalf("the remembered value did not come over: %q", got)
	}
	if err := h.m.updateSettings(func(s *settings.Settings) { s.Editor.TabWidth = 7 }); err != nil {
		t.Fatal(err)
	}
	saved, _ := configOnDisk(t, h)
	if strings.Contains(saved, "last =") || !strings.Contains(saved, "Global title") || !strings.Contains(saved, "tab_width = 7") {
		t.Fatalf("with a .mdo present, a real save should still drop the moved key and keep the rest:\n%s", saved)
	}
}
