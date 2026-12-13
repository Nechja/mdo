package ui

import (
	"testing"

	"mdoffice/internal/core/settings"
	"mdoffice/internal/plugin"
)

func TestWidgetNavigationFollowsKeymapPresets(t *testing.T) {
	presets := []struct {
		preset string
		down   string
		up     string
	}{
		{settings.KeymapMDOBasic, "down", "up"},
		{settings.KeymapPrettyCool, "down", "up"},
		{settings.KeymapThePro, "alt+j", "alt+k"},
		{settings.KeymapTheWizard, "ctrl+n", "ctrl+p"},
	}

	for _, tc := range presets {
		t.Run(tc.preset, func(t *testing.T) {
			h := newHarness(t, map[string]string{"note.md": "hello\n"})
			h.resize(100, 30)
			if err := h.m.updateSettings(func(s *settings.Settings) { s.Keymap = tc.preset }); err != nil {
				t.Fatal(err)
			}

			var accepted string
			h.m.pick(shellOwner, plugin.PickOptions{
				Title: "Test",
				Items: []plugin.PickItem{
					{Label: "first"},
					{Label: "second"},
					{Label: "third"},
				},
				OnAccept: func(it plugin.PickItem) { accepted = it.Label },
			})
			top := h.m.topOverlay()
			if top == nil {
				t.Fatal("expected picker overlay")
			}
			top.spec.Component.HandleKey(plugin.KeyEvent{Key: tc.down})
			top.spec.Component.HandleKey(plugin.KeyEvent{Key: tc.down})
			top.spec.Component.HandleKey(plugin.KeyEvent{Key: tc.up})
			top.spec.Component.HandleKey(plugin.KeyEvent{Key: "enter"})
			if accepted != "second" {
				t.Fatalf("preset %q picker accepted=%q, want second", tc.preset, accepted)
			}

			host := h.m.hostFor(shellOwner)
			host.AddMenuItems("Tools", 0,
				plugin.MenuItem{Title: "First", Run: func() {}},
				plugin.MenuItem{Title: "Second", Run: func() {}},
				plugin.MenuItem{Title: "Third", Run: func() {}},
			)
			h.m.syncMenuBar()
			_ = h.m.View()
			h.m.menuBar.Open(0)
			if !h.m.menuBar.IsOpen() {
				t.Fatal("expected menu bar to open")
			}
			start := h.m.menuBar.Menu().SelectedPath()
			h.m.menuBar.HandleKey(plugin.KeyEvent{Key: tc.down})
			afterDown := h.m.menuBar.Menu().SelectedPath()
			if len(start) == 0 || len(afterDown) == 0 || afterDown[len(afterDown)-1] == start[len(start)-1] {
				t.Fatalf("preset %q menu did not advance on %q: start=%v after=%v", tc.preset, tc.down, start, afterDown)
			}
			h.m.menuBar.HandleKey(plugin.KeyEvent{Key: tc.up})
			afterUp := h.m.menuBar.Menu().SelectedPath()
			if afterUp[len(afterUp)-1] != start[len(start)-1] {
				t.Fatalf("preset %q menu did not step back on %q: start=%v after=%v", tc.preset, tc.up, start, afterUp)
			}
			h.m.menuBar.Close()
		})
	}
}

func TestWidgetNavigationUpdatesLiveOnPresetSwitch(t *testing.T) {
	h := newHarness(t, map[string]string{"note.md": "hello\n"})
	h.resize(100, 30)

	var accepted string
	h.m.pick(shellOwner, plugin.PickOptions{
		Title: "Live",
		Items: []plugin.PickItem{
			{Label: "one"},
			{Label: "two"},
			{Label: "three"},
		},
		OnAccept: func(it plugin.PickItem) { accepted = it.Label },
	})
	top := h.m.topOverlay()
	if top == nil {
		t.Fatal("expected open picker overlay")
	}

	if err := h.m.updateSettings(func(s *settings.Settings) { s.Keymap = settings.KeymapThePro }); err != nil {
		t.Fatal(err)
	}
	top.spec.Component.HandleKey(plugin.KeyEvent{Key: "alt+j"})

	if err := h.m.updateSettings(func(s *settings.Settings) { s.Keymap = settings.KeymapTheWizard }); err != nil {
		t.Fatal(err)
	}
	top.spec.Component.HandleKey(plugin.KeyEvent{Key: "ctrl+n"})
	top.spec.Component.HandleKey(plugin.KeyEvent{Key: "enter"})

	if accepted != "three" {
		t.Fatalf("live preset switch accepted=%q, want three", accepted)
	}
}
