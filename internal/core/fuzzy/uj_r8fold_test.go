package fuzzy

import "testing"

func TestUJR8FoldSharpS(t *testing.T) {
	for in, want := range map[string]string{
		"schließen": "schliessen", "Fußnote": "Fussnote", "STRASSE": "STRASSE", "größe": "grosse", "plain": "plain",
	} {
		if got := Fold(in); got != want {
			t.Errorf("Fold(%q) = %q, want %q", in, got, want)
		}
	}
	for _, pair := range [][2]string{{"straße", "Straße.md"}, {"Straße", "Straße.md"}, {"grö", "Größe"}} {
		if _, _, ok := Match(pair[0], pair[1]); !ok {
			t.Errorf("%q should still find %q", pair[0], pair[1])
		}
	}
}
