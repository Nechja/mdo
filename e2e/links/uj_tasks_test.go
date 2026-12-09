package links_test

import (
	"path/filepath"
	"testing"

	"mdoffice/e2e/harness"
)

func TestUJOpenTasksMentioningAPerson(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	harness.WriteFile(t, filepath.Join(dir, "people", "Bob.md"), "# Bob\n\nfriend from work\n")
	harness.WriteFile(t, filepath.Join(dir, "journal", "Mon.md"), "# Mon\n\n- [ ] call [[Bob]] about the budget\n- [x] email Bob the slides\n- [/] review @Bob draft\n\nBob said hi\n")
	harness.WriteFile(t, filepath.Join(dir, "journal", "Tue.md"), "# Tue\n\n- [ ] buy milk\n")
	tm := openNote(t, harness.Launch{Dir: dir, Config: bare(darkTheme), Cols: 120, Rows: 36}, "people/Bob.md", "friend from work")
	runPalette(tm, "Open Tasks Mentioning This Note")
	tm.WaitFor(`task:open "Bob"`)
	tm.WaitFor("call [[Bob]] about the budget")
	tm.WaitFor("review @Bob draft")
	tm.WaitFor("2 lines in 1 note")
	tm.ExpectNoText("journal/Tue")
	tm.Press("esc")
}
