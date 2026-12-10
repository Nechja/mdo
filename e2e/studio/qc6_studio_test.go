package studio

import (
	"os"
	"path/filepath"
	"testing"

	"mdoffice/e2e/harness"
)

func TestQC6DeletingAThemeFromAFileNamedDifferentlySticks(t *testing.T) {
	t.Parallel()
	home := userThemeHome(t, map[string]string{"my ember.toml": emberTheme})
	tm := start(t, harness.Launch{Args: []string{"README.md"}, Home: home})
	tm.WaitFor(headingText)
	openStudio(tm)
	tm.Press("end")
	tm.WaitFor("Preview: Ember")
	tm.Press("delete")
	tm.WaitFor("Delete Theme")
	tm.Press("left", "enter")
	tm.WaitFor("Deleted the theme Ember")
	if _, err := os.Stat(filepath.Join(tm.ConfigDir(), "themes", "my ember.toml")); !os.IsNotExist(err) {
		t.Fatalf("the file that defined ember is still there: %v", err)
	}
	tm.Press("esc")
	harness.Quit(t, tm)
}

func TestQC6EditingAThemeFromAFileNamedDifferentlyKeepsOneFile(t *testing.T) {
	t.Parallel()
	home := userThemeHome(t, map[string]string{"my ember.toml": emberTheme})
	tm := start(t, harness.Launch{Args: []string{"README.md"}, Home: home})
	tm.WaitFor(headingText)
	openStudio(tm)
	tm.Press("end")
	tm.WaitFor("Preview: Ember")
	tm.Press("r")
	tm.WaitFor("Rename Ember")
	tm.Press("ctrl+a")
	tm.Type("Cinder")
	tm.Press("enter")
	tm.WaitFor("Preview: Cinder")
	tm.Press("esc")
	harness.Quit(t, tm)
	files, _ := filepath.Glob(filepath.Join(home, ".config", "mdo", "themes", "*.toml"))
	if len(files) != 1 {
		t.Fatalf("want one theme file after renaming, found %v", files)
	}
}

func TestQC6ImportingOverAThemeFromAFileNamedDifferentlyReplacesIt(t *testing.T) {
	t.Parallel()
	home := userThemeHome(t, map[string]string{"my ember.toml": emberTheme})
	vault := vaultWith(t, map[string]string{"newer.toml": "id = \"ember\"\nname = \"Ember Two\"\nbase = \"paper\"\n"})
	tm := start(t, harness.Launch{Dir: vault, Args: []string{"README.md"}, Home: home})
	tm.WaitFor(headingText)
	openStudio(tm)
	tm.Press("i")
	tm.WaitFor("Path of a theme .toml file")
	tm.Type("newer.toml")
	tm.Press("enter")
	tm.WaitFor("A theme with the id ember already exists")
	tm.Press("left", "enter")
	tm.WaitFor("Imported the theme Ember Two")
	tm.Press("esc")
	harness.Quit(t, tm)
	files, _ := filepath.Glob(filepath.Join(home, ".config", "mdo", "themes", "*.toml"))
	if len(files) != 1 {
		t.Fatalf("want one file defining ember after the import, found %v", files)
	}
}
