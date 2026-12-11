package studio

import (
	"os"
	"strings"
	"testing"

	"mdoffice/e2e/harness"
	"mdoffice/e2e/rig"
	"mdoffice/internal/core/theme"
)

func leftPane(s *rig.Screen) *rig.Screen {
	x, _, ok := s.Find("Preview: ")
	_, rows := s.Size()
	if !ok {
		return s
	}
	return s.Region(0, 0, x-1, rows)
}

func findLeft(t testing.TB, tm *rig.Term, text string) (x, y int) {
	t.Helper()
	return find(t, leftPane(tm.Screen()), text)
}

func clickLeft(t testing.TB, tm *rig.Term, text string) {
	t.Helper()
	x, y := findLeft(t, tm, text)
	tm.Click(x+1, y)
}

func clickLast(t testing.TB, tm *rig.Term, text string) {
	t.Helper()
	all := tm.Screen().FindAll(text)
	if len(all) == 0 {
		t.Fatalf("%q is not on screen:\n%s", text, tm.Screen().Text())
	}
	last := all[0]
	for _, p := range all {
		if p.Y >= last.Y {
			last = p
		}
	}
	tm.Click(last.X+1, last.Y)
}

func waitLeft(tm *rig.Term, text string) {
	tm.WaitForFunc(text+" in the left pane", func(s *rig.Screen) bool { return leftPane(s).Contains(text) })
}

func TestStudioStripeEditorWithMouse(t *testing.T) {
	t.Parallel()
	tm := start(t, harness.Launch{Args: []string{"README.md"}})
	tm.WaitFor(headingText)
	newTheme(tm, "Kite", "Pansexual Dark")
	waitStripes(tm, "#FF218C", "#FFD800", "#21B1FF")

	clickLeft(t, tm, "Add")
	waitStripes(tm, "#FF218C", "#FF218C", "#FFD800", "#21B1FF")
	clickLeft(t, tm, "Down")
	waitStripes(tm, "#FF218C", "#FFD800", "#FF218C", "#21B1FF")
	clickLeft(t, tm, "Up")
	waitStripes(tm, "#FF218C", "#FF218C", "#FFD800", "#21B1FF")
	clickLeft(t, tm, "Remove")
	waitStripes(tm, "#FF218C", "#FFD800", "#21B1FF")

	x, y := findLeft(t, tm, "#FF218C")
	tm.Drag(x, y, x, y+2)
	waitStripes(tm, "#FFD800", "#21B1FF", "#FF218C")
	tm.ExpectStyleAt("#FFD800", fgIs(resolveTheme(t, theme.Definition{
		ID: "kite", Base: "pansexual-dark", Dark: boolPtr(true), Stripes: []string{"#ffd800", "#21b1ff", "#ff218c"},
	}).Style(theme.Text).FG))

	clickLeft(t, tm, "Remove")
	waitStripes(tm, "#FFD800", "#21B1FF")
	clickLeft(t, tm, "Remove")
	waitStripes(tm, "#FFD800")
	clickLeft(t, tm, "Remove")
	tm.WaitFor("A flag needs at least one stripe")
	waitStripes(tm, "#FFD800")

	clickLeft(t, tm, "Colour")
	tm.WaitFor("Flag colours")
	_, gy := findLeft(t, tm, "Flag colours")
	tm.Click(3, gy+1)
	waitLeft(tm, "#E40303")
	previewCell(t, tm, "#E40303")
	tm.SnapshotPNG("picker-swatch-picked")

	lx, ly := findLeft(t, tm, " L ")
	tm.Click(lx+40, ly)
	waitLeft(tm, "#FFFFFF")
	tm.Drag(lx+40, ly, lx+4, ly)
	waitLeft(tm, "#000000")
	tm.Wheel(lx+10, ly, -1)
	tm.WaitForFunc("the wheel to brighten the colour", func(s *rig.Screen) bool { return !leftPane(s).Contains("#000000") })
	tm.Wheel(lx+10, ly, 1)
	waitLeft(tm, "#000000")
	tm.Click(3, gy+1)
	waitLeft(tm, "#E40303")
	clickLeft(t, tm, "OKLCH")
	waitLeft(tm, " C ")
	clickLeft(t, tm, "HSL")
	waitLeft(tm, " S ")
	clickLeft(t, tm, "OK ")
	waitStripes(tm, "#E40303")
	tm.WaitFor("Body text contrast")
	waitLeft(tm, "Remove")

	clickLeft(t, tm, "Colour")
	tm.WaitFor("Flag colours")
	_, gy = findLeft(t, tm, "Flag colours")
	tm.Click(5, gy+1)
	waitLeft(tm, "#FF8C00")
	clickLeft(t, tm, "Cancel")
	waitStripes(tm, "#E40303")

	clickLeft(t, tm, "Details")
	tm.WaitFor("Background tint")
	clickLeft(t, tm, "Appearance")
	tm.WaitFor("Preview: Kite")
	waitLeft(tm, "Light")
	tm.ExpectStyleAt("Heading 1", bgIs(resolveTheme(t, theme.Definition{
		ID: "kite", Base: "pansexual-dark", Dark: boolPtr(false), Stripes: []string{"#e40303"},
	}).Style(theme.EditorBG).BG))
	clickLeft(t, tm, "Stripes")
	waitStripes(tm, "#E40303")
	clickLeft(t, tm, "Save")
	tm.WaitFor("Saved the theme Kite")
	file := harness.ReadFile(t, themeFile(tm, "kite"))
	if !strings.Contains(file, `stripes = ["#e40303"]`) || !strings.Contains(file, "dark = false") {
		t.Fatalf("unexpected theme file:\n%s", file)
	}
	if cfg := configFile(t, tm); strings.Contains(cfg, "theme =") && !strings.Contains(cfg, `theme = "rainbow-dark"`) {
		t.Fatalf("Save without Apply changed the active theme:\n%s", cfg)
	}
	tm.Press("esc")
	tm.WaitFor("R rename")
	tm.Press("esc")
	tm.WaitGone("Preview: ")
	expectDocumentThemed(tm, builtinTheme("rainbow-dark"))
	harness.Quit(t, tm)
}

func TestStudioColourPickerWithKeys(t *testing.T) {
	t.Parallel()
	tm := start(t, harness.Launch{Args: []string{"README.md"}})
	tm.WaitFor(headingText)
	newTheme(tm, "Keys", "Pansexual Dark")
	waitStripes(tm, "#FF218C", "#FFD800", "#21B1FF")
	tm.Press("down", "enter")
	tm.WaitFor("Stripe 2")

	tm.Type("zz")
	tm.WaitFor("Use #RGB or #RRGGBB")
	tm.Press("enter")
	tm.ExpectText("Flag colours")
	tm.Press("ctrl+a")
	tm.Type("f00")
	tm.WaitFor("#FF0000")
	tm.ExpectNoText("Use #RGB or #RRGGBB")
	tm.Press("tab")
	tm.WaitFor("Left/Right adjust")
	tm.Press("shift+right")
	waitLeft(tm, "#FF4000")
	tm.Press("left")
	waitLeft(tm, "#FF3C00")
	tm.Press("down", "end")
	tm.Press("down", "home")
	waitLeft(tm, "#000000")
	tm.Press("end")
	waitLeft(tm, "#FFFFFF")
	tm.Press("down", "space")
	waitLeft(tm, " C ")
	tm.Press("left")
	waitLeft(tm, " S ")
	tm.Press("down")
	tm.WaitFor("Arrows choose")
	tm.Press("right", "right", "space")
	waitLeft(tm, "#FFED00")
	tm.Press("down", "down")
	tm.WaitFor("Tab next · Enter OK")
	tm.ExpectStyleAt("OK ", bgIs(resolveTheme(t, theme.Definition{
		ID: "keys", Base: "pansexual-dark", Dark: boolPtr(true), Stripes: []string{"#ff218c", "#ffed00", "#21b1ff"},
	}).Style(theme.ButtonFocused).BG))
	tm.Press("right", "enter")
	waitStripes(tm, "#FF218C", "#FFD800", "#21B1FF")

	tm.Press("enter")
	tm.WaitFor("Stripe 2")
	tm.Paste("#00ff00")
	tm.WaitFor("#00FF00")
	tm.Press("enter")
	waitStripes(tm, "#FF218C", "#00FF00", "#21B1FF")
	tm.Press("shift+up")
	waitStripes(tm, "#00FF00", "#FF218C", "#21B1FF")
	tm.Press("+")
	waitStripes(tm, "#00FF00", "#00FF00", "#FF218C", "#21B1FF")
	tm.Press("backspace")
	waitStripes(tm, "#00FF00", "#FF218C", "#21B1FF")

	tm.Press("esc")
	tm.WaitFor("unsaved changes")
	tm.Press("enter")
	tm.WaitGone("unsaved changes")
	tm.ExpectText("Stripes")
	tm.Press("esc")
	tm.WaitFor("unsaved changes")
	tm.Press("left", "enter")
	tm.WaitFor("Preview: Rainbow Dark")
	if _, err := os.Stat(themeFile(tm, "keys")); !os.IsNotExist(err) {
		t.Fatalf("a discarded theme was written: %v", err)
	}
	tm.Press("esc")
	harness.Quit(t, tm)
}
