package settingsui

import (
	"mdoffice/internal/plugin"
	"reflect"
	"slices"
	"strings"
	"testing"

	"mdoffice/internal/core/settings"
)

func fieldByKey(t *testing.T, key string) *field {
	t.Helper()
	for _, f := range discoverFields() {
		if f.key == key {
			return f
		}
	}
	t.Fatalf("no field %q", key)
	return nil
}

func TestEveryKnownKeyIsARealSettingOnAPage(t *testing.T) {
	fields := discoverFields()
	seen := map[string]bool{}
	for _, f := range fields {
		seen[f.key] = true
		if !slices.Contains(pageOrder, f.page) {
			t.Errorf("%s is on unknown page %q", f.key, f.page)
		}
	}
	for _, m := range known {
		if !seen[m.key] {
			t.Errorf("metadata for %q matches no field of settings.Settings", m.key)
		}
	}
	for _, key := range []string{"version", "keybindings", "plugins"} {
		if seen[key] {
			t.Errorf("%s must not be offered as a plain field", key)
		}
	}
}

func TestFieldsRoundTripThroughSettings(t *testing.T) {
	s := settings.Default()
	fieldByKey(t, "editor.tab_width").set(&s, 7)
	fieldByKey(t, "grammar.model").set(&s, "phi4")
	fieldByKey(t, "vault.ignore").set(&s, []string{"a/**"})
	fieldByKey(t, "ui.cursor_blink").set(&s, false)
	if s.Editor.TabWidth != 7 || s.Grammar.Model != "phi4" || !reflect.DeepEqual(s.Vault.Ignore, []string{"a/**"}) || s.UI.CursorBlink {
		t.Fatalf("set did not reach the struct: %+v", s)
	}
	if fieldByKey(t, "editor.tab_width").isDefault(s) || !fieldByKey(t, "editor.soft_wrap").isDefault(s) {
		t.Fatal("isDefault disagrees with the values")
	}
	if defaults := settings.Default(); len(defaults.Vault.Ignore) == 1 {
		t.Fatal("setting a list aliased the default slice")
	}
}

func TestWrapColumnSteppingSkipsTheForbiddenGap(t *testing.T) {
	f := fieldByKey(t, "editor.wrap_column")
	steps := []struct{ from, direction, want int }{
		{0, 1, 20}, {20, -1, 0}, {0, -1, 0}, {20, 1, 25}, {400, 1, 400}, {22, -1, 0},
	}
	for _, s := range steps {
		if got := f.step(s.from, s.direction); got != s.want {
			t.Errorf("step(%d, %d) = %d, want %d", s.from, s.direction, got, s.want)
		}
	}
	width := fieldByKey(t, "editor.tab_width")
	if width.step(1, -1) != 1 || width.step(16, 1) != 16 {
		t.Error("tab width steps outside 1..16")
	}
}

func TestSteppedValuesNeverNeedRepair(t *testing.T) {
	for _, f := range discoverFields() {
		if f.kind != fieldInt {
			continue
		}
		s := settings.Default()
		value := f.get(s).(int)
		for _, direction := range []int{-1, 1} {
			for range 3000 {
				value = f.step(value, direction)
				if note := validationNote(s, f, value); note != "" {
					t.Fatalf("%s stepped to %d which Validate repairs: %s", f.key, value, note)
				}
			}
		}
	}
}

func TestParseListAndNumbers(t *testing.T) {
	list, _ := fieldByKey(t, "vault.ignore").parse(" a/** ,, b ,")
	if !reflect.DeepEqual(list, []string{"a/**", "b"}) {
		t.Fatalf("list = %#v", list)
	}
	if _, problem := fieldByKey(t, "editor.tab_width").parse("4x"); problem == "" {
		t.Fatal("4x parsed as a number")
	}
}

func TestValidationNoteOnlyReportsTheEditedKey(t *testing.T) {
	s := settings.Default()
	s.Autosave.Mode = "bogus"
	note := validationNote(s, fieldByKey(t, "editor.tab_width"), 99)
	if !strings.Contains(note, "editor.tab_width = 99") || strings.Contains(note, "autosave") {
		t.Fatalf("note = %q", note)
	}
	if validationNote(s, fieldByKey(t, "editor.tab_width"), 8) != "" {
		t.Fatal("a valid value produced a note")
	}
}

func sampleBindings() bindingSet {
	return bindingSet{
		order:    []string{"save", "date", "all", "palette"},
		current:  map[string][]string{"save": {"ctrl+s"}, "date": {"alt+d", "f6"}, "all": {"ctrl+t ctrl+s"}, "palette": {"f1", "ctrl+s"}},
		defaults: map[string][]string{"save": {"ctrl+s"}, "date": {"alt+d"}, "all": nil, "palette": {"f1"}},
	}
}

func TestHoldersAndChordPrefixes(t *testing.T) {
	b := sampleBindings()
	if got := b.holders("ctrl+s", "date"); !slices.Equal(got, []string{"save", "palette"}) {
		t.Fatalf("holders = %v", got)
	}
	if got := b.holders("ctrl+s", "save"); !slices.Equal(got, []string{"palette"}) {
		t.Fatalf("holders excluding self = %v", got)
	}
	if command, chord, ok := b.chordStartedBy("ctrl+t", "date", keyScope{}); !ok || command != "all" || chord != "ctrl+t ctrl+s" {
		t.Fatalf("chord = %q %q %v", command, chord, ok)
	}
	if _, _, ok := b.chordStartedBy("ctrl+s", "date", keyScope{}); ok {
		t.Fatal("the last step of a chord is not its prefix")
	}
	if _, _, ok := b.chordStartedBy("ctrl+t", "all", keyScope{}); ok {
		t.Fatal("a command's own chord must not block it")
	}
}

func TestOnlyCommandsInAnOverlappingScopeHoldAKey(t *testing.T) {
	grid := keyScope{scope: plugin.ScopeView, view: "sheet"}
	canvas := keyScope{scope: plugin.ScopeView, view: "paint"}
	anyView := keyScope{scope: plugin.ScopeView, view: plugin.AnyView}
	editor := keyScope{scope: plugin.ScopeEditor}
	b := bindingSet{
		order:   []string{"global", "write", "cell", "brush", "back", "other"},
		current: map[string][]string{"global": {"f2"}, "write": {"f2"}, "cell": {"f2"}, "brush": {"f2"}, "back": {"f2"}, "other": {"f2"}},
		scopes:  map[string]keyScope{"write": editor, "cell": grid, "brush": canvas, "back": anyView},
	}
	for self, want := range map[string][]string{
		"global": {"other"}, "write": nil, "cell": {"back"}, "brush": {"back"}, "back": {"cell", "brush"},
	} {
		if got := b.holders("f2", self); !slices.Equal(got, want) {
			t.Errorf("holders of f2 against %s = %v, want %v", self, got, want)
		}
		if got := len(b.holders("f2", self)) + len(b.elsewhere("f2", self)); got != len(b.order)-1 {
			t.Errorf("%s: %d commands accounted for, want every other one", self, got)
		}
	}
}

func TestSwapMovesTheKeyAndCompensatesTheFirstHolder(t *testing.T) {
	b := sampleBindings()
	change := b.takeFrom(b.rebind("date", "ctrl+s"), "ctrl+s", b.holders("ctrl+s", "date"), "alt+d")
	want := bindingChange{"date": {"ctrl+s"}, "save": {"alt+d"}, "palette": {"f1"}}
	if !reflect.DeepEqual(change, want) {
		t.Fatalf("change = %v, want %v", change, want)
	}
	overrides := map[string][]string{"palette": {"f1", "ctrl+s"}, "date": {"alt+d", "f6"}}
	b.apply(overrides, change)
	if !reflect.DeepEqual(overrides, map[string][]string{"date": {"ctrl+s"}, "save": {"alt+d"}}) {
		t.Fatalf("overrides = %v", overrides)
	}
}

func TestRemoveAndAddKeepOverridesMinimal(t *testing.T) {
	b := sampleBindings()
	overrides := map[string][]string{"date": {"alt+d", "f6"}}
	b.apply(overrides, b.removeLast("date"))
	if len(overrides) != 0 {
		t.Fatalf("back at the default, yet overrides = %v", overrides)
	}
	b.current["date"] = []string{"alt+d"}
	b.apply(overrides, b.removeLast("date"))
	if got, ok := overrides["date"]; !ok || got == nil || len(got) != 0 {
		t.Fatalf("unbinding must store an empty list, got %#v", overrides)
	}
	if len(b.add("save", "ctrl+s")) != 0 {
		t.Fatal("adding a key twice changed something")
	}
	if len(b.removeLast("all")) != 1 || len(sampleBindings().removeLast("nothing")) != 0 {
		t.Fatal("removeLast on bound/unbound commands")
	}
}
