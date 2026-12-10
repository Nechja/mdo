package studio

import (
	"testing"

	"mdoffice/e2e/harness"
)

func TestUJCompileMarksTheLanguageAndNamesTheContentsInIt(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name, env, first, folder string
		want                     []string
	}{
		{"front matter wins", "LC_ALL=fr_FR.UTF-8", "---\nlang: de\n---\n\n# Einleitung\n\nText.\n", "", []string{`<html lang="de">`, `<p class="toc-title">Inhalt</p>`}},
		{"folder setting next", "LC_ALL=fr_FR.UTF-8", "# Introducción\n\nTexto.\n", "[export]\nlanguage = \"es\"\n", []string{`<html lang="es">`, `<p class="toc-title">Índice</p>`}},
		{"then the locale", "LC_ALL=fr_FR.UTF-8", "# Ouverture\n\nTexte.\n", "", []string{`<html lang="fr">`, `<p class="toc-title">Table des matières</p>`}},
		{"plain C locale stays English", "", "# Opening\n\nText.\n", "", []string{`<html lang="en">`, `<p class="toc-title">Contents</p>`}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			files := map[string]string{"book/01 Start.md": tc.first, "book/02 Suite.md": "# Deux\n\n## Trois\n\nFin.\n"}
			if tc.folder != "" {
				files[".mdo"] = tc.folder
			}
			dir := vaultWith(t, files)
			var env []string
			if tc.env != "" {
				env = []string{tc.env}
			}
			tm := exportStart(t, harness.Launch{Dir: dir, Cols: 120, Rows: 40, Env: env}, "book/01 Start.md")
			ujCompileToHTML(tm, func() {
				tm.Type("c")
				tm.WaitFor("Contents: on")
			})
			page := exportRead(t, tm, "exports/book.html")
			exportExpect(t, page, tc.want...)
		})
	}
}
