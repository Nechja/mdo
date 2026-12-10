package e2e

import (
	"path/filepath"
	"strings"
	"testing"

	"mdoffice/e2e/rig"
)

func TestUJFolderSetupNotOfferedInHomeOrRepoSubfolders(t *testing.T) {
	t.Parallel()
	home := t.TempDir()
	writeFile(t, filepath.Join(home, "notes.md"), "# Notes\n")
	tm := start(t, launch{home: home, dir: home, cols: 140, rows: 44})
	tm.WaitFor("(the folder you started mdo in)")
	tm.ExpectNoText("Set Up This Folder…")
	paletteQuery(tm, "Set Up This")
	tm.WaitFor("No matching commands")
	quit(t, tm)

	repo := t.TempDir()
	writeFile(t, filepath.Join(repo, ".git", "HEAD"), "ref: refs/heads/main\n")
	writeFile(t, filepath.Join(repo, "go.mod"), "module shop\n")
	writeFile(t, filepath.Join(repo, "docs", "guide.md"), "# Guide\n")
	docs := start(t, launch{dir: filepath.Join(repo, "docs"), cols: 140, rows: 44})
	docs.WaitFor("(the folder you started mdo in)")
	docs.ExpectNoText("Set Up This Folder…")
	quit(t, docs)
}

func TestUJFolderSetupWaitsForNotes(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	tm := start(t, launch{dir: dir, cols: 140, rows: 44})
	tm.WaitFor("(the folder you started mdo in)")
	tm.ExpectNoText("Set Up This Folder…")
	quit(t, tm)
}

func TestUJFolderSetupFindsTheDailyTemplateAndRenamesTheCommand(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	writeFile(t, filepath.Join(dir, "Daily", "01-11-2026.md"), "# a\n")
	writeFile(t, filepath.Join(dir, "Daily", "02-11-2026.md"), "# b\n")
	writeFile(t, filepath.Join(dir, "Daily", "03-11-2026.md"), "# c\n")
	writeFile(t, filepath.Join(dir, "Templates", "Daily.md"), "# {{date}}\n")
	tm := start(t, launch{dir: dir, cols: 140, rows: 44})
	tm.ClickText("Set Up This Folder…")
	tm.WaitFor("the daily template Templates/Daily.md")
	tm.Press("enter")
	tm.WaitForFunc(".mdo written", func(*rig.Screen) bool {
		return strings.Contains(readFileQuiet(filepath.Join(dir, ".mdo")), `template = "Templates/Daily.md"`)
	})
	paletteQuery(tm, "Folder Sett")
	tm.WaitFor("File: Folder Settings…")
	tm.ExpectNoText("Set Up This Folder…")
	quit(t, tm)
}

func TestUJFolderSetupPreferencesSearchFocusesTheButton(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	writeFile(t, filepath.Join(dir, "Templates", "Meeting.md"), "# Meeting\n")
	tm := start(t, launch{dir: dir, cols: 140, rows: 44})
	tm.WaitFor("Start")
	tm.Press("shift+f9")
	tm.WaitFor("Search settings, shortcuts and plugins")
	tm.Type("Set Up This")
	tm.Press("enter")
	tm.WaitStable(300e6)
	if readFileQuiet(filepath.Join(dir, ".mdo")) != "" {
		t.Fatal("Enter in the search box set up the folder")
	}
	tm.Press("enter")
	tm.WaitFor("emplates in")
	tm.Press("enter")
	tm.WaitForFunc(".mdo written", func(*rig.Screen) bool {
		return strings.Contains(readFileQuiet(filepath.Join(dir, ".mdo")), `templates_folder = "Templates"`)
	})
	tm.Press("esc")
	tm.WaitFor("Search settings, shortcuts and plugins")
	tm.Press("esc")
	tm.WaitGone("Search settings, shortcuts and plugins")
	quit(t, tm)
}

func TestUJFolderSetupHostileMdoGetsOneNotice(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	writeFile(t, filepath.Join(dir, ".mdo"), "[daily]\nfolder = \"../../outside\"\ntemplate = \"/etc/passwd\"\n[notes]\ntemplates_folder = \"~/secrets\"\nfolder = \"C:/x\"\n")
	writeFile(t, filepath.Join(dir, "Home.md"), "# Home\n")
	tm := start(t, launch{dir: dir, args: []string{"Home.md"}, cols: 140, rows: 44})
	s := tm.WaitFor("4 settings in .mdo ignored")
	if strings.Contains(s.Text(), dir) {
		t.Fatalf("the notice shows an absolute path:\n%s", s.Text())
	}
	tm.WaitFor("Open .mdo")
	tm.ClickText("Open .mdo")
	tm.WaitFor("../../outside")
	quit(t, tm)
}
