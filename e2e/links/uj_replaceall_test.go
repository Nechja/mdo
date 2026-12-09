package links_test

import (
	"path/filepath"
	"testing"

	"mdoffice/e2e/harness"
	"mdoffice/e2e/rig"
)

func TestUJReplaceInAllNotesListsTheNotesAndUndoesInOneStep(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	harness.WriteTree(t, dir, map[string]string{
		"A.md": "Jon met Jonas.\n",
		"B.md": "# B\n\nJon again.\n",
		"C.md": "Jon stays.\n",
	})
	tm := openNote(t, harness.Launch{Dir: dir, Config: bare(darkTheme), Cols: 160, Rows: 30}, "B.md", "Jon again.")
	tm.Press("ctrl+t")
	tm.WaitFor("Find Anything")
	tm.Type("Jon")
	tm.WaitFor("Ctrl+R replace in all")
	tm.Press("ctrl+r")
	tm.WaitFor("Replace “Jon” with")
	tm.Type("John")
	tm.Press("enter")
	tm.WaitFor("Whole words: 3 matches in 3 notes")
	tm.Press("enter")
	s := tm.WaitFor("Replace in 3 notes")
	for _, want := range []string{"[x] A.md", "[x] B.md", "[x] C.md"} {
		if !s.Contains(want) {
			t.Fatalf("checklist lacks %q:\n%s", want, s.Text())
		}
	}
	tm.Type("C.md")
	tm.WaitGone("[x] A.md")
	tm.Press("enter")
	tm.WaitFor("[ ] C.md")
	tm.WaitFor("Replace in 2 notes")
	tm.Press("ctrl+home")
	tm.Press("enter")
	s = tm.WaitFor("Replaced 2 occurrences in 2 notes")
	if s.Contains("not saved") || !s.Contains("Undo Replace in 2 notes") {
		t.Fatalf("replace toast:\n%s", s.Text())
	}
	tm.WaitFor("John again.")
	tm.WaitForFunc("A.md rewritten on disk", func(*rig.Screen) bool {
		return harness.ReadFile(t, filepath.Join(dir, "A.md")) == "John met Jonas.\n"
	})
	if got := harness.ReadFile(t, filepath.Join(dir, "C.md")); got != "Jon stays.\n" {
		t.Fatalf("unticked note changed: %q", got)
	}
	tm.ClickText("Undo Replace in 2 notes")
	tm.WaitFor("Jon again.")
	tm.WaitForFunc("A.md restored on disk", func(*rig.Screen) bool {
		return harness.ReadFile(t, filepath.Join(dir, "A.md")) == "Jon met Jonas.\n"
	})
	tm.Press("ctrl+end")
	tm.Type("More.")
	runPalette(tm, "Compare with Previous Version")
	tm.WaitFor("before replacing “Jon” with “John”")
	tm.Press("esc")
}
