package e2e

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"mdoffice/e2e/rig"
)

func TestUJSetupWelcomeSaysWhichFolderAndSetsItUp(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	for _, day := range []string{"01-11-2026", "02-11-2026", "03-11-2026", "16-11-2026"} {
		writeFile(t, filepath.Join(dir, "Daily", day+".md"), "# "+day+"\n")
	}
	writeFile(t, filepath.Join(dir, "Templates", "Meeting.md"), "# Meeting\n")
	writeFile(t, filepath.Join(dir, "Home.md"), "# Home\n")
	tm := start(t, launch{dir: dir, cols: 140, rows: 44})
	tm.WaitFor("Start")
	tm.WaitFor("Opened " + filepath.Base(dir) + " (the folder you started mdo in)")
	tm.WaitFor("Set Up This Folder…")
	tm.ClickText("Set Up This Folder…")
	tm.WaitFor("Search settings, shortcuts and plugins")
	tm.WaitFor("your settings file, for every folder")
	tm.Press("ctrl+f", "ctrl+a")
	tm.Type("Set Up This Folder")
	tm.Press("enter")
	tm.WaitFor("Found daily notes in Daily/ (DD-MM-YYYY) and templates in Templates/")
	tm.Press("enter")
	tm.WaitForFunc(".mdo written", func(*rig.Screen) bool {
		data := readFileQuiet(filepath.Join(dir, ".mdo"))
		return strings.Contains(data, `folder = "Daily"`) && strings.Contains(data, `format = "DD-MM-YYYY"`) && strings.Contains(data, `templates_folder = "Templates"`)
	})
	tm.Press("ctrl+f", "ctrl+a", "backspace")
	tm.WaitFor(".mdo in this folder")
	tm.Press("esc")
	tm.WaitGone("Search settings, shortcuts and plugins")
	tm.WaitGone("Set Up This Folder…")
	tm.ExpectText("(the folder you started mdo in)")
	if config := readFile(t, filepath.Join(tm.ConfigDir(), "config.toml")); strings.Contains(config, "Daily") {
		t.Fatalf("this folder's settings leaked into config.toml:\n%s", config)
	}
}

func TestUJSetupRenamingTheDailyFolderUpdatesTheSetting(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	writeFile(t, filepath.Join(dir, "journal", "2026-11-01.md"), "# old\n")
	writeFile(t, filepath.Join(dir, "Home.md"), "# Home\n")
	tm := start(t, launch{dir: dir, args: []string{"Home.md"}, config: "[plugins.daily]\nfolder = \"journal\"\n", cols: 120})
	tm.WaitFor("# Home")
	rightClickTree(t, tm, "journal")
	tm.ClickText("Rename…")
	tm.WaitFor("New name for journal")
	tm.Press("ctrl+a")
	tm.Type("Diary")
	tm.Press("enter")
	tm.WaitFor("Daily notes folder is now Diary")
	tm.WaitForFunc("config.toml updated", func(*rig.Screen) bool {
		return strings.Contains(readFileQuiet(filepath.Join(tm.ConfigDir(), "config.toml")), `folder = "Diary"`)
	})
}

func TestUJSetupRenamingTheTemplatesFolderUpdatesThisFoldersSettings(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	writeFile(t, filepath.Join(dir, ".mdo"), "[notes]\ntemplates_folder = \"Templates\"\n\n[daily]\ntemplate = \"Templates/Day.md\"\n")
	writeFile(t, filepath.Join(dir, "Templates", "Day.md"), "# {{date}}\n")
	writeFile(t, filepath.Join(dir, "Home.md"), "# Home\n")
	tm := start(t, launch{dir: dir, args: []string{"Home.md"}, cols: 140})
	tm.WaitFor("# Home")
	rightClickTree(t, tm, "Templates")
	tm.ClickText("Rename…")
	tm.WaitFor("New name for Templates")
	tm.Press("ctrl+a")
	tm.Type("Forms")
	tm.Press("enter")
	tm.WaitFor("Templates folder is now Forms")
	tm.WaitForFunc(".mdo updated", func(*rig.Screen) bool {
		data := readFileQuiet(filepath.Join(dir, ".mdo"))
		return strings.Contains(data, `templates_folder = "Forms"`) && strings.Contains(data, `template = "Forms/Day.md"`)
	})
	if config := readFile(t, filepath.Join(tm.ConfigDir(), "config.toml")); strings.Contains(config, "Forms") {
		t.Fatalf("the rename went to config.toml instead of .mdo:\n%s", config)
	}
}

func readFileQuiet(path string) string {
	data, _ := os.ReadFile(path)
	return string(data)
}

func TestUJSetupRowStaysOutOfCodeProjects(t *testing.T) {
	t.Parallel()
	for name, marker := range map[string]string{"go project": "go.mod", "repository": ".git/HEAD"} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			dir := t.TempDir()
			writeFile(t, filepath.Join(dir, marker), "module example\n")
			writeFile(t, filepath.Join(dir, "notes.md"), "# Notes\n")
			tm := start(t, launch{dir: dir, cols: 140, rows: 44})
			tm.WaitFor("(the folder you started mdo in)")
			tm.ExpectNoText("Set Up This Folder…")
			quit(t, tm)
		})
	}
}

func TestUJSetupRowCanBeHiddenForThisFolder(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	writeFile(t, filepath.Join(dir, "Home.md"), "# Home\n")
	tm := start(t, launch{dir: dir, cols: 140, rows: 44})
	tm.WaitFor("Set Up This Folder…")
	tm.ClickText("Del hides")
	tm.WaitGone("Set Up This Folder…")
	tm.WaitFor("Folder set-up hidden here")
	quit(t, tm)
	again := start(t, launch{home: tm.Home(), dir: dir, cols: 140, rows: 44})
	again.WaitFor("(the folder you started mdo in)")
	again.ExpectNoText("Set Up This Folder…")
	quit(t, again)
	other := t.TempDir()
	writeFile(t, filepath.Join(other, "Home.md"), "# Home\n")
	elsewhere := start(t, launch{home: tm.Home(), dir: other, cols: 140, rows: 44})
	s := elsewhere.WaitFor("Set Up This Folder…")
	x, y, _ := s.Find("Set Up This Folder…")
	elsewhere.MouseMove(x, y)
	elsewhere.Press("delete")
	elsewhere.WaitFor("Folder set-up hidden here")
	elsewhere.ExpectNoText("Set Up This Folder…")
	quit(t, elsewhere)
}
