package config

import (
	"os"
	"strings"
	"testing"
)

func TestSaveKeepsValuesEditedOutsideSinceTheLastLoadOrSave(t *testing.T) {
	store := New(Paths{ConfigDir: t.TempDir(), StateDir: t.TempDir()})
	path := store.Paths().ConfigFile()
	loaded, _ := store.LoadSettings()
	loaded.Editor.LineNumbers = false
	if err := store.SaveSettings(loaded); err != nil {
		t.Fatal(err)
	}
	data, _ := os.ReadFile(path)
	edited := strings.Replace(string(data), "scroll_speed = 3", "scroll_speed = 9", 1)
	edited = strings.Replace(edited, "tab_width = 4", "tab_width = 2", 1)
	edited += "\n[plugins.find]\nwrap = false\n"
	if err := os.WriteFile(path, []byte(edited), 0o600); err != nil {
		t.Fatal(err)
	}

	loaded.Editor.TabWidth = 8
	if err := store.SaveSettings(loaded); err != nil {
		t.Fatal(err)
	}
	data, _ = os.ReadFile(path)
	for _, want := range []string{"scroll_speed = 9", "tab_width = 8", "line_numbers = false", "[plugins.find]", "wrap = false"} {
		if !strings.Contains(string(data), want) {
			t.Fatalf("after saving over an outside edit the file lacks %q:\n%s", want, data)
		}
	}

	loaded.Editor.SoftWrap = false
	if err := store.SaveSettings(loaded); err != nil {
		t.Fatal(err)
	}
	data, _ = os.ReadFile(path)
	if !strings.Contains(string(data), "scroll_speed = 9") || !strings.Contains(string(data), "wrap = false") {
		t.Fatalf("a later unrelated save reverted the outside edits:\n%s", data)
	}

	loaded.Editor.ScrollSpeed = 5
	if err := store.SaveSettings(loaded); err != nil {
		t.Fatal(err)
	}
	data, _ = os.ReadFile(path)
	if !strings.Contains(string(data), "scroll_speed = 5") {
		t.Fatalf("a setting changed in the app did not replace the outside value:\n%s", data)
	}
	reloaded, _ := New(store.Paths()).LoadSettings()
	if reloaded.Editor.ScrollSpeed != 5 || reloaded.Editor.TabWidth != 8 || reloaded.Plugins["find"].Options["wrap"] != false {
		t.Fatalf("reloaded settings: %+v plugins %+v", reloaded.Editor, reloaded.Plugins)
	}
}
