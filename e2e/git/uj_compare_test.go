package git_test

import (
	"testing"

	"mdoffice/e2e/harness"
	"mdoffice/e2e/rig"
)

const (
	firstDraft  = "# Letter\n\nDear Sam, thank you for the lovely flowers.\n"
	secondDraft = "# Letter\n\nDear Sam, thank you for the beautiful flowers and the card.\n"
)

func TestUJCompareWithPreviousVersionRestoresAnUndoableBackup(t *testing.T) {
	t.Parallel()
	s := newRepo(t, map[string]string{"letter.md": firstDraft})
	s.write("letter.md", secondDraft)
	s.git("commit", "-qam", "vault backup: 2026-01-02 03:04 (letter.md)")
	tm := s.open("letter.md", harness.Launch{Cols: 120, Rows: 30, Config: "theme = \"" + darkTheme + "\"\n[autosave]\nmode = \"off\"\n"})
	waitStatus(tm, "main")
	tm.Press("ctrl+end")
	tm.Type(" Love, Ada")
	tm.WaitFor("Love, Ada")

	runPalette(tm, "Compare with Previous Version")
	sc := tm.WaitFor("Compare letter.md with")
	for _, want := range []string{"Initial notes", "backed up", "· commit"} {
		if !sc.Contains(want) {
			t.Fatalf("version picker lacks %q:\n%s", want, sc.Text())
		}
	}
	tm.Type("Initial")
	tm.WaitForFunc("one version left", func(sc *rig.Screen) bool { return !sc.Contains("backed up") })
	tm.Press("enter")
	sc = tm.WaitFor("→ Now")
	if !sc.Contains("lovely") || !sc.Contains("beautiful") || !sc.Contains("b take back") {
		t.Fatalf("compare with the first draft:\n%s", sc.Text())
	}
	tm.Press("r")
	tm.WaitFor("Restore This Version")
	tm.Press("enter")
	tm.WaitGone("→ Now")
	tm.WaitFor("lovely flowers.")
	tm.ExpectNoText("Love, Ada")
	if got := s.read("letter.md"); got != secondDraft {
		t.Fatalf("restoring wrote the file before saving: %q", got)
	}
	tm.Press("ctrl+z")
	tm.WaitFor("Love, Ada")
	tm.Press("ctrl+y")
	tm.WaitFor("lovely flowers.")
	tm.Press("ctrl+s")
	tm.WaitForFunc("saved", func(*rig.Screen) bool { return s.read("letter.md") == firstDraft })
	harness.Quit(t, tm)
}
