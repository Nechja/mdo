package e2e

import (
	"path/filepath"
	"testing"

	"mdoffice/e2e/rig"
)

func TestUJTreeRenameOffersToReplaceUnlinkedMentions(t *testing.T) {
	t.Parallel()
	dir := vaultWith(t, map[string]string{
		"Mira.md":  "# Mira\n",
		"Diary.md": "Met Mira today. See [[Mira]].\n",
		"Other.md": "Mira and a miracle.\n",
	})
	tm := start(t, launch{dir: dir, args: []string{"Diary.md"}, config: autosaveOff})
	tm.WaitFor("Met Mira today")
	rightClickTree(t, tm, "Mira.md")
	tm.ClickText("Rename…")
	tm.WaitFor("New name for Mira.md")
	tm.Press("ctrl+a")
	tm.Type("Mira Okafor.md")
	tm.Press("enter")
	tm.WaitFor("Renamed to Mira Okafor.md")
	tm.WaitFor("Also replace 2 unlinked mentions")
	tm.ClickText("Also replace 2 unlinked mentions")
	tm.WaitFor("Replaced 2 mentions in 2 notes")
	tm.WaitFor("Met Mira Okafor today. See [[Mira Okafor]].")
	tm.WaitForFunc("Other.md rewritten on disk", func(*rig.Screen) bool {
		return readFile(t, filepath.Join(dir, "Other.md")) == "Mira Okafor and a miracle.\n"
	})
}

func TestUJTreeRenameOfAPictureOffersNoMentions(t *testing.T) {
	t.Parallel()
	dir := vaultWith(t, map[string]string{"todo.png": "png", "b.md": "beta todo list\n"})
	tm := start(t, launch{dir: dir, args: []string{"b.md"}, config: autosaveOff})
	tm.WaitFor("beta todo list")
	rightClickTree(t, tm, "todo.png")
	tm.ClickText("Rename…")
	tm.WaitFor("New name for todo.png")
	tm.Press("ctrl+a")
	tm.Type("done.png")
	tm.Press("enter")
	tm.WaitFor("Renamed to done.png")
	tm.ExpectNoText("Also replace")
	if readFile(t, filepath.Join(dir, "done.png")) != "png" {
		t.Fatal("done.png missing after the rename")
	}
}
