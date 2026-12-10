package fuzzy

import "testing"

func TestUJAccentsFoldBothWays(t *testing.T) {
	for _, c := range []struct {
		pattern, cand string
		ok            bool
	}{
		{"creer", "Créer une note", true},
		{"préférences", "Preferences…", true},
		{"etat", "État des lieux.md", true},
		{"ubersicht", "Übersicht", true},
		{"senor", "Señora.md", true},
		{"zolc", "żółć", true},
		{"Etat", "état.md", false},
		{"xyz", "Créer", false},
	} {
		if _, ok := Compile(c.pattern).Score(c.cand); ok != c.ok {
			t.Errorf("%q in %q: %v, want %v", c.pattern, c.cand, ok, c.ok)
		}
	}
	if _, at, ok := Match("cre", "Créer"); !ok || len(at) != 3 || at[1] != 1 || at[2] != 2 {
		t.Errorf("positions stay byte offsets of the original text: %v %v", at, ok)
	}
}
