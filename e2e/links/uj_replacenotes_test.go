package links_test

import (
	"path/filepath"
	"testing"

	"mdoffice/e2e/harness"
	"mdoffice/e2e/rig"
)

func TestUJReplaceInAllNotesFromThePaletteAndTheFindBar(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	harness.WriteTree(t, dir, map[string]string{
		"A.md": "Acme ships.\n",
		"B.md": "# B\n\nAcme again.\n",
	})
	tm := openNote(t, harness.Launch{Dir: dir, Config: bare(darkTheme), Cols: 120, Rows: 30}, "B.md", "Acme again.")
	runPalette(tm, "Replace in All Notes")
	tm.WaitFor("Find in all notes")
	tm.Type("Acme")
	tm.Press("enter")
	tm.WaitFor("Replace “Acme” with")
	tm.Type("Zenith")
	tm.Press("enter")
	tm.WaitFor("Whole words: 2 matches in 2 notes")
	tm.Press("enter")
	tm.WaitFor("Replace in 2 notes")
	tm.Press("enter")
	tm.WaitForFunc("A.md rewritten", func(*rig.Screen) bool {
		return harness.ReadFile(t, filepath.Join(dir, "A.md")) == "Zenith ships.\n"
	})

	tm.Press("ctrl+r")
	tm.Type("Zenith")
	tm.WaitFor("All Notes")
	tm.ClickText("All Notes")
	tm.WaitFor("Find in all notes")
	tm.Press("enter")
	tm.WaitFor("Replace “Zenith” with")
	tm.Type("Orbit")
	tm.Press("enter")
	tm.WaitFor("Whole words: 2 matches in 2 notes")
}
