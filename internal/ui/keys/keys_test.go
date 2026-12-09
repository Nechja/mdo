package keys

import (
	"slices"
	"testing"

	tea "charm.land/bubbletea/v2"
)

func TestNormalizeProducesCanonicalBindings(t *testing.T) {
	cases := map[string]string{
		"Ctrl+Shift+P":       "ctrl+shift+p",
		"shift+ctrl+p":       "ctrl+shift+p",
		"shift+alt+ctrl+x":   "ctrl+alt+shift+x",
		"Control+S":          "ctrl+s",
		"Escape":             "esc",
		"return":             "enter",
		"ctrl+PageDown":      "ctrl+pgdown",
		"ctrl+pgdn":          "ctrl+pgdown",
		"PageUp":             "pgup",
		"shift+del":          "shift+delete",
		"ins":                "insert",
		"  Ctrl+K   Ctrl+S ": "ctrl+k ctrl+s",
		"ctrl+k W":           "ctrl+k w",
		"ctrl++":             "ctrl++",
		"+":                  "+",
		"ctrl+\\":            "ctrl+\\",
		"F12":                "f12",
		"":                   "",
	}
	for in, want := range cases {
		if got := Normalize(in); got != want {
			t.Errorf("Normalize(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestNormalizedBindingsMatchBubbleTeaKeyNames(t *testing.T) {
	cases := []struct {
		binding string
		msg     tea.KeyPressMsg
	}{
		{"Shift+Ctrl+P", tea.KeyPressMsg{Code: 'p', Mod: tea.ModCtrl | tea.ModShift}},
		{"shift+alt+down", tea.KeyPressMsg{Code: tea.KeyDown, Mod: tea.ModAlt | tea.ModShift}},
		{"ctrl+pagedown", tea.KeyPressMsg{Code: tea.KeyPgDown, Mod: tea.ModCtrl}},
		{"ctrl+pageup", tea.KeyPressMsg{Code: tea.KeyPgUp, Mod: tea.ModCtrl}},
		{"Escape", tea.KeyPressMsg{Code: tea.KeyEscape}},
		{"Return", tea.KeyPressMsg{Code: tea.KeyEnter}},
		{"alt+return", tea.KeyPressMsg{Code: tea.KeyEnter, Mod: tea.ModAlt}},
		{"shift+tab", tea.KeyPressMsg{Code: tea.KeyTab, Mod: tea.ModShift}},
		{"ctrl+del", tea.KeyPressMsg{Code: tea.KeyDelete, Mod: tea.ModCtrl}},
		{"ctrl+backspace", tea.KeyPressMsg{Code: tea.KeyBackspace, Mod: tea.ModCtrl}},
		{"ctrl+space", tea.KeyPressMsg{Code: tea.KeySpace, Mod: tea.ModCtrl}},
		{"ctrl+\\", tea.KeyPressMsg{Code: '\\', Mod: tea.ModCtrl}},
		{"shift+F8", tea.KeyPressMsg{Code: tea.KeyF8, Mod: tea.ModShift}},
		{"ctrl+home", tea.KeyPressMsg{Code: tea.KeyHome, Mod: tea.ModCtrl}},
	}
	for _, c := range cases {
		if got, want := Normalize(c.binding), Name(c.msg); got != want {
			t.Errorf("Normalize(%q) = %q but the key arrives as %q", c.binding, got, want)
		}
	}
}

func TestTextIsEmptyForCommandModifiers(t *testing.T) {
	if got := Text(tea.KeyPressMsg{Code: 'a', Text: "a"}); got != "a" {
		t.Errorf("plain key text = %q", got)
	}
	if got := Text(tea.KeyPressMsg{Code: 'a', Mod: tea.ModShift, Text: "A"}); got != "A" {
		t.Errorf("shifted key text = %q", got)
	}
	for _, mod := range []tea.KeyMod{tea.ModCtrl, tea.ModAlt, tea.ModSuper} {
		if got := Text(tea.KeyPressMsg{Code: 'a', Mod: mod, Text: "a"}); got != "" {
			t.Errorf("mod %v must not type text, got %q", mod, got)
		}
	}
}

func TestRequiresEnhancementTruthTable(t *testing.T) {
	cases := map[string]bool{
		"ctrl+s":                false,
		"ctrl+a":                false,
		"ctrl+z":                false,
		"ctrl+h":                false,
		"ctrl+i":                true,
		"ctrl+m":                true,
		"ctrl+shift+p":          true,
		"ctrl+shift+k":          true,
		"ctrl+tab":              true,
		"ctrl+shift+tab":        true,
		"ctrl+\\":               false,
		"ctrl+]":                false,
		"ctrl+[":                true,
		"ctrl+1":                true,
		"ctrl+,":                true,
		"ctrl+/":                false,
		"ctrl+;":                true,
		"alt+shift+down":        false,
		"shift+tab":             false,
		"tab":                   false,
		"enter":                 false,
		"ctrl+enter":            true,
		"shift+enter":           true,
		"alt+enter":             false,
		"ctrl+backspace":        true,
		"shift+backspace":       true,
		"alt+backspace":         false,
		"ctrl+delete":           false,
		"ctrl+space":            false,
		"ctrl+shift+space":      true,
		"shift+space":           true,
		"ctrl+esc":              true,
		"esc":                   false,
		"f1":                    false,
		"ctrl+f1":               false,
		"shift+f8":              false,
		"ctrl+pgdown":           false,
		"ctrl+alt+s":            false,
		"alt+1":                 false,
		"alt+z":                 false,
		"ctrl+up":               false,
		"ctrl+shift+left":       false,
		"super+s":               true,
		"meta+x":                true,
		"hyper+f1":              true,
		"ctrl+k ctrl+s":         false,
		"ctrl+k w":              false,
		"ctrl+k ctrl+shift+s":   true,
		"ctrl+shift+k ctrl+s":   true,
		"ctrl+k ctrl+i":         true,
		"ctrl+k ctrl+backspace": true,
	}
	for binding, want := range cases {
		if got := RequiresEnhancement(binding); got != want {
			t.Errorf("RequiresEnhancement(%q) = %v, want %v", binding, got, want)
		}
	}
}

func TestDisplayFormatsBindingsForHumans(t *testing.T) {
	cases := map[string]string{
		"ctrl+shift+p":   "Ctrl+Shift+P",
		"ctrl+pgdown":    "Ctrl+PgDn",
		"ctrl+pgup":      "Ctrl+PgUp",
		"alt+up":         "Alt+↑",
		"alt+shift+down": "Alt+Shift+↓",
		"ctrl+left":      "Ctrl+←",
		"f1":             "F1",
		"shift+f8":       "Shift+F8",
		"ctrl+k ctrl+s":  "Ctrl+K Ctrl+S",
		"ctrl+k w":       "Ctrl+K W",
		"ctrl++":         "Ctrl++",
		"+":              "+",
		"ctrl+\\":        "Ctrl+\\",
		"delete":         "Del",
		"ctrl+backspace": "Ctrl+Backspace",
		"alt+enter":      "Alt+Enter",
		"shift+tab":      "Shift+Tab",
		"esc":            "Esc",
		"ctrl+space":     "Ctrl+Space",
		"":               "",
	}
	for in, want := range cases {
		if got := Display(in); got != want {
			t.Errorf("Display(%q) = %q, want %q", in, got, want)
		}
	}
}

func all(string) bool { return true }

func resolved(t *testing.T, k *Keymap, pending []string, key string, active func(string) bool) Resolution {
	t.Helper()
	before := slices.Clone(pending)
	r := k.Resolve(pending, key, active)
	if !slices.Equal(before, pending) {
		t.Fatalf("Resolve mutated the pending keys: %v → %v", before, pending)
	}
	return r
}

func TestKeymapResolvesDefaultsCaseInsensitively(t *testing.T) {
	k := NewKeymap()
	k.Bind("file.save", "Ctrl+S")
	k.Bind("file.save-as", "Shift+Ctrl+S", "F12")
	if r := resolved(t, k, nil, "ctrl+s", all); r.Command != "file.save" || r.Pending {
		t.Fatalf("ctrl+s → %+v", r)
	}
	if r := resolved(t, k, nil, "ctrl+shift+s", all); r.Command != "file.save-as" {
		t.Fatalf("ctrl+shift+s → %+v", r)
	}
	if r := resolved(t, k, nil, "f12", all); r.Command != "file.save-as" {
		t.Fatalf("f12 → %+v", r)
	}
	if r := resolved(t, k, nil, "ctrl+x", all); r.Command != "" || r.Pending {
		t.Fatalf("unbound key → %+v", r)
	}
}

func TestKeymapOverridesReplaceDefaults(t *testing.T) {
	k := NewKeymap()
	k.Bind("file.save", "ctrl+s")
	k.Bind("file.close", "ctrl+w")
	k.SetOverrides(map[string][]string{"file.save": {"Ctrl+T", "f2"}})
	if r := resolved(t, k, nil, "ctrl+s", all); r.Command != "" {
		t.Fatalf("the default binding must stop working once overridden, got %+v", r)
	}
	for _, key := range []string{"ctrl+t", "f2"} {
		if r := resolved(t, k, nil, key, all); r.Command != "file.save" {
			t.Fatalf("%s → %+v", key, r)
		}
	}
	if r := resolved(t, k, nil, "ctrl+w", all); r.Command != "file.close" {
		t.Fatalf("commands without an override keep their defaults, got %+v", r)
	}
	if got := k.Bindings("file.save"); !slices.Equal(got, []string{"ctrl+t", "f2"}) {
		t.Fatalf("Bindings = %v", got)
	}
	if got := k.DefaultBindings("file.save"); !slices.Equal(got, []string{"ctrl+s"}) {
		t.Fatalf("DefaultBindings = %v", got)
	}
	if got := k.Shown("file.save", false); got != "Ctrl+T" {
		t.Fatalf("Shown = %q", got)
	}
	k.SetOverrides(nil)
	if r := resolved(t, k, nil, "ctrl+s", all); r.Command != "file.save" {
		t.Fatalf("clearing overrides restores defaults, got %+v", r)
	}
}

func TestKeymapEmptyOverrideUnbinds(t *testing.T) {
	k := NewKeymap()
	k.Bind("file.save", "ctrl+s", "f2")
	k.SetOverrides(map[string][]string{"file.save": {}})
	for _, key := range []string{"ctrl+s", "f2"} {
		if r := resolved(t, k, nil, key, all); r.Command != "" || r.Pending {
			t.Fatalf("%s must be unbound, got %+v", key, r)
		}
	}
	if got := k.Shown("file.save", true); got != "" {
		t.Fatalf("an unbound command shows no shortcut, got %q", got)
	}
	if got := k.Bindings("file.save"); len(got) != 0 {
		t.Fatalf("Bindings = %v", got)
	}
}

func TestKeymapOverrideForCommandBoundLater(t *testing.T) {
	k := NewKeymap()
	k.SetOverrides(map[string][]string{"plugin.thing": {"ctrl+j"}})
	if r := resolved(t, k, nil, "ctrl+j", all); r.Command != "plugin.thing" {
		t.Fatalf("an override for a command without defaults still binds, got %+v", r)
	}
	k.Bind("plugin.thing", "ctrl+b")
	if r := resolved(t, k, nil, "ctrl+b", all); r.Command != "" {
		t.Fatalf("override wins over a default registered afterwards, got %+v", r)
	}
	if r := resolved(t, k, nil, "ctrl+j", all); r.Command != "plugin.thing" {
		t.Fatalf("ctrl+j → %+v", r)
	}
}

func TestKeymapChordIsPendingThenResolved(t *testing.T) {
	k := NewKeymap()
	k.Bind("file.save-all", "ctrl+k ctrl+s")
	k.Bind("view.wrap", "ctrl+k w")
	first := resolved(t, k, nil, "ctrl+k", all)
	if !first.Pending || first.Command != "" {
		t.Fatalf("first chord key → %+v", first)
	}
	if r := resolved(t, k, []string{"ctrl+k"}, "ctrl+s", all); r.Command != "file.save-all" || r.Pending {
		t.Fatalf("ctrl+k ctrl+s → %+v", r)
	}
	if r := resolved(t, k, []string{"ctrl+k"}, "w", all); r.Command != "view.wrap" {
		t.Fatalf("ctrl+k w → %+v", r)
	}
	if r := resolved(t, k, nil, "ctrl+s", all); r.Command != "" || r.Pending {
		t.Fatalf("the second chord key alone does nothing, got %+v", r)
	}
}

func TestKeymapUnknownSecondChordKeyCancels(t *testing.T) {
	k := NewKeymap()
	k.Bind("file.save-all", "ctrl+k ctrl+s")
	k.Bind("file.quit", "ctrl+q")
	r := resolved(t, k, []string{"ctrl+k"}, "ctrl+q", all)
	if r.Command != "" || r.Pending {
		t.Fatalf("a key that does not continue the chord resolves to nothing (not to its own binding), got %+v", r)
	}
	if r := resolved(t, k, []string{"ctrl+k"}, "esc", all); r.Command != "" || r.Pending {
		t.Fatalf("esc cancels a chord, got %+v", r)
	}
}

func TestKeymapThreeStepChord(t *testing.T) {
	k := NewKeymap()
	k.Bind("deep", "ctrl+k ctrl+j x")
	if r := resolved(t, k, nil, "ctrl+k", all); !r.Pending {
		t.Fatalf("step 1 → %+v", r)
	}
	if r := resolved(t, k, []string{"ctrl+k"}, "ctrl+j", all); !r.Pending || r.Command != "" {
		t.Fatalf("step 2 → %+v", r)
	}
	if r := resolved(t, k, []string{"ctrl+k", "ctrl+j"}, "x", all); r.Command != "deep" {
		t.Fatalf("step 3 → %+v", r)
	}
}

func TestKeymapExactBindingWinsWithoutChordSharingThePrefix(t *testing.T) {
	k := NewKeymap()
	k.Bind("palette", "ctrl+shift+p", "f1", "ctrl+k")
	k.Bind("other", "ctrl+j ctrl+s")
	if r := resolved(t, k, nil, "ctrl+k", all); r.Command != "palette" || r.Pending {
		t.Fatalf("no chord starts with ctrl+k so it runs at once, got %+v", r)
	}
}

func TestKeymapChordPrefixShadowsExactBinding(t *testing.T) {
	k := NewKeymap()
	k.Bind("palette", "ctrl+shift+p", "f1", "ctrl+k")
	k.Bind("view.wrap", "alt+z")
	k.SetOverrides(map[string][]string{"view.wrap": {"ctrl+k w"}})
	r := resolved(t, k, nil, "ctrl+k", all)
	if !r.Pending || r.Command != "" {
		t.Fatalf("ctrl+k must wait for the chord instead of opening the palette, got %+v", r)
	}
	if r := resolved(t, k, []string{"ctrl+k"}, "w", all); r.Command != "view.wrap" {
		t.Fatalf("ctrl+k w → %+v", r)
	}
	if r := resolved(t, k, nil, "f1", all); r.Command != "palette" {
		t.Fatalf("the other palette bindings keep working, got %+v", r)
	}
	if !k.Shadowed("Ctrl+K") || k.Shadowed("f1") || k.Shadowed("ctrl+k w") {
		t.Fatalf("Shadowed: ctrl+k=%v f1=%v chord=%v", k.Shadowed("ctrl+k"), k.Shadowed("f1"), k.Shadowed("ctrl+k w"))
	}
	k.SetOverrides(map[string][]string{"palette": {"ctrl+k"}, "view.wrap": {"ctrl+k w"}})
	if got := k.Shown("palette", true); got != "" {
		t.Fatalf("a command whose only binding is shadowed shows no shortcut, got %q", got)
	}
}

func TestKeymapChordOnlyShadowsItsPrefixWhereTheChordIsActive(t *testing.T) {
	k := NewKeymap()
	k.Bind("grid.date", "ctrl+;")
	k.Bind("edit.date", "ctrl+; shift+f4")
	inGrid := func(c string) bool { return c == "grid.date" }
	inEditor := func(c string) bool { return c == "edit.date" }
	if r := resolved(t, k, nil, "ctrl+;", inGrid); r.Command != "grid.date" || r.Pending {
		t.Fatalf("in the grid the editor chord is inactive, so ctrl+; runs at once, got %+v", r)
	}
	if r := resolved(t, k, nil, "ctrl+;", inEditor); !r.Pending {
		t.Fatalf("in the editor ctrl+; starts the chord, got %+v", r)
	}
	if got := k.ShownIn("grid.date", true, inGrid); got != "Ctrl+;" {
		t.Fatalf("the grid key is shown where the chord is inactive, got %q", got)
	}
	if got := k.ShownIn("grid.date", false, inGrid); got != "" {
		t.Fatalf("a kitty-only key is not shown on a legacy keyboard, got %q", got)
	}
}

func TestKeymapLastRegisteredActiveCommandWins(t *testing.T) {
	k := NewKeymap()
	k.Bind("view.focus-sidebar", "ctrl+e")
	k.Bind("view.write", "ctrl+e")
	k.Bind("plugin.extra", "ctrl+e")
	if r := resolved(t, k, nil, "ctrl+e", all); r.Command != "plugin.extra" {
		t.Fatalf("all active → %+v", r)
	}
	if r := resolved(t, k, nil, "ctrl+e", nil); r.Command != "plugin.extra" {
		t.Fatalf("nil predicate means all active → %+v", r)
	}
	inactive := func(off ...string) func(string) bool {
		return func(c string) bool { return !slices.Contains(off, c) }
	}
	if r := resolved(t, k, nil, "ctrl+e", inactive("plugin.extra")); r.Command != "view.write" {
		t.Fatalf("falls through to the previous registration, got %+v", r)
	}
	if r := resolved(t, k, nil, "ctrl+e", inactive("plugin.extra", "view.write")); r.Command != "view.focus-sidebar" {
		t.Fatalf("falls through to the first registration, got %+v", r)
	}
	r := resolved(t, k, nil, "ctrl+e", func(string) bool { return false })
	if r.Command != "" || r.Pending {
		t.Fatalf("nothing active → %+v", r)
	}
}

func TestKeymapRebindKeepsRegistrationOrder(t *testing.T) {
	k := NewKeymap()
	k.Bind("first", "ctrl+e")
	k.Bind("second", "ctrl+e")
	k.Bind("first", "ctrl+e")
	if r := resolved(t, k, nil, "ctrl+e", all); r.Command != "second" {
		t.Fatalf("binding a known command again must not reorder it, got %+v", r)
	}
	k.Unbind("second")
	if r := resolved(t, k, nil, "ctrl+e", all); r.Command != "first" {
		t.Fatalf("after Unbind → %+v", r)
	}
}

func TestKeymapShownPicksFirstUsableBindingPerKeyboardMode(t *testing.T) {
	k := NewKeymap()
	k.Bind("palette", "ctrl+shift+p", "f1", "ctrl+k")
	k.Bind("next-tab", "ctrl+pgdown", "ctrl+tab")
	k.Bind("delete-line", "ctrl+shift+k")
	k.Bind("unbound")
	if got := k.Shown("palette", true); got != "Ctrl+Shift+P" {
		t.Errorf("enhanced palette = %q", got)
	}
	if got := k.Shown("palette", false); got != "F1" {
		t.Errorf("legacy palette = %q", got)
	}
	if got := k.Shown("next-tab", true); got != "Ctrl+PgDn" {
		t.Errorf("enhanced next-tab = %q", got)
	}
	if got := k.Shown("next-tab", false); got != "Ctrl+PgDn" {
		t.Errorf("legacy next-tab = %q", got)
	}
	if got := k.Shown("delete-line", false); got != "" {
		t.Errorf("a command with only enhanced bindings shows nothing in legacy mode, got %q", got)
	}
	if got := k.Shown("delete-line", true); got != "Ctrl+Shift+K" {
		t.Errorf("enhanced delete-line = %q", got)
	}
	if got := k.Shown("unbound", true) + k.Shown("missing", true); got != "" {
		t.Errorf("unbound commands show %q", got)
	}
}

func TestHigherScopeWinsWhateverTheRegistrationOrder(t *testing.T) {
	for _, order := range [][]string{{"global", "editor", "view"}, {"view", "editor", "global"}, {"editor", "view", "global"}} {
		k := NewKeymap()
		ranks := map[string]int{"global": 0, "editor": 1, "view": 2}
		for _, command := range order {
			k.Bind(command, "alt+n")
			k.SetRank(command, ranks[command])
		}
		all := func(string) bool { return true }
		if got := k.Resolve(nil, "alt+n", all).Command; got != "view" {
			t.Errorf("registered as %v: alt+n ran %q, want the view command", order, got)
		}
		noView := func(c string) bool { return c != "view" }
		if got := k.Resolve(nil, "alt+n", noView).Command; got != "editor" {
			t.Errorf("registered as %v: without the view alt+n ran %q, want the editor command", order, got)
		}
		if shown := k.ShownIn("global", false, all); shown != "" {
			t.Errorf("registered as %v: the global command advertises %q although the view takes the key", order, shown)
		}
		if shown := k.ShownIn("global", false, func(c string) bool { return c == "global" }); shown != "Alt+N" {
			t.Errorf("registered as %v: outside the view the global command shows %q", order, shown)
		}
	}
}

func TestAUserChosenKeyBeatsADefaultInTheSameScope(t *testing.T) {
	for _, order := range [][]string{{"save", "search"}, {"search", "save"}} {
		k := NewKeymap()
		for _, command := range order {
			k.Bind(command, map[string]string{"save": "ctrl+s", "search": "ctrl+t"}[command])
		}
		k.SetOverrides(map[string][]string{"save": {"ctrl+t"}})
		all := func(string) bool { return true }
		if got := k.Resolve(nil, "ctrl+t", all).Command; got != "save" {
			t.Errorf("registered as %v: ctrl+t ran %q, want the command the user bound", order, got)
		}
		if shown := k.ShownIn("search", false, all); shown != "" {
			t.Errorf("registered as %v: search still advertises %q", order, shown)
		}
	}
}
