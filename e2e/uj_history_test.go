package e2e

import (
	"path/filepath"
	"strings"
	"testing"

	"mdoffice/e2e/rig"
)

var noGit = []string{"PATH=/nonexistent"}

func TestUJPreviousVersionWorksWithoutGit(t *testing.T) {
	t.Parallel()
	dir := vaultWith(t, map[string]string{"trip.md": "# Trip\n\nThe river is wide.\n"})
	file := filepath.Join(dir, "trip.md")
	tm := start(t, launch{dir: dir, args: []string{"trip.md"}, cols: 220, rows: 30, env: noGit})
	tm.WaitFor("The river is wide.")
	tm.Press("ctrl+end")
	tm.Type("We cross at dawn.")
	waitFileContains(t, file, "dawn")
	runCompare(tm, "previous version", "Compare with Previous Version")
	s := tm.WaitFor("· before your edits")
	for _, want := range []string{"Compare trip.md with", "Today"} {
		if !s.Contains(want) {
			t.Fatalf("version list lacks %q:\n%s", want, s.Text())
		}
	}
	if s.Contains("· saved") {
		t.Fatalf("lists the version that matches the note now:\n%s", s.Text())
	}
	tm.Type("dawn")
	tm.WaitFor("No version matches that")
	tm.Press("ctrl+a")
	tm.Type("river")
	tm.WaitFor("before your edits")
	tm.Press("enter")
	s = tm.WaitFor("→ Now")
	if !s.Contains("b take back") || !s.Contains("dawn") {
		t.Fatalf("compare with the local version:\n%s", s.Text())
	}
	tm.Press("esc")
	tm.WaitGone("→ Now")
	quit(t, tm)
}

func TestUJReloadFromOutsideIsAnnouncedAndUndoable(t *testing.T) {
	t.Parallel()
	dir := vaultWith(t, map[string]string{"a.md": "my plan\n"})
	file := filepath.Join(dir, "a.md")
	tm := start(t, launch{dir: dir, args: []string{"a.md"}, config: autosaveOff, cols: 220})
	tm.WaitFor("my plan")
	writeFile(t, file, "their plan\n")
	tm.Blur()
	tm.Focus()
	s := tm.WaitFor("Reloaded a.md — changed outside MDO")
	if !s.Contains("View Changes") || !s.Contains("brings your text back") {
		t.Fatalf("reload toast:\n%s", s.Text())
	}
	tm.WaitFor("their plan")
	tm.ClickText("View Changes")
	s = tm.WaitFor("Yours before reload → Theirs")
	if !s.Contains("my plan") {
		t.Fatalf("reload changes:\n%s", s.Text())
	}
	tm.Press("esc")
	tm.WaitGone("Yours before reload → Theirs")
	tm.Press("ctrl+z")
	tm.WaitFor("my plan")
	tm.ExpectNoText("their plan")
	quitDiscardingAll(t, tm)
}

const rows = "row 1 apples\nrow 2 pears\nrow 3 plums\nrow 4 figs\nrow 5 limes\n"

func teammateChanged(t *testing.T, theirs string, edit func(tm *rig.Term)) (*rig.Term, string) {
	t.Helper()
	dir := vaultWith(t, map[string]string{"list.md": rows})
	file := filepath.Join(dir, "list.md")
	tm := start(t, launch{dir: dir, args: []string{"list.md"}, config: autosaveOff, cols: 220, rows: 30})
	tm.WaitFor("row 5 limes")
	edit(tm)
	writeFile(t, file, theirs)
	tm.Blur()
	tm.Focus()
	s := tm.WaitFor("File changed on disk", slowWait)
	for _, want := range []string{"Merge Both", "Reload from disk", "Save As…", "Keep This Version", "View Changes"} {
		if !s.Contains(want) {
			t.Fatalf("dialog lacks %q:\n%s", want, s.Text())
		}
	}
	return tm, file
}

func editRow(tm *rig.Term, row int, text string) {
	tm.Press("ctrl+home")
	for range row - 1 {
		tm.Press("down")
	}
	tm.Press("end")
	tm.Type(text)
	tm.WaitFor(text)
}

func TestUJMergeBothKeepsBothPeoplesRows(t *testing.T) {
	t.Parallel()
	theirs := strings.Replace(strings.Replace(rows, "apples", "APPLES", 1), "pears", "PEARS", 1)
	tm, file := teammateChanged(t, theirs, func(tm *rig.Term) { editRow(tm, 4, " and dates") })
	tm.ClickText("Merge Both")
	tm.WaitGone("File changed on disk")
	s := tm.WaitFor("Merged your changes")
	for _, want := range []string{"row 1 APPLES", "row 2 PEARS", "row 4 figs and dates"} {
		if !s.Contains(want) {
			t.Fatalf("merge lost %q:\n%s", want, s.Text())
		}
	}
	tm.Press("ctrl+s")
	tm.WaitForFunc("saved", func(*rig.Screen) bool {
		return readFile(t, file) == "row 1 APPLES\nrow 2 PEARS\nrow 3 plums\nrow 4 figs and dates\nrow 5 limes\n"
	})
	quit(t, tm)
}

func TestUJMergeBothShowsConflictsToPickFrom(t *testing.T) {
	t.Parallel()
	theirs := strings.Replace(rows, "plums", "PLUMS", 1)
	tm, file := teammateChanged(t, theirs, func(tm *rig.Term) { editRow(tm, 3, " ripe") })
	tm.ClickText("Merge Both")
	s := tm.WaitFor("Theirs (from disk) → Yours")
	for _, want := range []string{"u use theirs", "k keep yours", "PLUMS", "plums ripe"} {
		if !s.Contains(want) {
			t.Fatalf("conflict view lacks %q:\n%s", want, s.Text())
		}
	}
	if s.Contains("take back") {
		t.Fatalf("conflict view says take back:\n%s", s.Text())
	}
	tm.Press("k")
	tm.WaitFor("no changes")
	tm.Press("esc")
	tm.WaitGone("Theirs (from disk) → Yours")
	tm.ExpectText("row 3 plums ripe")
	tm.Press("ctrl+s")
	tm.WaitForFunc("saved", func(*rig.Screen) bool { return strings.Contains(readFile(t, file), "plums ripe") })
	quit(t, tm)
}

func TestUJConflictCanUseTheirs(t *testing.T) {
	t.Parallel()
	theirs := strings.Replace(rows, "plums", "PLUMS", 1)
	tm, _ := teammateChanged(t, theirs, func(tm *rig.Term) { editRow(tm, 3, " ripe") })
	tm.ClickText("Merge Both")
	tm.WaitFor("Theirs (from disk) → Yours")
	tm.Press("u")
	tm.WaitFor("no changes")
	tm.Press("esc")
	tm.WaitGone("Theirs (from disk) → Yours")
	tm.WaitFor("row 3 PLUMS")
	tm.ExpectNoText("ripe")
	quitDiscardingAll(t, tm)
}

func TestUJCompareWithAnotherNoteCanUseItsText(t *testing.T) {
	t.Parallel()
	dir := vaultWith(t, map[string]string{"trip.md": proseNote, "ideas.md": "# Trip\n\nPack heavy.\n"})
	tm := start(t, launch{dir: dir, args: []string{"trip.md"}, cols: 220, rows: 30, config: autosaveOff})
	tm.WaitFor("Pack light.")
	runCompare(tm, "compare another", "Compare with Another Note")
	tm.WaitFor("Compare trip.md with")
	tm.Type("ideas")
	tm.WaitForFunc("the note list", func(s *rig.Screen) bool { return s.Contains("ideas.md") && !s.Contains("Searching") })
	tm.Press("enter")
	s := tm.WaitFor("ideas.md → trip.md")
	if !s.Contains("u use this") {
		t.Fatalf("no use-this key:\n%s", s.Text())
	}
	for range 3 {
		tm.Press("u")
	}
	tm.WaitFor("no changes")
	tm.WaitFor("There is no change here")
	tm.Press("esc")
	tm.WaitGone("ideas.md → trip.md")
	tm.WaitFor("Pack heavy.")
	tm.Press("ctrl+z")
	tm.WaitFor("Pack light.")
	quitDiscardingAll(t, tm)
}

func TestUJCompareWithEarlierTodayAnswersWhatChanged(t *testing.T) {
	t.Parallel()
	home := t.TempDir()
	dir := vaultWith(t, map[string]string{"trip.md": proseNote})
	tm := start(t, launch{home: home, dir: dir, args: []string{"trip.md"}, cols: 220, rows: 30, env: noGit})
	tm.WaitFor("Pack light.")
	tm.Press("ctrl+end")
	tm.Type("Bring maps.")
	waitFileContains(t, filepath.Join(dir, "trip.md"), "maps")
	quit(t, tm)

	tm = start(t, launch{home: home, dir: dir, args: []string{"trip.md"}, cols: 220, rows: 30, env: noGit})
	tm.WaitFor("Bring maps.")
	tm.ClickText("Edit")
	tm.WaitFor("Undo")
	tm.ClickText("Compare")
	tm.WaitFor("Compare with Earlier Today…")
	tm.ClickText("Compare with Earlier Today…")
	s := tm.WaitFor("→ Now")
	if !s.Contains("Bring maps.") || !s.Contains("change 1 of 1") {
		t.Fatalf("earlier today starts at the first version of today:\n%s", s.Text())
	}
	tm.Press("esc")
	tm.WaitGone("→ Now")
	tm.Type("Also snacks. ")
	waitFileContains(t, filepath.Join(dir, "trip.md"), "snacks")
	runCompare(tm, "earlier today", "Compare with Earlier Today")
	tm.WaitForFunc("the edits since this morning", func(s *rig.Screen) bool {
		return s.Contains("→ Now") && s.Contains("Also snacks.") && s.Contains("Bring maps.")
	})
	tm.Press("esc")
	quit(t, tm)
}

func TestUJPreviousVersionWorksWithTheGitPluginOff(t *testing.T) {
	t.Parallel()
	dir := vaultWith(t, map[string]string{"trip.md": "# Trip\n\nThe river is wide.\n"})
	file := filepath.Join(dir, "trip.md")
	tm := start(t, launch{dir: dir, args: []string{"trip.md"}, cols: 220, rows: 30, config: disabledConfig("git")})
	tm.WaitFor("The river is wide.")
	tm.Press("ctrl+end")
	tm.Type("We cross at dawn.")
	waitFileContains(t, file, "dawn")
	runCompare(tm, "previous version", "Compare with Previous Version")
	tm.WaitFor("Compare trip.md with")
	tm.WaitFor("· before your edits")
	tm.Type("river")
	tm.Press("enter")
	s := tm.WaitFor("→ Now")
	if !s.Contains("b take back") {
		t.Fatalf("compare with the local version:\n%s", s.Text())
	}
	tm.Press("esc")
	tm.WaitGone("→ Now")
	quit(t, tm)
}
