package studio

import (
	"testing"

	"mdoffice/e2e/harness"
)

func TestPrefsTourInDarkAndLightThemes(t *testing.T) {
	t.Parallel()
	for _, id := range []string{"bisexual-dark", "trans-light"} {
		t.Run(id, func(t *testing.T) {
			t.Parallel()
			tm := prefsOpen(t, harness.Launch{Config: "theme = \"" + id + "\"\n\n[ui]\n\n[editor]\ntab_width = 8\n"})
			tm.SnapshotPNG("appearance")
			prefsPage(tm, "Editor", "Tab width")
			tm.Press("right")
			tm.WaitFor("Columns per indentation level")
			tm.SnapshotPNG("editor-row")
			prefsSearch(tm, "date_format", "Date format")
			tm.Press("enter")
			tm.WaitFor("Enter save")
			tm.Type("Monday 2 January")
			tm.WaitFor("Monday 2 January")
			tm.SnapshotPNG("editing")
			tm.Press("esc", "esc")
			tm.WaitFor(prefsPlaceholder)
			prefsPage(tm, "Appearance", "Cursor shape")
			tm.Press("right", "enter")
			tm.WaitFor("Aromantic Dark")
			tm.SnapshotPNG("dropdown")
			tm.Press("esc")
			prefsPage(tm, "Keyboard", "Editor: Copy")
			tm.Press("right", "down", "down", "enter")
			tm.WaitFor("press a key…")
			tm.SnapshotPNG("capture")
			prefsFinishKey(tm, "ctrl+s")
			tm.WaitFor("in exchange")
			tm.SnapshotPNG("conflict")
			tm.Press("esc")
			tm.WaitFor("Nothing changed")
			prefsPage(tm, "Plugins", "Word Count")
			tm.Press("right", "down", "space")
			tm.WaitFor("restart to apply")
			tm.SnapshotPNG("plugins")
			prefsPage(tm, "Grammar/AI", "Run grammar setup…")
			tm.SnapshotPNG("grammar")
			tm.Type("save")
			tm.WaitFor("File: Save As…")
			tm.SnapshotPNG("search")
		})
	}
}

func TestPrefsThemeStudioButtonLeavesPreferences(t *testing.T) {
	t.Parallel()
	tm := prefsOpen(t, harness.Launch{})
	if !tm.Screen().Contains("Open Theme Studio…") {
		t.Skip("the theme studio command is not registered in this binary")
	}
	tm.Press("right", "end", "enter")
	tm.WaitGone(prefsPlaceholder)
}
