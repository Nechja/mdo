package git_test

import (
	"testing"

	"mdoffice/e2e/harness"
	"mdoffice/e2e/rig"
)

func TestUJOpenChangesKeepsBothAndRestoresAll(t *testing.T) {
	t.Parallel()
	s := newRepo(t, map[string]string{"plan.md": "# Plan\n\nWe leave on Friday.\n\nPack light.\n"})
	s.write("plan.md", "# Plan\n\nWe leave on Sunday.\n\nPack light.\n")
	tm := s.open("plan.md", harness.Launch{Cols: 160, Rows: 30, Config: "[autosave]\nmode = \"off\"\n"})
	waitStatus(tm, "main ●1")
	runPalette(tm, "Git: Open Changes")
	tm.WaitFor("plan.md · Last commit → Now")
	tm.Press("a")
	tm.WaitFor("Kept both")
	tm.Press("esc")
	tm.WaitGone("Last commit → Now")
	sc := tm.WaitFor("We leave on Friday.")
	if !sc.Contains("We leave on Sunday.") {
		t.Fatalf("keep both lost a side:\n%s", sc.Text())
	}
	runPalette(tm, "Git: Open Changes")
	tm.WaitFor("Last commit → Now")
	tm.Press("r")
	tm.WaitFor("Restore This Version")
	tm.Press("enter")
	tm.WaitGone("Last commit → Now")
	tm.WaitForFunc("the committed text back", func(sc *rig.Screen) bool {
		return sc.Contains("We leave on Friday.") && !sc.Contains("Sunday")
	})
	tm.Press("ctrl+z")
	tm.WaitFor("We leave on Sunday.")
}
