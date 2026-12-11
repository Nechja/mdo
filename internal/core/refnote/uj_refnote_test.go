package refnote

import (
	"strings"
	"testing"
)

func TestUJReferencesHeadingsInSeveralLanguages(t *testing.T) {
	for _, title := range []string{"References", "## Literaturverzeichnis", "# Literatur", "Quellen", "Bibliographie", "## Bibliografía", "Références", "Referenties", "Riferimenti bibliografici", "Works Cited", "LITERATUR"} {
		if !IsTitle(title) {
			t.Errorf("%q is not seen as a references heading", title)
		}
	}
	for _, title := range []string{"Literary style", "Sources of error", "Quellcode", "Introduction", "Referee report"} {
		if IsTitle(title) {
			t.Errorf("%q is taken for a references heading", title)
		}
	}
	for _, name := range []string{"notes/Literatur.md", "Literaturverzeichnis.md", "bibliografía.md", "references.md"} {
		if !IsNoteName(name) {
			t.Errorf("%q is not seen as a references note", name)
		}
	}
}

func TestUJReferencesNoteByTheShapeOfItsEntries(t *testing.T) {
	cases := map[string]bool{
		"# Gelesen\n\n- Müller, H. (2019). Böden im Wandel. Springer.\n- Lee, K. (2020). Wheat in dry years.\n- Dubois, M. et Petit, A. (2018). Les sols. Dunod.\n": true,
		"# Fuentes consultadas\n\n1. García, L. (2021). Suelos.\n2. Pérez, J., 2017, Agua.\n3. Ruiz, M. (2015). Clima.\n":                                           true,
		"# Timeline\n\n- 2019: moved to Berlin\n- 2020: started the PhD\n- 2021: first paper\n":                                                                     false,
		"# Shopping\n\n- Milk\n- Bread\n- Eggs\n":                                                            false,
		"# Chapter\n\nLong prose. Lee, K. (2019) said so.\n\nMore prose here.\n\n- Lee, K. (2019). Wheat.\n": false,
		"# Kapitel 2\n\nText.\n\n## Literatur\n\n- Lee, K. (2019). Wheat.\n":                                 false,
		"---\ntitle: x\n---\n## Literaturverzeichnis\n\n- Lee, K. (2019). Wheat.\n":                          true,
	}
	for text, want := range cases {
		if got := IsNote("x.md", strings.Split(text, "\n")); got != want {
			t.Errorf("%v for\n%s", got, text)
		}
	}
}

func TestUJStarterFollowsTheLanguage(t *testing.T) {
	for base, want := range map[string]string{"de": "Literatur", "fr": "Bibliographie", "es": "Bibliografía", "en": "References", "ja": "References", "": "References"} {
		name, text := Starter(base)
		if name != want || !strings.HasPrefix(text, "# "+want+"\n\n- ") {
			t.Errorf("%q: %q %q", base, name, text)
		}
		if !IsTitle(name) {
			t.Errorf("the %s starter's own title is not recognised", base)
		}
	}
}
