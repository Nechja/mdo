package mdedit_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"mdoffice/e2e/harness"
	"mdoffice/e2e/rig"
)

const ujReferences = "# References\n\n- Smith, J. (2020). Soil moisture and yield.\n- Lee, K. (2019). Wheat in dry years.\n"

func TestUJInsertCitationPicksFromTheReferencesNote(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	harness.WriteTree(t, dir, map[string]string{"References.md": ujReferences})
	e := openIn(t, dir, "Moisture matters\nYield too\n", harness.Launch{})
	e.Press("end")
	e.paletteTopHit("cite")
	e.WaitFor("Smith, J. (2020)")
	e.Type("lee")
	e.WaitFor("⌕ lee")
	e.Press("enter")
	e.WaitGone("Insert Citation")
	e.Press("down", "end", "shift+ctrl+left")
	e.selected("3")
	e.paletteTopHit("citation")
	e.Type("lee")
	e.WaitFor("⌕ lee")
	e.Press("enter")
	e.expectSaved("Moisture matters[^lee2019]\nYield too[^lee2019]\n\n[^lee2019]: Lee, K. (2019). Wheat in dry years.\n")
	e.quit()
}

func TestUJInsertCitationFindsABibliographySection(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	harness.WriteTree(t, dir, map[string]string{"Reading.md": "# Reading\n\nSome notes.\n\n## Bibliography\n\n1. Ruiz, A. (2021). Drought.\n\n## Later\n\n- not a source\n"})
	e := openIn(t, dir, "Dry\n", harness.Launch{})
	e.Press("end")
	e.paletteTopHit("bibliography")
	s := e.WaitFor("Ruiz, A. (2021). Drought.")
	if s.Contains("not a source") {
		t.Fatalf("the picker lists items after the bibliography:\n%s", s.Text())
	}
	e.Press("enter")
	e.expectSaved("Dry[^ruiz2021]\n\n[^ruiz2021]: Ruiz, A. (2021). Drought.\n")
	e.quit()
}

func TestUJNewReferencesNoteStartsAList(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	e := openIn(t, dir, "Claim\n", harness.Launch{})
	e.Press("end")
	e.paletteTopHit("cite")
	e.WaitFor("New References Note")
	e.Type("new references")
	e.Press("enter")
	e.WaitFor("References.md")
	path := filepath.Join(dir, "References.md")
	e.WaitForFunc("References.md on disk", func(*rig.Screen) bool {
		data, err := os.ReadFile(path)
		return err == nil && strings.HasPrefix(string(data), "# References\n\n- ")
	})
	e.discard()
}

func TestUJPaletteFootnoteStillInsertsAPlainFootnote(t *testing.T) {
	t.Parallel()
	e := open(t, "A claim\n", harness.Launch{})
	e.Press("end")
	e.paletteTopHit("footnote")
	e.Type("Source.")
	e.expectSaved("A claim[^1]\n\n[^1]: Source.\n")
	e.quit()
}
