package studio

import (
	"strings"
	"testing"
	"time"

	"mdoffice/e2e/harness"
	"mdoffice/e2e/rig"
	"mdoffice/internal/core/theme"
)

func TestStudioAtSixtyBySixteenAndResize(t *testing.T) {
	t.Parallel()
	tm := start(t, harness.Launch{Args: []string{"README.md"}, Cols: 60, Rows: 16})
	tm.WaitFor("Markdown Office")
	runFromPalette(tm, "Theme: Open Studio")
	tm.WaitFor("F6 preview")
	tm.ExpectNoText("Preview: ")
	tm.SnapshotPNG("narrow-browse")
	tm.Press("down", "down")
	tm.Press("f6")
	tm.WaitFor("Preview: Trans Dark")
	tm.ExpectStyleAt("Heading 1", fgIs(builtinTheme("trans-dark").Style(theme.MDHeading1).FG))
	tm.SnapshotPNG("narrow-preview")
	tm.Press("pgdown", "pgdown", "down")
	tm.WaitFor("speling")
	tm.Press("pgup", "pgup", "up")
	tm.WaitFor("Heading 1")
	tm.Press("esc")
	tm.WaitFor("F6 preview")
	tm.ExpectNoText("Preview: ")

	tm.Press("d")
	tm.WaitFor("Name the copy.")
	tm.Press("ctrl+a")
	tm.Type("Tiny")
	tm.Press("enter")
	tm.WaitFor("Stripes")
	tm.WaitFor("#5BCEFA")
	tm.SnapshotPNG("narrow-editor")
	tm.Press("enter")
	tm.WaitFor("Flag colours")
	tm.SnapshotPNG("narrow-picker")
	tm.Press("ctrl+a")
	tm.Type("#123456")
	tm.Press("enter")
	tm.WaitFor("#123456")
	tm.Press("f6")
	tm.WaitFor("Preview: Tiny")
	tm.WaitFor("#123456")
	tm.Press("f6")
	tm.WaitFor("Stripes")

	tm.Resize(120, 36)
	tm.WaitFor("Preview: Tiny")
	tm.WaitFor("Body text contrast")
	waitStripes(tm, "#123456", "#F5A9B8", "#FFFFFF", "#F5A9B8", "#5BCEFA")
	tm.Resize(44, 12)
	tm.WaitFor("#123456")
	tm.ExpectNoText("Preview: ")
	tm.WaitFor("F6 preview")
	tm.WaitStable(200 * time.Millisecond)
	tm.SnapshotPNG("tiny-editor")
	tm.Resize(60, 16)
	tm.Press("ctrl+s")
	tm.WaitFor("Saved the theme Tiny")
	if file := harness.ReadFile(t, themeFile(tm, "tiny")); !strings.Contains(file, `"#123456"`) {
		t.Fatalf("unexpected theme file:\n%s", file)
	}
	tm.Press("esc")
	tm.WaitFor("F6 preview")
	tm.Press("esc")
	tm.WaitGone("Theme Studio")
	harness.Quit(t, tm)
}

func TestStudioInLightThemeWithASCIIIcons(t *testing.T) {
	t.Parallel()
	tm := start(t, harness.Launch{
		Args: []string{"README.md"}, Config: "theme = \"trans-light\"\n" + reducedMotion,
		Env: []string{"MDO_ICONS=ascii"},
	})
	tm.WaitFor(headingText)
	light := builtinTheme("trans-light")
	openStudio(tm)
	tm.WaitFor("Preview: Trans Light")
	expectASCII := func(stage string) {
		t.Helper()
		s := tm.Screen()
		cols, rows := s.Size()
		for y, line := range s.Region(2, 2, cols-5, rows-4).Lines() {
			for _, r := range line {
				if r > 126 && r != '…' && r != '▐' {
					t.Fatalf("%s: non-ASCII %q on row %d: %q", stage, r, y+2, line)
				}
			}
		}
	}
	tm.ExpectStyleAt("Preview: ", func(c rig.Cell) bool {
		return c.Bg == rigColor(light.Style(theme.Dialog).BG) && c.Fg == rigColor(light.Style(theme.DialogTitle).FG)
	})
	tm.ExpectStyleAt("Heading 1", bgIs(light.Style(theme.EditorBG).BG))
	expectASCII("browse")
	tm.SnapshotPNG("light-ascii-browse")
	tm.Press("d")
	tm.WaitFor("Name the copy.")
	tm.Press("enter")
	tm.WaitFor("Stripes")
	expectASCII("stripes")
	tm.Press("ctrl+pgdown")
	tm.WaitFor("Type to filter")
	expectASCII("roles")
	tm.SnapshotPNG("light-ascii-roles")
	tm.Type("selection")
	tm.Press("down", "enter")
	tm.WaitFor("Reset to derived")
	tm.Press("down", "enter")
	tm.WaitFor("selection background")
	expectASCII("picker")
	tm.SnapshotPNG("light-ascii-picker")
	tm.Press("ctrl+a")
	tm.Type("#111111")
	tm.Press("enter")
	tm.WaitFor("Reset to derived")
	tm.WaitFor("needs")
	expectASCII("role with warnings")
	tm.SnapshotPNG("light-ascii-role")
	tm.Press("esc")
	tm.Press("ctrl+pgdown")
	tm.WaitFor("Background tint")
	expectASCII("details")
	tm.SnapshotPNG("light-ascii-details")
	tm.Press("esc")
	tm.WaitFor("unsaved changes")
	tm.Press("left", "enter")
	tm.WaitFor("D duplicate to edit")
	tm.Press("esc")
	harness.Quit(t, tm)
}
