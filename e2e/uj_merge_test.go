package e2e

import (
	"path/filepath"
	"strings"
	"testing"

	"mdoffice/e2e/rig"
)

const diary = "# Diary\n\nIt rained on Tuesday. We stayed in and read.\n"

func TestUJMergeBothIsTheDefaultAndJoinsSentencesInOneParagraph(t *testing.T) {
	t.Parallel()
	dir := vaultWith(t, map[string]string{"diary.md": diary})
	file := filepath.Join(dir, "diary.md")
	tm := start(t, launch{dir: dir, args: []string{"diary.md"}, config: autosaveOff, cols: 160, rows: 30})
	tm.WaitFor("It rained on Tuesday.")
	tm.Press("down", "down")
	for range 3 {
		tm.Press("ctrl+right")
	}
	tm.Type(" grey")
	tm.WaitFor("on grey Tuesday")
	writeFile(t, file, strings.Replace(diary, "and read.", "and read. The cat slept all day.", 1))
	tm.Blur()
	tm.Focus()
	tm.WaitFor("File changed on disk", slowWait)
	tm.WaitGone("waiting until you stop typing")
	tm.Press("enter")
	s := tm.WaitFor("Merged your changes")
	if !s.Contains("It rained on grey Tuesday. We stayed in and read. The cat slept all day.") {
		t.Fatalf("sentence edits were not merged:\n%s", s.Text())
	}
	quitDiscardingAll(t, tm)
}

func openRowConflict(t *testing.T) *rig.Term {
	t.Helper()
	theirs := strings.Replace(rows, "plums", "PLUMS", 1)
	tm, _ := teammateChanged(t, theirs, func(tm *rig.Term) { editRow(tm, 3, " ripe") })
	tm.ClickText("Merge Both")
	tm.WaitFor("Theirs (from disk) → Yours")
	return tm
}

func TestUJConflictKeysMeanTheSameAsEverywhereElse(t *testing.T) {
	t.Parallel()
	tm := openRowConflict(t)
	s := tm.Screen()
	for _, want := range []string{"list.md · Theirs (from disk) → Yours", "u use theirs", "k keep yours", "a keep both"} {
		if !s.Contains(want) {
			t.Fatalf("conflict view lacks %q:\n%s", want, s.Text())
		}
	}
	for _, unwanted := range []string{"take back", "keep mine", "on disk)"} {
		if s.Contains(unwanted) {
			t.Fatalf("conflict view shows %q:\n%s", unwanted, s.Text())
		}
	}
	tm.Press("a")
	tm.WaitFor("no changes")
	tm.Press("esc")
	tm.WaitGone("Theirs (from disk) → Yours")
	s = tm.WaitFor("row 3 PLUMS")
	if !s.Contains("row 3 plums ripe") || s.Contains("PLUMS row 3") {
		t.Fatalf("keep both lost a side:\n%s", s.Text())
	}
	tm.ExpectNoText("Resolve")
	quitDiscardingAll(t, tm)
}

func TestUJLeftConflictStaysInTheStatusBarAndSaveWarns(t *testing.T) {
	t.Parallel()
	tm := openRowConflict(t)
	tm.Press("esc")
	tm.WaitGone("Theirs (from disk) → Yours")
	tm.WaitFor("1 conflict · Resolve")
	tm.Press("ctrl+q")
	s := tm.WaitFor("still has 1 conflict")
	if !s.Contains("Save changes to list.md?") {
		t.Fatalf("quit does not mention the conflict:\n%s", s.Text())
	}
	tm.ClickText("Cancel")
	tm.WaitGone("still has 1 conflict")
	tm.Press("ctrl+s")
	s = tm.WaitFor("Unresolved conflict")
	if !s.Contains("Save Anyway") || !s.Contains("Resolve") {
		t.Fatalf("save does not warn:\n%s", s.Text())
	}
	tm.ClickText("Resolve")
	tm.WaitFor("Theirs (from disk) → Yours")
	tm.Press("u")
	tm.WaitFor("no changes")
	tm.Press("esc")
	tm.WaitGone("Theirs (from disk) → Yours")
	tm.WaitFor("row 3 PLUMS")
	tm.ExpectNoText("1 conflict")
	tm.Press("ctrl+s")
	tm.WaitFor("Saved list.md")
	quit(t, tm)
}

func TestUJPreviousVersionCanKeepBothParagraphs(t *testing.T) {
	t.Parallel()
	dir := vaultWith(t, map[string]string{"trip.md": "# Trip\n\nWe leave on Friday. Pack light.\n"})
	file := filepath.Join(dir, "trip.md")
	tm := start(t, launch{dir: dir, args: []string{"trip.md"}, cols: 220, rows: 30, env: noGit})
	tm.WaitFor("Pack light.")
	tm.Press("ctrl+end", "up", "home", "shift+end")
	tm.Type("We leave on Friday. Pack heavy. Bring maps.")
	waitFileContains(t, file, "maps")
	runCompare(tm, "previous version", "Compare with Previous Version")
	tm.WaitFor("before your edits")
	tm.Type("yesterday")
	tm.WaitFor("No version matches that")
	tm.Press("ctrl+a")
	tm.Type("today")
	tm.WaitFor("before your edits")
	tm.Press("enter")
	s := tm.WaitFor("→ Now")
	for _, want := range []string{"b take back", "a keep both", "r restore all"} {
		if !s.Contains(want) {
			t.Fatalf("version compare lacks %q:\n%s", want, s.Text())
		}
	}
	if s.Contains("u use") {
		t.Fatalf("version compare offers u:\n%s", s.Text())
	}
	tm.Press("a")
	tm.WaitFor("Kept both")
	tm.Press("esc")
	tm.WaitGone("→ Now")
	tm.WaitFor("We leave on Friday. Pack light. Pack heavy. Bring maps.")
	quit(t, tm)
}

func TestUJFileChangedViewChangesSaysWhoseEachChangeIs(t *testing.T) {
	t.Parallel()
	theirs := strings.Replace(rows, "apples", "APPLES", 1)
	tm, _ := teammateChanged(t, theirs, func(tm *rig.Term) { editRow(tm, 5, " sour") })
	tm.ClickText("View Changes")
	s := tm.WaitFor("list.md · Theirs (from disk) → Yours")
	if !s.Contains("change 1 of 2 · theirs") || !s.Contains("u use theirs") {
		t.Fatalf("first change:\n%s", s.Text())
	}
	tm.Press("n")
	tm.WaitFor("change 2 of 2 · yours")
	tm.Press("esc")
	tm.WaitFor("File changed on disk")
	tm.ClickText("Merge Both")
	tm.WaitFor("Merged your changes")
	quitDiscardingAll(t, tm)
}

func TestUJFileChangedWaitsForTheCellEditToFinish(t *testing.T) {
	t.Parallel()
	shop := "# Shop\n\n| Item | Cost |\n|------|-----:|\n| Milk | 2    |\n| Eggs | 3    |\n"
	dir := vaultWith(t, map[string]string{"Shop.md": shop})
	tm := start(t, launch{dir: dir, args: []string{"Shop.md"}, config: autosaveOff})
	tm.WaitFor("# Shop")
	tm.Press("ctrl+g")
	tm.Type("5")
	tm.Press("enter")
	tm.Press("alt+a")
	tm.WaitFor("Cell A2")
	tm.Press("right")
	tm.Type("25")
	tm.WaitFor("fx 25")
	writeFile(t, filepath.Join(dir, "Shop.md"), strings.Replace(shop, "Eggs", "Bread", 1))
	tm.Blur()
	tm.Focus()
	tm.Type("0")
	tm.WaitFor("fx 250")
	tm.ExpectNoText("File changed on disk")
	tm.Press("enter")
	tm.WaitFor("File changed on disk", slowWait)
	tm.WaitGone("waiting until you stop typing")
	tm.Press("enter")
	tm.WaitGone("File changed on disk")
	tm.WaitFor("Merged your changes")
	tm.Press("esc")
	tm.Press("ctrl+s")
	tm.WaitForFunc("saved", func(*rig.Screen) bool {
		got := readFile(t, filepath.Join(dir, "Shop.md"))
		return strings.Contains(got, "250") && strings.Contains(got, "Bread")
	})
	quit(t, tm)
}

func TestUJReloadViewSpeaksOfYoursAndTheirs(t *testing.T) {
	t.Parallel()
	dir := vaultWith(t, map[string]string{"a.md": "my plan\n"})
	tm := start(t, launch{dir: dir, args: []string{"a.md"}, cols: 220})
	tm.WaitFor("my plan")
	writeFile(t, filepath.Join(dir, "a.md"), "their plan\n")
	tm.Blur()
	tm.Focus()
	s := tm.WaitFor("Reloaded a.md")
	if !s.Contains("brings your text back into the file") {
		t.Fatalf("reload toast does not say undo rewrites the file:\n%s", s.Text())
	}
	tm.ClickText("View Changes")
	s = tm.WaitFor("Yours before reload → Theirs")
	if !s.Contains("b take back") || !s.Contains("r restore all") || s.Contains("u use") {
		t.Fatalf("reload view keys:\n%s", s.Text())
	}
	tm.Press("esc")
	quit(t, tm)
}

func TestUJAutosaveResumesOnceTheLastConflictIsResolved(t *testing.T) {
	t.Parallel()
	dir := vaultWith(t, map[string]string{"list.md": rows})
	file := filepath.Join(dir, "list.md")
	tm := start(t, launch{dir: dir, args: []string{"list.md"}, config: "[autosave]\nmode = \"after-delay\"\ndelay_ms = 4000\n", cols: 220, rows: 30})
	tm.WaitFor("row 5 limes")
	editRow(tm, 3, " ripe")
	writeFile(t, file, strings.Replace(rows, "plums", "PLUMS", 1))
	tm.Blur()
	tm.Focus()
	tm.WaitFor("File changed on disk", slowWait)
	tm.ClickText("Merge Both")
	tm.WaitFor("Theirs (from disk) → Yours")
	tm.Press("u")
	tm.WaitFor("no changes")
	tm.Press("esc")
	tm.WaitGone("Theirs (from disk) → Yours")
	tm.WaitFor("row 3 PLUMS")
	editRow(tm, 5, " sour")
	waitFileContains(t, file, "row 5 limes sour")
	if got := readFile(t, file); !strings.Contains(got, "row 3 PLUMS") || strings.Contains(got, "ripe") {
		t.Fatalf("autosave wrote the wrong side of the resolved conflict:\n%s", got)
	}
	quit(t, tm)
}
