package e2e

import (
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"mdoffice/e2e/rig"
)

const proseNote = "# Trip\n\nWe leave on Friday morning and drive to the coast with the dogs, stopping for lunch somewhere quiet along the way.\n\nPack light.\n"

func runCompare(tm *rig.Term, query, title string) {
	tm.Press("f1")
	tm.WaitFor("Type a command")
	tm.Type(query)
	tm.WaitFor(title)
	tm.Press("enter")
	tm.WaitGone("Command Palette")
}

func proseVault(t *testing.T) (*rig.Term, string) {
	t.Helper()
	dir := vaultWith(t, map[string]string{"trip.md": proseNote, "ideas.md": "# Trip\n\nPack heavy.\n"})
	tm := start(t, launch{dir: dir, args: []string{"trip.md"}, cols: 120, rows: 30, config: autosaveOff})
	tm.WaitFor("Pack light.")
	return tm, filepath.Join(dir, "trip.md")
}

func editSunday(tm *rig.Term) {
	tm.Press("down")
	tm.Press("down")
	tm.Press("ctrl+right")
	tm.Press("ctrl+right")
	tm.Press("ctrl+right")
	tm.Press("ctrl+shift+right")
	tm.Type(" Sunday")
	tm.WaitFor("leave on Sunday")
}

func TestUJCompareWithSavedVersionReadsLikeProse(t *testing.T) {
	t.Parallel()
	tm, _ := proseVault(t)
	editSunday(tm)
	runCompare(tm, "what changed", "Compare with Saved Version")
	s := tm.WaitFor("trip.md · Saved → Now")
	for _, want := range []string{"change 1 of 1", "n/p next/prev", "t inline", "Esc close", "Friday", "Sunday", "b take back", "a keep both"} {
		if !s.Contains(want) {
			t.Fatalf("compare lacks %q:\n%s", want, s.Text())
		}
	}
	for _, unwanted := range []string{"@@", "ignore whitespace", "hunk"} {
		if s.Contains(unwanted) {
			t.Fatalf("compare shows dev wording %q:\n%s", unwanted, s.Text())
		}
	}
	tm.Press("t")
	tm.WaitFor("t side by side")
	tm.Press("esc")
	tm.WaitGone("Saved → Now")
	tm.ExpectText("leave on Sunday")
	quitDiscardingAll(t, tm)
}

func TestUJTakeAChangeBackAndRestoreAreUndoable(t *testing.T) {
	t.Parallel()
	tm, file := proseVault(t)
	editSunday(tm)
	runCompare(tm, "compare saved", "Compare with Saved Version")
	tm.WaitFor("Saved → Now")
	tm.Press("b")
	tm.WaitFor("no changes")
	tm.Press("esc")
	tm.WaitGone("Saved → Now")
	tm.WaitFor("leave on Friday")
	tm.ExpectNoText("Sunday")
	tm.Press("ctrl+z")
	tm.WaitFor("leave on Sunday")

	runCompare(tm, "compare saved", "Compare with Saved Version")
	tm.WaitFor("Saved → Now")
	tm.Press("r")
	tm.WaitFor("Restore This Version")
	tm.Press("enter")
	tm.WaitGone("Saved → Now")
	tm.WaitFor("leave on Friday")
	tm.Press("ctrl+z")
	tm.WaitFor("leave on Sunday")
	tm.Press("ctrl+y")
	tm.WaitFor("leave on Friday")
	tm.Press("ctrl+s")
	tm.WaitForFunc("saved", func(s *rig.Screen) bool { return readFile(t, file) == proseNote })
	quit(t, tm)
}

func TestUJUnsavedDialogCanShowTheChanges(t *testing.T) {
	t.Parallel()
	tm, file := proseVault(t)
	editSunday(tm)
	tm.Press("ctrl+w")
	tm.WaitFor("Don't Save")
	tm.ClickText("View Changes")
	s := tm.WaitFor("trip.md · Saved → Now")
	if !s.Contains("Friday") || !s.Contains("Sunday") {
		t.Fatalf("changes not shown:\n%s", s.Text())
	}
	tm.Press("esc")
	tm.WaitFor("Save changes to trip.md?")
	tm.ClickText("Don't Save")
	tm.WaitGone("Pack light.")
	expectFile(t, file, proseNote)
	quit(t, tm)
}

func TestUJFileChangedOnDiskCanShowTheChanges(t *testing.T) {
	t.Parallel()
	tm, file := externalConflict(t)
	tm.ClickText("View Changes")
	s := tm.WaitFor("a.md · Theirs (from disk) → Yours")
	if !s.Contains("theirs") || !s.Contains("mine one") {
		t.Fatalf("changes not shown:\n%s", s.Text())
	}
	tm.Focus()
	tm.Press("esc")
	tm.WaitFor("File changed on disk")
	tm.ClickText("Keep This Version")
	tm.WaitGone("File changed on disk")
	tm.ExpectNoText("Keep This Version")
	tm.ExpectText("mine one")
	expectFile(t, file, "theirs\n")
	quitDiscardingAll(t, tm)
}

func TestUJCompareWithAnotherNote(t *testing.T) {
	t.Parallel()
	tm, _ := proseVault(t)
	runCompare(tm, "compare another", "Compare with Another Note")
	tm.WaitFor("Compare trip.md with")
	tm.Type("ideas")
	tm.WaitForFunc("the note list", func(s *rig.Screen) bool { return s.Contains("ideas.md") && !s.Contains("Searching") })
	tm.Press("enter")
	s := tm.WaitFor("ideas.md → trip.md")
	if !s.Contains("Pack heavy.") || !s.Contains("Pack light.") {
		t.Fatalf("notes not compared:\n%s", s.Text())
	}
	if s.Contains("r restore") {
		t.Fatalf("offers to restore another note over this one:\n%s", s.Text())
	}
	tm.Press("esc")
	tm.WaitGone("ideas.md → trip.md")
	quit(t, tm)
}

func TestUJCompareWithPreviousVersionExplainsBackup(t *testing.T) {
	t.Parallel()
	tm, _ := proseVault(t)
	runCompare(tm, "versions", "Compare with Previous Version")
	s := tm.WaitFor("no earlier versions yet")
	if _, err := exec.LookPath("git"); err == nil && !strings.Contains(s.Text(), "Set Up Backup") {
		t.Fatalf("no backup offer:\n%s", s.Text())
	}
	quit(t, tm)
}

func TestUJEditMenuHasCompare(t *testing.T) {
	t.Parallel()
	tm, _ := proseVault(t)
	tm.ClickText("Edit")
	tm.WaitFor("Undo")
	tm.ClickText("Compare")
	s := tm.WaitFor("Compare with Saved Version")
	for _, want := range []string{"Compare with Previous Version…", "Compare with Another Note…"} {
		if !s.Contains(want) {
			t.Fatalf("Compare submenu lacks %q:\n%s", want, s.Text())
		}
	}
	tm.Press("esc")
	tm.Press("esc")
	quit(t, tm)
}

func TestUJCompareADeckOnItsMarkdown(t *testing.T) {
	t.Parallel()
	deck := "---\ndeck: true\n---\n\n# One\n\n---\n\n# Two\n"
	dir := vaultWith(t, map[string]string{"Week 1.md": deck})
	tm := start(t, launch{dir: dir, args: []string{"Week 1.md"}, cols: 120, rows: 30, config: autosaveOff})
	tm.WaitFor("# Two")
	tm.Press("ctrl+end")
	tm.Type("Three slides")
	tm.WaitFor("Three slides")
	runCompare(tm, "compare with saved", "Compare with Saved Version")
	s := tm.WaitFor("Week 1.md · Saved → Now")
	if !s.Contains("# One") || !s.Contains("Three slides") || !s.Contains("change 1 of 1") {
		t.Fatalf("deck compare:\n%s", s.Text())
	}
	tm.Press("esc")
	tm.WaitGone("Saved → Now")
	quitDiscardingAll(t, tm)
}
