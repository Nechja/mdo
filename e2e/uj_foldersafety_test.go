package e2e

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"mdoffice/e2e/rig"
)

func closePrefs(tm *rig.Term) {
	tm.Press("esc", "esc")
	tm.WaitGone("Search settings, shortcuts and plugins")
}

func prefsLine(s *rig.Screen, label string) string {
	if _, y, ok := s.Find(label); ok {
		return s.Line(y)
	}
	return ""
}

func TestUJFolderSafetyHomeIgnoresItsMdo(t *testing.T) {
	t.Parallel()
	home := t.TempDir()
	writeFile(t, filepath.Join(home, ".mdo"), "[daily]\nfolder = \"Secret\"\n")
	writeFile(t, filepath.Join(home, "notes.md"), "# Notes\n")
	tm := start(t, launch{home: home, dir: home, cols: 140, rows: 44})
	tm.WaitFor("(the folder you started mdo in)")
	paletteQuery(tm, "Daily notes folder")
	tm.WaitFor("Preferences: Daily notes folder…")
	tm.Press("enter")
	s := tm.WaitFor("Saved in")
	if line := prefsLine(s, "Saved in"); strings.Contains(line, ".mdo in this folder") {
		t.Errorf("home folder says it keeps settings in its .mdo: %q", line)
	}
	if line := prefsLine(s, "Daily notes folder"); strings.Contains(line, "Secret") || strings.Contains(line, "●") {
		t.Errorf("home .mdo was applied: %q", line)
	}
	closePrefs(tm)
	quit(t, tm)
}

func TestUJFolderSafetyNoSetUpInACodeRepo(t *testing.T) {
	t.Parallel()
	repo := t.TempDir()
	writeFile(t, filepath.Join(repo, ".git", "HEAD"), "ref: refs/heads/main\n")
	writeFile(t, filepath.Join(repo, "Cargo.toml"), "[package]\nname = \"tool\"\n")
	writeFile(t, filepath.Join(repo, "README.md"), "# Tool\n")
	writeFile(t, filepath.Join(repo, "docs", "guide.md"), "# Guide\n")
	for _, dir := range []string{repo, filepath.Join(repo, "docs")} {
		tm := start(t, launch{dir: dir, cols: 140, rows: 44})
		tm.WaitFor("(the folder you started mdo in)")
		if s := paletteQuery(tm, "Set Up This"); strings.Contains(s.Text(), "File: Set Up This Folder") {
			t.Errorf("the palette offers Set Up This Folder in %s:\n%s", dir, s.Text())
		}
		tm.Press("esc")
		tm.Press("shift+f9")
		tm.WaitFor("Search settings, shortcuts and plugins")
		tm.Type("Set Up This")
		tm.WaitFor("Set Up This Folder")
		tm.Press("enter")
		tm.WaitFor("Code project")
		tm.Press("esc", "esc")
		if _, err := os.Stat(filepath.Join(dir, ".mdo")); err == nil {
			t.Fatalf("Preferences wrote .mdo into the code repo at %s", dir)
		}
		quit(t, tm)
	}
}

func TestUJFolderSafetyReadOnlyFolderOffersNoSetUp(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	writeFile(t, filepath.Join(dir, "plan.md"), "# Plan\n")
	if err := os.Chmod(dir, 0o555); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(dir, 0o755) })
	tm := start(t, launch{dir: dir, cols: 140, rows: 44})
	tm.WaitFor("(the folder you started mdo in)")
	tm.ExpectNoText("Set Up This Folder")
	for _, query := range []string{"Set Up This", "Set Up Backup"} {
		paletteQuery(tm, query)
		if s := tm.WaitStable(300e6); strings.Contains(s.Text(), "File: Set Up This Folder") || strings.Contains(s.Text(), "Backup: Set Up Backup") {
			t.Errorf("a read-only folder offers set-up for %q:\n%s", query, s.Text())
		}
		tm.Press("esc")
	}
	quit(t, tm)
}

func TestUJFolderSafetyToastActionKeyWorksOverPreferences(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	writeFile(t, filepath.Join(dir, ".mdo"), "[daily]\nfolder = \"../out\"\ntemplate = \"/etc/x\"\n")
	writeFile(t, filepath.Join(dir, "Home.md"), "# Home\n")
	tm := start(t, launch{dir: dir, args: []string{"Home.md"}, cols: 140, rows: 44})
	tm.WaitFor("Open .mdo")
	tm.Press("shift+f9")
	tm.WaitFor("Search settings, shortcuts and plugins")
	tm.Press("alt+shift+a")
	tm.WaitGone("Search settings, shortcuts and plugins")
	tm.WaitFor(".mdo ×")
	quit(t, tm)
}

func TestUJFolderSafetyPathLikeDailyFormatIsRejected(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	writeFile(t, filepath.Join(dir, ".mdo"), "[daily]\nformat = \"../../YYYY-MM-DD\"\ntemplate = \"/etc/x\"\n")
	writeFile(t, filepath.Join(dir, "Home.md"), "# Home\n")
	tm := start(t, launch{dir: dir, args: []string{"Home.md"}, cols: 140, rows: 44})
	s := tm.WaitFor("2 settings in .mdo ignored")
	if strings.Contains(s.Text(), dir) {
		t.Fatalf("a toast shows an absolute path:\n%s", s.Text())
	}
	paletteQuery(tm, "Daily note file name")
	tm.WaitFor("Preferences: Daily note file name…")
	tm.Press("enter")
	s = tm.WaitFor("Saved in")
	if line := prefsLine(s, "Daily note file name"); strings.Contains(line, "../") || strings.Contains(line, "●") {
		t.Errorf("the path-like format still shows as set: %q", line)
	}
	closePrefs(tm)
	quit(t, tm)
}

func TestUJFolderSafetyDownMovesThroughThisFolderRows(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	writeFile(t, filepath.Join(dir, "Templates", "Meeting.md"), "# Meeting\n")
	tm := start(t, launch{dir: dir, cols: 140, rows: 44})
	tm.WaitFor("Start")
	paletteQuery(tm, "Folder for new notes")
	tm.Press("enter")
	tm.WaitFor("Saved in")
	tm.Press("down", "down", "down")
	s := tm.WaitStable(300e6)
	if !strings.Contains(s.Text(), "Saved in") {
		t.Fatalf("Down switched pages instead of moving through rows:\n%s", s.Text())
	}
	closePrefs(tm)
	quit(t, tm)
}
