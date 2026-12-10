package e2e

import (
	"path/filepath"
	"strings"
	"testing"

	"mdoffice/e2e/rig"
)

func developerMenus(t *testing.T, tm *rig.Term) bool {
	t.Helper()
	return strings.Contains(menuText(t, tm, "Tools", "Open Settings File"), "Language Server")
}

func TestUJCodeProjectThesisWithAPandocMakefileIsANotesFolder(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	writeFile(t, filepath.Join(dir, "Makefile"), "pdf:\n\tpandoc chapters/*.md -o thesis.pdf\n")
	writeFile(t, filepath.Join(dir, "chapters", "01-intro.md"), "# Introduction\n\nWhy this matters.\n")
	writeFile(t, filepath.Join(dir, "chapters", "02-method.md"), "# Method\n")
	tm := start(t, launch{dir: dir, cols: 140, rows: 44})
	tm.WaitFor("Set Up This Folder…")
	if developerMenus(t, tm) {
		t.Error("a thesis folder with a Makefile shows the language server items")
	}
	quit(t, tm)
}

func TestUJCodeProjectNotesInsideAWorkRepositoryAreANotesFolder(t *testing.T) {
	t.Parallel()
	home := t.TempDir()
	work := filepath.Join(home, "work")
	writeFile(t, filepath.Join(work, ".git", "HEAD"), "ref: refs/heads/main\n")
	writeFile(t, filepath.Join(work, "notes", "monday.md"), "# Monday\n\nStand-up.\n")
	tm := start(t, launch{home: home, dir: filepath.Join(work, "notes"), args: []string{"monday.md"}, cols: 140, rows: 44})
	tm.WaitFor("Stand-up.")
	if developerMenus(t, tm) {
		t.Error("notes under a work repository show the language server items")
	}
	quit(t, tm)
}

func TestUJCodeProjectGoAndJavaScriptRepositoriesAreCode(t *testing.T) {
	t.Parallel()
	for manifest, body := range map[string]string{"go.mod": "module shop\n", "package.json": "{\"name\": \"site\"}\n"} {
		dir := t.TempDir()
		writeFile(t, filepath.Join(dir, manifest), body)
		writeFile(t, filepath.Join(dir, "README.md"), "# Read me\n\nBuild it.\n")
		writeFile(t, filepath.Join(dir, "docs", "guide.md"), "# Guide\n\nSteps.\n")
		tm := start(t, launch{dir: dir, args: []string{"README.md"}, cols: 140, rows: 44})
		tm.WaitFor("Build it.")
		if !developerMenus(t, tm) {
			t.Errorf("a %s repository lacks the language server items", manifest)
		}
		quit(t, tm)

		docs := start(t, launch{dir: filepath.Join(dir, "docs"), args: []string{"guide.md"}, cols: 140, rows: 44})
		docs.WaitFor("Steps.")
		docs.ExpectNoText("Set Up This Folder…")
		if !developerMenus(t, docs) {
			t.Errorf("the docs folder inside a %s repository is not treated as part of the code project", manifest)
		}
		quit(t, docs)
	}
}

func markFolder(t *testing.T, tm *rig.Term, dir, choice string) {
	t.Helper()
	before := readFileQuiet(filepath.Join(dir, ".mdo"))
	tm.Press("shift+f9")
	tm.WaitFor("Search settings, shortcuts and plugins")
	tm.Type("notes or code")
	tm.WaitFor("Notes or code")
	tm.Press("enter")
	tm.WaitStable(300e6)
	tm.ExpectNoText(choice)
	tm.Press("enter")
	tm.WaitFor(choice)
	if readFileQuiet(filepath.Join(dir, ".mdo")) != before {
		t.Fatal("Enter in the Preferences search changed the folder")
	}
	tm.ClickText(choice)
	tm.WaitGone(choice)
	closePrefs(tm)
}

func TestUJCodeProjectCanBeMarkedAsANotesFolderAndBack(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	writeFile(t, filepath.Join(dir, "go.mod"), "module notes\n")
	writeFile(t, filepath.Join(dir, "ideas.md"), "# Ideas\n\nMore later.\n")
	tm := start(t, launch{dir: dir, args: []string{"ideas.md"}, cols: 140, rows: 44})
	tm.WaitFor("More later.")
	if !developerMenus(t, tm) {
		t.Fatal("the go.mod folder does not start as a code project")
	}
	markFolder(t, tm, dir, "This Is a Notes Folder")
	tm.WaitForFunc(".mdo marks a notes folder", func(*rig.Screen) bool {
		return strings.Contains(readFileQuiet(filepath.Join(dir, ".mdo")), "kind = \"notes\"")
	})
	if developerMenus(t, tm) {
		t.Error("a folder marked as notes still shows the language server items")
	}
	quit(t, tm)

	again := start(t, launch{home: tm.Home(), dir: dir, args: []string{"ideas.md"}, cols: 140, rows: 44})
	again.WaitFor("More later.")
	if developerMenus(t, again) {
		t.Error("the notes mark was not kept")
	}
	markFolder(t, again, dir, "This Is a Code Project")
	again.WaitForFunc(".mdo marks a code project", func(*rig.Screen) bool {
		return strings.Contains(readFileQuiet(filepath.Join(dir, ".mdo")), "kind = \"code\"")
	})
	if !developerMenus(t, again) {
		t.Error("a folder marked as code lacks the language server items")
	}
	markFolder(t, again, dir, "Decide From the Files")
	again.WaitForFunc(".mdo forgets the mark", func(*rig.Screen) bool {
		return !strings.Contains(readFileQuiet(filepath.Join(dir, ".mdo")), "kind")
	})
	if !developerMenus(t, again) {
		t.Error("go.mod no longer makes a code project once the mark is gone")
	}
	quit(t, again)
}
