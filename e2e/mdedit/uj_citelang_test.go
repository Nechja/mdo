package mdedit_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"mdoffice/e2e/harness"
	"mdoffice/e2e/rig"
)

func TestUJCitationFindsReferencesNotesInOtherLanguages(t *testing.T) {
	t.Parallel()
	for name, files := range map[string]map[string]string{
		"German note name":    {"Literatur.md": "# Literatur\n\n- Müller, H. (2019). Böden im Wandel. Springer.\n"},
		"Spanish heading":     {"lecturas.md": "# Lecturas\n\nApuntes.\n\n## Bibliografía\n\n1. Müller, H. (2019). Böden im Wandel.\n\n## Después\n\n- no es fuente\n"},
		"entries by shape":    {"gelesen.md": "# Gelesen\n\n- Müller, H. (2019). Böden im Wandel. Springer.\n- Lee, K. (2020). Wheat in dry years.\n- Dubois, M. (2018). Les sols. Dunod.\n"},
		"French note heading": {"biblio.md": "# Références\n\n- Müller, H. (2019). Böden im Wandel.\n"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			dir := t.TempDir()
			harness.WriteTree(t, dir, files)
			e := openIn(t, dir, "Böden\n", harness.Launch{})
			e.Press("end")
			e.paletteTopHit("cite")
			s := e.WaitFor("Müller, H. (2019)")
			if s.Contains("no es fuente") {
				t.Fatalf("the picker lists items after the bibliography:\n%s", s.Text())
			}
			e.Type("müller")
			e.WaitFor("⌕ müller")
			e.Press("enter")
			e.WaitGone("Insert Citation")
			e.quit()
		})
	}
}

func TestUJNewReferencesNoteUsesTheDocumentLanguage(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name, doc, env, file, heading string
		existing                      map[string]string
	}{
		{"German front matter", "---\nlang: de\n---\nBehauptung\n", "", "Literatur.md", "# Literatur\n\n- Autor, A. (2024)", nil},
		{"Spanish locale", "Afirmación\n", "LC_ALL=es_MX.UTF-8", "Bibliografía.md", "# Bibliografía\n\n- Autor, A. (2024)", nil},
		{"English stays English", "Claim\n", "", "References.md", "# References\n\n- Author, A. (2024)", nil},
		{"an existing English note wins", "---\nlang: de\n---\nBehauptung\n", "", "sources/References.md", "# References\n\n- Lee", map[string]string{"sources/References.md": "# References\n\n- Lee, K. (2019). Wheat.\n"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			dir := t.TempDir()
			harness.WriteTree(t, dir, tc.existing)
			var env []string
			if tc.env != "" {
				env = []string{tc.env}
			}
			e := openIn(t, dir, tc.doc, harness.Launch{Env: env})
			e.Press("end")
			e.paletteTopHit("cite")
			e.WaitFor("New References Note")
			e.Type("new references")
			e.Press("enter")
			e.WaitFor(filepath.Base(tc.file))
			path := filepath.Join(dir, filepath.FromSlash(tc.file))
			e.WaitForFunc(tc.file+" on disk", func(*rig.Screen) bool {
				data, err := os.ReadFile(path)
				return err == nil && strings.HasPrefix(string(data), tc.heading)
			})
			if tc.existing == nil {
				entries, _ := os.ReadDir(dir)
				for _, entry := range entries {
					if entry.Name() != filepath.Base(tc.file) && entry.Name() != docName && !strings.HasPrefix(entry.Name(), ".") {
						t.Errorf("an extra file appeared: %s", entry.Name())
					}
				}
			}
			e.discard()
		})
	}
}
