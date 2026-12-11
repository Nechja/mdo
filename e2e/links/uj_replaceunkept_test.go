package links_test

import (
	"path/filepath"
	"testing"

	"mdoffice/e2e/harness"
)

func TestUJReplaceInAllNotesLeavesANoteItCannotKeepUntouched(t *testing.T) {
	t.Parallel()
	home := t.TempDir()
	harness.WriteFile(t, filepath.Join(home, ".config", "mdo", "history"), "not a folder")
	dir := t.TempDir()
	closed := "Acme ships in März.\nAcme again.\n"
	harness.WriteTree(t, dir, map[string]string{
		"Lieferung.md": closed,
		"B.md":         "# B\n\nOther words.\n",
	})
	tm := openNote(t, harness.Launch{Dir: dir, Home: home, Config: bare(darkTheme), Cols: 140, Rows: 30}, "B.md", "Other words.")
	runPalette(tm, "Replace in All Notes")
	tm.WaitFor("Find in all notes")
	tm.Type("Acme")
	tm.Press("enter")
	tm.WaitFor("Replace “Acme” with")
	tm.Type("Zenith")
	tm.Press("enter")
	tm.WaitFor("Whole words: 2 matches in 1 note")
	tm.Press("enter")
	tm.WaitFor("Replace in 1 note")
	tm.Press("enter")
	if sc := tm.WaitFor("not updated: version not saved"); !sc.Contains("Lieferung.md") || sc.Contains("Replaced 0") {
		t.Fatalf("the toast does not name the note alone:\n%s", sc.Text())
	}
	if got := harness.ReadFile(t, filepath.Join(dir, "Lieferung.md")); got != closed {
		t.Fatalf("a note with no kept copy was rewritten: %q", got)
	}
}
