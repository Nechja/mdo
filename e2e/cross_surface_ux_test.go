package e2e

import (
	"path/filepath"
	"testing"

	"mdoffice/e2e/harness"
)

func TestUJCrossSurfacePixelsBlankOpenAsAndTheProPreset(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	writeFile(t, filepath.Join(dir, "Sketch.md"), "# Sketch\n\nEmpty note.\n")
	tm := start(t, launch{
		dir:    dir,
		args:   []string{"Sketch.md"},
		cols:   120,
		rows:   36,
		config: "keymap = \"the-pro\"\n[ui]\nreduced_motion = true\n" + autosaveOff,
	})
	tm.WaitFor("# Sketch")

	harness.ClickMenu(t, tm, "View")
	tm.ClickText("Open As")
	tm.WaitFor("Pixels")
	tm.ClickText("Pixels")
	tm.WaitFor("Canvas size in pixels")
	tm.ExpectNoText("view is not available")
	tm.Press("ctrl+a")
	tm.Type("8x8")
	tm.Press("enter")
	tm.WaitFor("Palette for the 8×8 drawing")
	tm.Press("enter")
	tm.WaitFor("8×8 px")
	tm.WaitFor("X 0, Y 0")

	tm.Press("alt+l")
	tm.WaitFor("X 1, Y 0")
	tm.Press("alt+j")
	tm.WaitFor("X 1, Y 1")
	tm.Press("alt+h")
	tm.WaitFor("X 0, Y 1")
	tm.Press("alt+k")
	tm.WaitFor("X 0, Y 0")

	tm.Press("ctrl+q")
	tm.WaitFor("Unsaved changes")
	tm.ClickText("Don't Save")
	tm.WaitExit()
}

func TestUJCrossSurfaceDeckStarterPickerAndTheProPresenterNav(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	writeFile(t, filepath.Join(dir, "Note.md"), "# Note\n")
	tm := start(t, launch{
		dir:    dir,
		args:   []string{"Note.md"},
		cols:   120,
		rows:   36,
		config: "keymap = \"the-pro\"\n[ui]\nreduced_motion = true\n" + autosaveOff,
	})
	tm.WaitFor("# Note")

	harness.ClickMenu(t, tm, "File")
	harness.ClickMenuItem(t, tm, "New")
	harness.ClickMenuItem(t, tm, "Presentation…")
	s := tm.WaitFor("Blank Presentation")
	if !s.Contains("Example Presentation") {
		t.Fatalf("Presentation starter picker missing Example Presentation:\n%s", s.Text())
	}
	tm.Press("enter")
	tm.WaitFor("# Presentation title")
	tm.WaitFor("Slide 1/3")

	tm.Press("f5")
	tm.WaitFor("1 / 3")
	tm.Press("alt+l")
	tm.WaitFor("2 / 3")
	tm.Press("alt+h")
	tm.WaitFor("1 / 3")
	tm.Press("esc")
	tm.WaitFor("Slide 1/3")

	tm.Press("ctrl+q")
	tm.WaitFor("Unsaved changes")
	tm.ClickText("Don't Save")
	tm.WaitExit()
}
