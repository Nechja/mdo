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
	dir := t.TempDir()
	harness.WriteFile(t, filepath.Join(dir, "README.md"), "# Notes\n")
	tm := prefsOpen(t, harness.Launch{Dir: dir, Rows: 50})
	tm.Press("ctrl+f")
	tm.Type("This Folder")
	tm.WaitFor("Set Up This Folder")
	tm.Press("enter")
	tm.WaitStable(300e6)
	if _, err := os.Stat(filepath.Join(dir, ".mdo")); err == nil {
		t.Fatal("Enter in the search box set up the folder")
	}
	tm.Press("enter")
	tm.WaitForFunc("the folder set up after a second Enter on the focused button", func(*rig.Screen) bool {
		_, err := os.Stat(filepath.Join(dir, ".mdo"))
		return err == nil
	})
}
