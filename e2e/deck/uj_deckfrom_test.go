package deck

import (
	"path/filepath"
	"strings"
	"testing"

	"mdoffice/e2e/harness"
)

const ujChapter = "---\nlang: de\n---\n# Kapitel Drei\n\nWarum es zählt.\n\n## Methode\n\n- messen\n\nSagen: hier kurz warten\n\n## Ergebnis\n\nKlar.\n"

func TestUJDeckFromDocumentGoesToTheDecksFolderAndNamesItInTheDocumentLanguage(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name, note, env, want string
		files                 map[string]string
	}{
		{"German document, Vorträge folder", ujChapter, "", "Vorträge/Kapitel 3 Folien.md", map[string]string{"Vorträge/.keep": ""}},
		{"French locale, presentations folder", "# Plan\n\n## Un\n\nx\n", "LC_ALL=fr_FR.UTF-8", "work/presentations/Kapitel 3 diapositives.md", map[string]string{"work/presentations/old.md": "x\n"}},
		{"English, folder already holding decks", "# Plan\n\n## One\n\nx\n", "", "talks2026/Kapitel 3 slides.md", map[string]string{
			"talks2026/a.md": "---\ndeck: true\n---\n# A\n\n---\n\n## B\n", "talks2026/b.md": "---\ndeck: true\n---\n# C\n\n---\n\n## D\n",
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			files := map[string]string{"thesis/Kapitel 3.md": tc.note}
			for k, v := range tc.files {
				files[k] = v
			}
			var env []string
			if tc.env != "" {
				env = []string{tc.env}
			}
			tm := start(t, launch{cols: 140, rows: 36, files: files, open: "thesis/Kapitel 3.md", env: env})
			tm.WaitFor("# ")
			runPalette(tm, "new presentation from", "New Presentation from This Document…")
			s := tm.WaitFor("New Presentation from Kapitel 3.md")
			if s.Contains("Add to Existing Deck…") {
				tm.Press("enter")
			}
			s = tm.WaitFor("File name for the slides")
			if !s.Contains(tc.want) {
				t.Fatalf("the name prompt does not suggest %q:\n%s", tc.want, s.Text())
			}
			tm.Press("enter")
			tm.WaitFor("F5 presents")
			got := harness.ReadFile(t, filepath.Join(tm.Dir(), filepath.FromSlash(tc.want)))
			if !strings.HasPrefix(got, "# ") {
				t.Fatalf("the new deck is\n%s", got)
			}
			quit(t, tm)
		})
	}
}

func TestUJDeckFromDocumentTurnsGermanSayLinesIntoNotes(t *testing.T) {
	t.Parallel()
	tm := start(t, launch{cols: 140, rows: 36, files: map[string]string{"Kapitel 3.md": ujChapter}})
	tm.WaitFor("Warum es zählt.")
	runPalette(tm, "new presentation from", "New Presentation from This Document…")
	tm.WaitFor("Kapitel 3 Folien.md")
	tm.Press("enter")
	tm.WaitFor("Made 3 slides")
	got := harness.ReadFile(t, filepath.Join(tm.Dir(), "Kapitel 3 Folien.md"))
	if !strings.Contains(got, "<!-- notes: hier kurz warten -->") {
		t.Fatalf("the Sagen: line is not a speaker note:\n%s", got)
	}
	quit(t, tm)
}

func TestUJAddDocumentToAnExistingDeck(t *testing.T) {
	t.Parallel()
	deck := "---\ndeck: true\n---\n# Quarterly\n\n---\n\n## Numbers\n\nUp.\n"
	files := map[string]string{"decks/quarterly.md": deck, "notes/risks.md": "# Risks\n\nSupply.\n\n## Mitigation\n\nTwo vendors.\n", "decks/other.md": "---\ndeck: true\n---\n# Other\n"}
	tm := start(t, launch{cols: 140, rows: 36, files: files, open: "notes/risks.md"})
	tm.WaitFor("Supply.")
	runPalette(tm, "new presentation from", "New Presentation from This Document…")
	tm.WaitFor("Add to Existing Deck…")
	tm.Press("down", "enter")
	tm.WaitFor("Add risks.md to a Deck")
	tm.Type("quarterly")
	tm.WaitFor("decks/quarterly.md")
	tm.Press("enter")
	tm.WaitFor("Added 2 slides from risks.md to quarterly.md")
	got := harness.ReadFile(t, filepath.Join(tm.Dir(), "decks", "quarterly.md"))
	want := deck + "\n---\n\n## Risks\n\nSupply.\n\n---\n\n## Mitigation\n\nTwo vendors.\n"
	if got != want {
		t.Fatalf("the deck is\n%q\nwant\n%q", got, want)
	}
	if harness.ReadFile(t, filepath.Join(tm.Dir(), "notes", "risks.md")) != files["notes/risks.md"] {
		t.Fatal("the note changed")
	}
	quit(t, tm)
}
