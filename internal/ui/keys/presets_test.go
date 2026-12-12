package keys

import (
	"slices"
	"testing"

	"mdoffice/internal/core/settings"
)

func TestKeymapPresetLayeringAndPrecedence(t *testing.T) {
	km := NewKeymap()
	km.Bind("file.save", "ctrl+s")
	km.Bind("find.find", "ctrl+f")
	km.Bind("editor.cursor-down", "down")

	// Default layer
	if got := km.Resolve(nil, "ctrl+s", nil).Command; got != "file.save" {
		t.Fatalf("default ctrl+s = %q, want file.save", got)
	}

	// Preset layer beats defaults
	km.SetPreset(PresetBindings(settings.KeymapTheWizard))
	if got := km.Resolve(nil, "ctrl+s", nil).Command; got != "find.find" {
		t.Fatalf("wizard preset ctrl+s = %q, want find.find", got)
	}
	if r := km.Resolve(nil, "ctrl+x", nil); !r.Pending {
		t.Fatalf("wizard preset ctrl+x should start chord, got %+v", r)
	}
	if got := km.Resolve([]string{"ctrl+x"}, "ctrl+s", nil).Command; got != "file.save" {
		t.Fatalf("wizard preset ctrl+x ctrl+s = %q, want file.save", got)
	}
	if got := km.Resolve(nil, "ctrl+n", nil).Command; got != "editor.cursor-down" {
		t.Fatalf("wizard preset ctrl+n = %q, want editor.cursor-down", got)
	}

	// User overrides beat preset layer
	km.SetOverrides(map[string][]string{"file.save": {"f2"}})
	if got := km.Bindings("file.save"); !slices.Equal(got, []string{"f2"}) {
		t.Fatalf("override Bindings(file.save) = %v, want [f2]", got)
	}
	if got := km.Resolve(nil, "f2", nil).Command; got != "file.save" {
		t.Fatalf("override f2 = %q, want file.save", got)
	}
	if got := km.Resolve([]string{"ctrl+x"}, "ctrl+s", nil).Command; got != "" {
		t.Fatalf("overridden command should no longer match preset binding, got %q", got)
	}

	// Returning to MDO Basic restores defaults (while keeping user override)
	km.SetPreset(PresetBindings(settings.KeymapMDOBasic))
	if got := km.Resolve(nil, "ctrl+f", nil).Command; got != "find.find" {
		t.Fatalf("mdo-basic ctrl+f = %q, want find.find", got)
	}
	if got := km.Resolve(nil, "f2", nil).Command; got != "file.save" {
		t.Fatalf("user override should persist across preset switch, got %q", got)
	}
}

func TestPresetGlobalBindingsAreNotShadowedByEditorFormatDefaults(t *testing.T) {
	km := NewKeymap()
	km.Bind("view.toggle-sidebar", "ctrl+\\")
	km.SetRank("view.toggle-sidebar", 0) // ScopeGlobal
	km.Bind("links.forward", "alt+.")
	km.SetRank("links.forward", 0) // ScopeGlobal
	km.Bind("mdedit.bold", "ctrl+b")
	km.SetRank("mdedit.bold", 1) // ScopeEditor
	km.Bind("mdedit.italic", "alt+y", "ctrl+i")
	km.SetRank("mdedit.italic", 1) // ScopeEditor
	km.Bind("view.command-palette", "ctrl+shift+p", "f1", "ctrl+k")
	km.SetRank("view.command-palette", 0) // ScopeGlobal
	km.Bind("mdedit.strikethrough", "alt+x")
	km.SetRank("mdedit.strikethrough", 1) // ScopeEditor

	km.SetPreset(PresetBindings(settings.KeymapPrettyCool))
	if got := km.Resolve(nil, "ctrl+b", nil).Command; got != "view.toggle-sidebar" {
		t.Fatalf("pretty-cool ctrl+b = %q, want view.toggle-sidebar", got)
	}

	km.SetPreset(PresetBindings(settings.KeymapThePro))
	if got := km.Resolve(nil, "ctrl+i", nil).Command; got != "links.forward" {
		t.Fatalf("the-pro ctrl+i = %q, want links.forward", got)
	}

	km.SetPreset(PresetBindings(settings.KeymapTheWizard))
	if got := km.Resolve(nil, "alt+x", nil).Command; got != "view.command-palette" {
		t.Fatalf("the-wizard alt+x = %q, want view.command-palette", got)
	}
}

func TestAllPresetBindingsAreValidAndNormalized(t *testing.T) {
	if got := PresetBindings(settings.KeymapMDOBasic); got != nil {
		t.Fatalf("mdo-basic should return nil, got %v", got)
	}
	for _, name := range []string{settings.KeymapThePro, settings.KeymapPrettyCool, settings.KeymapTheWizard} {
		preset := PresetBindings(name)
		if len(preset) == 0 {
			t.Fatalf("preset %q is empty", name)
		}
		for id, bindings := range preset {
			if id == "" {
				t.Fatalf("preset %q has empty command ID", name)
			}
			if len(bindings) == 0 {
				t.Fatalf("preset %q command %q has no bindings", name, id)
			}
			for _, b := range bindings {
				if norm := Normalize(b); norm == "" {
					t.Fatalf("preset %q command %q has invalid binding %q", name, id, b)
				}
			}
		}
	}
}
