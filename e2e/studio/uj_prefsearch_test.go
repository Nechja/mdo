package studio

import (
	"os"
	"path/filepath"
	"testing"

	"mdoffice/e2e/harness"
	"mdoffice/e2e/rig"
)

func TestUJPrefsSearchEnterOnlyFocusesAnActionButton(t *testing.T) {
	t.Parallel()
	tm, dir := enterFromSearch(t, "Set Up This")
	tm.Press("enter")
	tm.WaitFor("Keep this folder's settings in a .mdo file here?")
	tm.Press("enter")
	tm.WaitForFunc("the folder set up after a second Enter on the focused button", func(*rig.Screen) bool {
		_, err := os.Stat(filepath.Join(dir, ".mdo"))
		return err == nil
	})
}

func TestUJPrefsSearchEnterNeverRunsTheButtonItNames(t *testing.T) {
	t.Parallel()
	for _, query := range []string{"Set Up This Folder", "set up this folder…"} {
		enterFromSearch(t, query)
	}
}

func enterFromSearch(t *testing.T, query string) (*rig.Term, string) {
	t.Helper()
	dir := t.TempDir()
	harness.WriteFile(t, filepath.Join(dir, "README.md"), "# Notes\n")
	tm := prefsOpen(t, harness.Launch{Dir: dir, Rows: 50})
	tm.Press("ctrl+f")
	tm.Type(query)
	tm.WaitFor("Set Up This Folder")
	tm.Press("enter")
	tm.WaitStable(300e6)
	if _, err := os.Stat(filepath.Join(dir, ".mdo")); err == nil {
		t.Fatalf("Enter in the search box after %q changed the folder", query)
	}
	return tm, dir
}
