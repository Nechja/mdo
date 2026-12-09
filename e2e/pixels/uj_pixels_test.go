package pixels

import (
	"strings"
	"testing"

	"mdoffice/e2e/harness"
	"mdoffice/e2e/rig"
	px "mdoffice/internal/core/pixels"
)

func TestUJEscFromTheCanvasSaysWhichKeyReopensIt(t *testing.T) {
	t.Parallel()
	tm := openCanvas(t, artNote, harness.Launch{})
	tm.Press("esc")
	s := tm.WaitFor("Back to editing text · Alt+U reopens")
	_, y := find(t, s, "Back to editing text")
	if !strings.Contains(s.Line(y)+s.Line(y+1), "canvas") {
		t.Fatalf("the toast does not say what the key reopens:\n%s", s.Text())
	}
	tm.WaitFor("Before the drawing.")
	tm.Press("alt+u")
	tm.WaitFor("8×6 px")
	harness.Quit(t, tm)
}

func TestUJQuestionMarkListsTheCanvasKeys(t *testing.T) {
	t.Parallel()
	tm := openCanvas(t, artNote, harness.Launch{})
	tm.Press("?")
	s := tm.WaitFor("Pixels Keys")
	if !s.Contains("Move the cursor") || !s.Contains("Esc") {
		t.Fatalf("the canvas keys lack the basics:\n%s", s.Text())
	}
	tm.Type("undo")
	s = tm.WaitFor("Ctrl+Z")
	if !s.Contains("Undo") {
		t.Fatalf("the canvas keys lack Undo:\n%s", s.Text())
	}
	tm.Press("ctrl+a")
	tm.Type("flip hor")
	s = tm.WaitFor("Flip Horizontal")
	if !s.Contains("Shift+H") {
		t.Fatalf("the canvas keys do not show the Flip Horizontal key:\n%s", s.Text())
	}
	tm.Press("ctrl+a")
	tm.Type("add colour")
	tm.WaitFor("Add Colour…")
	tm.Press("enter")
	tm.WaitGone("Pixels Keys")
	tm.WaitFor("a name like olive")
	tm.Press("esc")
	tm.WaitGone("a name like olive")
	tm.WaitFor("8×6 px")

	clickMenu(t, tm, "Pixels")
	tm.ClickText("Canvas Keys…")
	tm.WaitFor("Pixels Keys")
	tm.Press("esc")
	tm.WaitGone("Pixels Keys")
	tm.WaitFor("8×6 px")
	harness.Quit(t, tm)
}

func TestUJEarthPresetRemapsThePalette(t *testing.T) {
	t.Parallel()
	tm := openCanvas(t, artNote, harness.Launch{})
	g := locate(t, tm)
	tm.Press("P")
	tm.WaitFor("Palette from Flag")
	tm.Type("Earth")
	tm.Press("enter")
	tm.WaitFor("Palette is now Earth")
	want := artCanvas(t)
	want.RemapPalette(px.EarthPalette().Colours)
	entry, _ := want.Entry(want.At(1, 1))
	expectPixel(t, tm, g, 1, 1, pixelColor(entry.Colour))
	expectFile(t, tm, noteWith(want))
	harness.Quit(t, tm)
}

func TestUJNewDrawingOffersTheEarthPalette(t *testing.T) {
	t.Parallel()
	tm := start(t, harness.Launch{Dir: vaultWith(t, map[string]string{"Plain.md": "# Plain\n"}), Args: []string{"Plain.md"}})
	tm.WaitFor("# Plain")
	runFromPalette(tm, "Insert Drawing")
	tm.WaitFor("Canvas size in pixels")
	tm.Type("8x8")
	tm.Press("enter")
	s := tm.WaitFor("Palette for the 8×8 drawing")
	for _, name := range []string{"Classic 16 colours", "Earth", "Nonbinary"} {
		if !s.Contains(name) {
			t.Fatalf("the palette choice %q is missing:\n%s", name, s.Text())
		}
	}
	tm.Type("Earth")
	tm.Press("enter")
	tm.WaitFor("Zoom ")
	tm.Press("esc")
	tm.WaitFor("```pixels")
	tm.WaitFor("terracotta")
	harness.Quit(t, tm)
}

func TestUJColourDialogAcceptsColourNames(t *testing.T) {
	t.Parallel()
	tm := openCanvas(t, artNote, harness.Launch{})
	tm.Press("N")
	tm.WaitFor("Add Colour")
	tm.Type("Terracotta")
	s := tm.WaitFor("#C8553D")
	hx, hy := find(t, s, "#C8553D")
	if got := s.Cell(hx, hy).Bg; got != rig.Hex("#C8553D") {
		t.Fatalf("the live swatch is %s", got)
	}
	tm.Press("enter")
	tm.WaitGone("Add Colour")
	if text := save(t, tm); !strings.Contains(text, "#C8553D") {
		t.Fatalf("the named colour was not added:\n%s", text)
	}

	tm.Press("2", "E")
	tm.WaitFor("Edit Colour r")
	tm.Type("sky blue")
	tm.WaitFor("#87CEEB")
	tm.Press("enter")
	tm.WaitGone("Edit Colour r")
	if text := save(t, tm); !strings.Contains(text, "r: #87CEEB red") {
		t.Fatalf("the named colour did not recolour red:\n%s", text)
	}
	harness.Quit(t, tm)
}
