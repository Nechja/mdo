package images

import (
	"path/filepath"
	"strings"
	"testing"

	"mdoffice/e2e/harness"
)

func TestUJInsertFigureAddsCaptionLabelAndCrossReference(t *testing.T) {
	t.Parallel()
	dir := vault(t, map[string]string{"Kapitel.md": "---\nlang: de\n---\nDer Boden ist trocken.\n"}, map[string][]byte{"bilder/profil.png": flag(4, 4)})
	tm := open(t, dir, "Kapitel.md", harness.Launch{})
	tm.Press("ctrl+end")
	runCommand(tm, "Insert Figure")
	tm.WaitFor("Caption; exports number it")
	tm.Type("Bodenprofil im Juni")
	tm.Press("enter")
	tm.WaitFor("Search pictures in this folder")
	tm.Type("profil")
	tm.WaitFor("profil.png  bilder")
	tm.Press("enter")
	tm.WaitFor("fig:bodenprofil-im-juni")
	tm.Press("ctrl+home")
	tm.Press("down", "down", "down", "end")
	tm.Type(" Siehe ")
	runCommand(tm, "Insert Cross-Reference")
	tm.WaitFor("Pick the figure to refer to")
	tm.Press("enter")
	want := "---\nlang: de\n---\nDer Boden ist trocken. Siehe [@fig:bodenprofil-im-juni]\n\n![Bodenprofil im Juni](bilder/profil.png){#fig:bodenprofil-im-juni}\n"
	waitSaved(t, tm, filepath.Join(dir, "Kapitel.md"), want)

	runCommand(tm, "Export as HTML")
	tm.WaitFor("Exported ")
	page := harness.ReadFile(t, filepath.Join(dir, "exports", "Kapitel.html"))
	for _, s := range []string{`<a href="#fig-bodenprofil-im-juni">Abbildung 1</a>`, `<figcaption><span class="figure-number">Abbildung 1</span>: Bodenprofil im Juni</figcaption>`} {
		if !strings.Contains(page, s) {
			t.Errorf("the export lacks %q", s)
		}
	}
	harness.Quit(t, tm)
}

func TestUJCrossReferenceWithoutFiguresSaysHow(t *testing.T) {
	t.Parallel()
	dir := vault(t, map[string]string{"Note.md": "Text\n"}, nil)
	tm := open(t, dir, "Note.md", harness.Launch{})
	runCommand(tm, "Insert Cross-Reference")
	tm.WaitFor("No labelled figures in this note yet")
	harness.Quit(t, tm)
}
