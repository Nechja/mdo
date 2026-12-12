package ui

import (
	"testing"

	"mdoffice/internal/core/settings"
)

func TestKeymapPresetsSwitchLiveAndRespectUserOverrides(t *testing.T) {
	p := &listeningPlugin{}
	h := newHarness(t, map[string]string{"note.md": "hello world\nsecond line\n"}, p)
	h.resize(100, 30)
	if _, err := h.m.openPath(h.m.absPath("note.md")); err != nil {
		t.Fatal(err)
	}

	// Switch to The Pro (Vim-inspired): alt+j moves down.
	if err := h.m.updateSettings(func(s *settings.Settings) { s.Keymap = settings.KeymapThePro }); err != nil {
		t.Fatal(err)
	}
	if got := h.m.keymap.Resolve(nil, "alt+j", h.m.commandActive).Command; got != "editor.cursor-down" {
		t.Fatalf("the-pro alt+j = %q, want editor.cursor-down", got)
	}
	if got := h.m.keymap.Resolve(nil, "ctrl+d", h.m.commandActive).Command; got != "editor.cursor-page-down" {
		t.Fatalf("the-pro ctrl+d = %q, want editor.cursor-page-down", got)
	}
	if got := h.m.keymap.Resolve(nil, "ctrl+r", nil).Command; got != "editor.redo" {
		t.Fatalf("the-pro ctrl+r = %q, want editor.redo", got)
	}

	// Switch to The Wizard (Emacs-inspired): ctrl+n moves down, ctrl+a goes to line start,
	// and alt+f is shadowed by cursor-word-right so File menu mnemonic moves off 'f'.
	if err := h.m.updateSettings(func(s *settings.Settings) { s.Keymap = settings.KeymapTheWizard }); err != nil {
		t.Fatal(err)
	}
	if got := h.m.keymap.Resolve(nil, "ctrl+n", h.m.commandActive).Command; got != "editor.cursor-down" {
		t.Fatalf("the-wizard ctrl+n = %q, want editor.cursor-down", got)
	}
	if got := h.m.keymap.Resolve(nil, "ctrl+a", h.m.commandActive).Command; got != "editor.cursor-line-start" {
		t.Fatalf("the-wizard ctrl+a = %q, want editor.cursor-line-start", got)
	}
	if title, ok := h.m.menuBar.MnemonicTitle('f'); ok && title == "File" {
		t.Fatalf("the-wizard shadows alt+f, so File menu must not keep 'f' mnemonic")
	}

	// User override beats active preset.
	if err := h.m.updateSettings(func(s *settings.Settings) {
		s.Keybindings = map[string][]string{"editor.cursor-down": {"alt+shift+j"}}
	}); err != nil {
		t.Fatal(err)
	}
	if got := h.m.keymap.Resolve(nil, "alt+shift+j", h.m.commandActive).Command; got != "editor.cursor-down" {
		t.Fatalf("user override alt+shift+j = %q, want editor.cursor-down", got)
	}
	if got := h.m.keymap.Resolve(nil, "ctrl+n", h.m.commandActive).Command; got == "editor.cursor-down" {
		t.Fatalf("preset binding ctrl+n should be superseded by user override")
	}

	// Switch back to MDO Basic (clearing override): default bindings return.
	if err := h.m.updateSettings(func(s *settings.Settings) {
		s.Keymap = settings.KeymapMDOBasic
		s.Keybindings = nil
	}); err != nil {
		t.Fatal(err)
	}
	if got := h.m.keymap.Resolve(nil, "ctrl+a", h.m.commandActive).Command; got != "editor.select-all" {
		t.Fatalf("mdo-basic ctrl+a = %q, want editor.select-all", got)
	}
}
