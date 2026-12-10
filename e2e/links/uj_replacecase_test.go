package links_test

import (
	"path/filepath"
	"testing"

	"mdoffice/e2e/harness"
	"mdoffice/e2e/rig"
)

func TestUJReplaceInAllNotesCanMatchTheCaseOfEachOccurrence(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	harness.WriteTree(t, dir, map[string]string{
		"Capítulo.md": "# Capítulo\n\nJosé llegó. JOSÉ gritó. josé calló. Josélito no.\n",
		"Notas.md":    "Habló con JOSÉ.\n",
	})
	tm := openNote(t, harness.Launch{Dir: dir, Config: bare(darkTheme), Cols: 140, Rows: 30}, "Capítulo.md", "José llegó.")
	runPalette(tm, "Replace in All Notes")
	tm.WaitFor("Find in all notes")
	tm.Type("José")
	tm.Press("enter")
	tm.WaitFor("Replace “José” with")
	tm.Type("Ana María")
	tm.Press("enter")
	tm.WaitFor("JOSÉ → ANA MARÍA")
	tm.ClickText("Match Case of Each (4)")
	tm.WaitFor("Replace in 2 notes")
	tm.Press("enter")
	tm.WaitForFunc("both notes rewritten", func(*rig.Screen) bool {
		return harness.ReadFile(t, filepath.Join(dir, "Notas.md")) == "Habló con ANA MARÍA.\n"
	})
	tm.WaitFor("Ana María llegó. ANA MARÍA gritó. ana maría calló. Josélito no.")
}
