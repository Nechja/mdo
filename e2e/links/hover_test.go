package links_test

import (
	"testing"

	"mdoffice/e2e/harness"
	"mdoffice/e2e/rig"
	"mdoffice/internal/core/theme"
)

func TestHoverKeyPreviewsTheTargetNote(t *testing.T) {
	t.Parallel()
	tm := garden(t, harness.Launch{})
	cursorOn(t, tm, "[[Compost]]", 3)
	tm.Press("alt+k")
	s := tm.WaitFor("Kitchen scraps become soil.")
	for _, want := range []string{"Compost.md", "Turning the heap", "two parts brown", "a splash of water"} {
		if !s.Contains(want) {
			t.Errorf("the preview lacks %q:\n%s", want, s.Text())
		}
	}
	if s.Contains("**brown**") || s.Contains("## Turning") {
		t.Errorf("the preview shows raw markdown markers:\n%s", s.Text())
	}
	tooltip := colorOf(themeNamed(darkTheme).Style(theme.Tooltip).BG)
	tm.ExpectStyleAt("Kitchen scraps", func(c rig.Cell) bool { return c.Bg == tooltip && !c.Bold })
	tm.ExpectStyleAt("Turning the heap", func(c rig.Cell) bool { return c.Bg == tooltip && c.Bold })
	tm.ExpectStyleAt("brown", func(c rig.Cell) bool { return c.Bold })
	tm.ExpectStyleAt("green", func(c rig.Cell) bool { return c.Italic })
	tm.SnapshotPNG("note")
	tm.Press("esc")
	tm.WaitGone("Kitchen scraps become soil.")
}

func TestHoverStartsAtTheLinkedHeading(t *testing.T) {
	t.Parallel()
	tm := garden(t, harness.Launch{})
	cursorOn(t, tm, "[[Compost#Turning", 4)
	tm.Press("alt+k")
	s := tm.WaitFor("Turn it weekly with a fork.")
	if !s.Contains("Compost › Turning the heap") || s.Contains("Kitchen scraps") {
		t.Fatalf("the preview is not anchored at the heading:\n%s", s.Text())
	}
	tm.SnapshotPNG("heading")
	tm.Press("esc")
	tm.WaitGone("Turn it weekly with a fork.")
	cursorOn(t, tm, "[[Compost#No such", 4)
	tm.Press("alt+k")
	tm.WaitFor("Heading “No such heading” not found")
	tm.ExpectText("Kitchen scraps become soil.")
}

func TestHoverExplainsBrokenLinksUrlsAndTags(t *testing.T) {
	t.Parallel()
	tm := garden(t, harness.Launch{})
	cursorOn(t, tm, "[[Greenhouse]]", 4)
	tm.Press("alt+k")
	tm.WaitFor("Note not found. Follow the link to create it.")
	tm.SnapshotPNG("broken")
	tm.Press("esc")
	tm.WaitGone("Note not found")
	cursorOn(t, tm, "[docs]", 2)
	tm.Press("alt+k")
	tm.WaitFor("External link")
	tm.Press("esc")
	tm.WaitGone("External link")
	cursorOn(t, tm, "#todo", 2)
	tm.Press("alt+k")
	tm.WaitFor("3 notes with this tag")
	tm.Press("esc")
	tm.WaitGone("3 notes with this tag")
	cursorOn(t, tm, "[[Not A Link]]", 4)
	tm.Press("alt+k")
	tm.ExpectNoText("Note not found")
}

func TestHoverAppearsWhenTheMouseRestsOnALink(t *testing.T) {
	t.Parallel()
	tm := garden(t, harness.Launch{Config: bare(lightTheme)})
	x, y := find(t, tm.Screen(), "[[🌱 Seedlings]]")
	tm.MouseMove(x+5, y)
	tm.WaitFor("Started from seed in the Garden.")
	tm.SnapshotPNG("mouse")
	tx, ty := find(t, tm.Screen(), "Tomatoes")
	tm.MouseMove(tx, ty)
	tm.WaitGone("Started from seed in the Garden.")
	bx, by := find(t, tm.Screen(), "[[Greenhouse]]")
	tm.MouseMove(bx+4, by)
	tm.WaitFor("Note not found")
}
