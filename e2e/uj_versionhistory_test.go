package e2e

import (
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"mdoffice/e2e/rig"
)

func historyFiles(t *testing.T, home string) (files int, loose []string) {
	t.Helper()
	filepath.WalkDir(home, func(p string, d fs.DirEntry, err error) error {
		if err != nil || !strings.Contains(filepath.ToSlash(p), "/history") {
			return nil
		}
		info, err := d.Info()
		if err != nil {
			return nil
		}
		if d.IsDir() && info.Mode().Perm() != 0o700 || !d.IsDir() && info.Mode().Perm() != 0o600 {
			loose = append(loose, p+" "+info.Mode().Perm().String())
		}
		if !d.IsDir() && strings.HasSuffix(p, ".md") {
			files++
		}
		return nil
	})
	return files, loose
}

func TestUJVersionHistoryShowsInThisFolderAndClears(t *testing.T) {
	t.Parallel()
	home := t.TempDir()
	dir := vaultWith(t, map[string]string{"trip.md": "# Trip\n\nThe river is wide.\n"})
	tm := start(t, launch{home: home, dir: dir, args: []string{"trip.md"}, cols: 160, rows: 44, env: noGit, keyboard: rig.KeyboardKitty})
	tm.WaitFor("The river is wide.")
	tm.Press("ctrl+end")
	tm.Type("We cross at dawn.")
	waitFileContains(t, filepath.Join(dir, "trip.md"), "We cross at dawn.")
	tm.WaitForFunc("a version kept", func(*rig.Screen) bool { n, _ := historyFiles(t, home); return n > 0 })
	if _, loose := historyFiles(t, home); len(loose) > 0 {
		t.Errorf("history readable by others: %v", loose)
	}
	tm.Press("ctrl+,")
	tm.WaitFor("Search settings, shortcuts and plugins")
	tm.Type("Version history")
	s := tm.WaitForFunc("version history shown as on", func(s *rig.Screen) bool {
		_, y, ok := s.Find("Keep version history in every folder")
		return ok && strings.Contains(s.Line(y), "[✓]") && s.Contains("kept 30 days")
	})
	if n, _ := historyFiles(t, home); n == 0 {
		t.Fatal("history shows as on but kept no version of the saved note")
	}
	if s.Contains("Keep earlier versions of my notes") {
		t.Errorf("the git option still claims to keep versions:\n%s", s.Text())
	}
	tm.Press("esc")
	tm.Press("ctrl+,")
	tm.WaitFor("Search settings, shortcuts and plugins")
	tm.Type("Clear History")
	tm.WaitFor("Clear History for This Folder")
	tm.Press("enter", "enter")
	tm.WaitFor("? Your notes stay as they are")
	all := tm.Screen().FindAll("Clear")
	tm.Click(all[len(all)-1].X+1, all[len(all)-1].Y)
	tm.WaitFor("Cleared the earlier versions of 1 note.")
	if n, _ := historyFiles(t, home); n != 0 {
		t.Fatalf("%d versions left after clearing", n)
	}
	for tm.Screen().Contains("─ Preferences ─") {
		tm.Press("esc")
		tm.WaitStable(200e6)
	}
	quit(t, tm)
}

func TestUJVersionHistoryCanBeTurnedOff(t *testing.T) {
	t.Parallel()
	home := t.TempDir()
	dir := vaultWith(t, map[string]string{"trip.md": "# Trip\n\nThe river is wide.\n"})
	tm := start(t, launch{home: home, dir: dir, args: []string{"trip.md"}, cols: 160, rows: 44, env: noGit, config: "[history]\nenabled = false\n"})
	tm.WaitFor("The river is wide.")
	tm.Press("ctrl+end")
	tm.Type("We cross at dawn.")
	waitFileContains(t, filepath.Join(dir, "trip.md"), "dawn")
	runCompare(tm, "previous version", "Compare with Previous Version")
	tm.WaitFor("history is off (Preferences")
	if n, _ := historyFiles(t, home); n != 0 {
		t.Fatalf("kept %d versions with history off", n)
	}
	if _, err := os.Stat(filepath.Join(dir, "trip.md")); err != nil {
		t.Fatal(err)
	}
	quit(t, tm)
}
