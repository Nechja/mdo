package settingsui

import (
	"reflect"
	"testing"

	"mdoffice/internal/core/settings"
	"mdoffice/internal/plugin"
)

func TestOptionFieldStoresOnlyNonDefaultValuesAndKeepsSiblings(t *testing.T) {
	width := optionField("export", true, pagePlugins, plugin.OptionSpec{Key: "wrap", Kind: plugin.OptionInt, Default: 80, Min: 20, Max: 400})
	s := settings.Default()
	s.Plugins["export"] = settings.Plugin{Enabled: false, Options: map[string]any{"browser": "chromium", "wrap": int64(60)}}
	if got := width.get(s); got != 60 {
		t.Fatalf("hand-written integer reads as %v", got)
	}
	width.set(&s, 9999)
	if got := s.Plugins["export"].Options["wrap"]; got != 400 {
		t.Fatalf("out-of-range value stored as %v", got)
	}
	width.set(&s, 80)
	entry := s.Plugins["export"]
	if _, kept := entry.Options["wrap"]; kept || entry.Options["browser"] != "chromium" || entry.Enabled {
		t.Fatalf("resetting to the default left %+v", entry)
	}
}

func TestOptionFieldCreatesThePluginEntryWithItsDefaultSwitch(t *testing.T) {
	for _, enabledByDefault := range []bool{true, false} {
		detect := optionField("grammar", enabledByDefault, pageGrammar, plugin.OptionSpec{Key: "detect", Kind: plugin.OptionList, Default: []string{}})
		s := settings.Default()
		if got := detect.get(s); len(got.([]string)) != 0 || !detect.isDefault(s) {
			t.Fatalf("unset list reads as %#v", got)
		}
		detect.set(&s, []string{"A=http://a", "B=http://b"})
		entry := s.Plugins["grammar"]
		if entry.Enabled != enabledByDefault {
			t.Fatalf("setting an option switched the plugin to enabled=%v", entry.Enabled)
		}
		if want := []any{"A=http://a", "B=http://b"}; !reflect.DeepEqual(entry.Options["detect"], want) {
			t.Fatalf("list stored as %#v", entry.Options["detect"])
		}
		if got := detect.get(s); !reflect.DeepEqual(got, []string{"A=http://a", "B=http://b"}) {
			t.Fatalf("list reads back as %#v", got)
		}
	}
}

func TestOptionFieldIgnoresAStoredValueOfTheWrongType(t *testing.T) {
	wrap := optionField("find", true, pagePlugins, plugin.OptionSpec{Key: "wrap", Kind: plugin.OptionBool, Default: true})
	s := settings.Default()
	s.Plugins["find"] = settings.Plugin{Enabled: true, Options: map[string]any{"wrap": "nope"}}
	if got := wrap.get(s); got != true {
		t.Fatalf("a string in a boolean option reads as %v", got)
	}
}

func TestDropdownPrefersBelowThenAboveAndAlwaysFits(t *testing.T) {
	for _, c := range []struct{ rowY, wanted, dialogH, y, height int }{
		{rowY: 2, wanted: 5, dialogH: 20, y: 3, height: 5},
		{rowY: 17, wanted: 5, dialogH: 20, y: 12, height: 5},
		{rowY: 3, wanted: 5, dialogH: 8, y: 3, height: 5},
		{rowY: 4, wanted: 33, dialogH: 10, y: 0, height: 10},
	} {
		y, height := placeDropdown(c.rowY, c.wanted, c.dialogH)
		if y != c.y || height != c.height {
			t.Errorf("row %d wanting %d in %d rows: placed at %d height %d, want %d height %d", c.rowY, c.wanted, c.dialogH, y, height, c.y, c.height)
		}
	}
}

func TestChordCannotStartWithAKeyBoundOnItsOwn(t *testing.T) {
	set := bindingSet{
		order:   []string{"save", "date"},
		current: map[string][]string{"save": {"ctrl+s"}, "date": {"alt+d", "ctrl+t ctrl+d"}},
	}
	if id, found := set.boundAlone("ctrl+s", "date", keyScope{}); !found || id != "save" {
		t.Fatalf("ctrl+s is bound alone by %q, %v", id, found)
	}
	if _, found := set.boundAlone("ctrl+t", "save", keyScope{}); found {
		t.Fatal("a chord prefix counts as a key bound on its own")
	}
	if _, found := set.boundAlone("alt+d", "date", keyScope{}); found {
		t.Fatal("rebinding may reuse the command's own key as a chord prefix")
	}
	if id, found := set.boundAlone("alt+d", "", keyScope{}); !found || id != "date" {
		t.Fatal("adding a chord beside the command's own single key must be refused")
	}
}

func TestAKeyBoundOnlyInAnotherViewDoesNotBlockAChord(t *testing.T) {
	grid := keyScope{scope: plugin.ScopeView, view: "grid"}
	set := bindingSet{
		order:   []string{"grid-date", "date"},
		current: map[string][]string{"grid-date": {"ctrl+;"}, "date": {"alt+d"}},
		scopes:  map[string]keyScope{"grid-date": grid, "date": {scope: plugin.ScopeEditor}},
	}
	if id, found := set.boundAlone("ctrl+;", "date", set.scopes["date"]); found {
		t.Fatalf("ctrl+; is only bound in the grid view, yet %q blocks an editor chord", id)
	}
	if _, found := set.boundAlone("ctrl+;", "", grid); !found {
		t.Fatal("inside the grid view ctrl+; is taken")
	}
	set.current["date"] = []string{"ctrl+; shift+f4"}
	if _, _, found := set.chordStartedBy("ctrl+;", "grid-date", grid); found {
		t.Fatal("an editor chord does not stop the grid from using its first key")
	}
}
