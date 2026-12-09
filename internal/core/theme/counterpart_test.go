package theme

import "testing"

func TestCounterpartPairsUserThemesByIDConvention(t *testing.T) {
	reg := NewRegistry()
	dark, light := true, false
	define := func(id string, isDark *bool) {
		t.Helper()
		if _, err := reg.Define(Definition{ID: id, Base: "midnight", Dark: isDark, Stripes: []string{"#33cc99"}}); err != nil {
			t.Fatal(err)
		}
	}
	define("solo", &dark)
	if _, ok := reg.Counterpart("solo"); ok {
		t.Fatal("a lone user theme has a counterpart")
	}
	define("solo-light", &light)
	define("other-light", &light)
	define("solo-dark-light", &light)
	for from, want := range map[string]string{"solo": "solo-light", "solo-light": "solo", "rainbow-dark": "rainbow-light", "paper": ""} {
		got, ok := reg.Counterpart(from)
		if (want == "") == ok || (ok && got.ID != want) {
			t.Errorf("Counterpart(%s) = %v, %v; want %q", from, got, ok, want)
		}
	}
	define("solo-light-dark", &dark)
	if got, ok := reg.Counterpart("solo-light-dark"); !ok || got.ID != "solo-light" {
		t.Errorf("solo-light-dark pairs with %v, %v", got, ok)
	}
	define("twin-light", &dark)
	define("twin-dark", &dark)
	if got, ok := reg.Counterpart("twin-dark"); ok {
		t.Errorf("two dark themes were paired: %s", got.ID)
	}
	for id, want := range map[string][2]string{
		"solo": {"solo-dark", "solo-light"}, "Solo Light": {"solo-dark", "solo-light"}, "-dark": {"dark-dark", "dark-light"},
	} {
		if got := [2]string{CounterpartID(id, true), CounterpartID(id, false)}; got != want {
			t.Errorf("CounterpartID(%q) = %v, want %v", id, got, want)
		}
	}
}
