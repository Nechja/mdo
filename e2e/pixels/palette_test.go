package pixels

import (
	"fmt"
	"strings"
	"testing"

	"mdoffice/e2e/harness"
	"mdoffice/e2e/rig"
	px "mdoffice/internal/core/pixels"
)

func TestSwatchesPickPrimaryAndSecondaryByMouseAndKeys(t *testing.T) {
	t.Parallel()
	tm := openCanvas(t, artNote, harness.Launch{})
	g := locate(t, tm)
	s := tm.WaitFor("[r]")
	if !s.Contains("(.)") || !s.Contains("r red") || !s.Contains(". erases") {
		t.Fatalf("the palette strip does not show the current colours:\n%s", s.Text())
	}
	x, y := find(t, s, "[r]")
	if got := s.Cell(x+1, y).Bg; got != red {
		t.Fatalf("the red swatch is %s", got)
	}
	if got := s.Cell(x+5, y).Bg; got != green {
		t.Fatalf("the green swatch is %s", got)
	}
	tm.Click(x+5, y)
	tm.WaitFor("[g]")
	tm.WaitFor("g green")
	tm.RightClick(x+9, y)
	s = tm.WaitFor("(b)")
	tm.WaitFor("b blue")
	tm.SnapshotPNG("palette")
	lx, ly := find(t, s, "g green")
	tm.Click(lx, ly)
	tm.WaitFor("[b]")
	tm.WaitFor("(g)")
	tm.Press("x")
	tm.WaitFor("[g]")
	tm.Press(",")
	tm.WaitFor("[r]")
	tm.Press(".", ".")
	tm.WaitFor("[b]")
	tm.Press("2")
	tm.WaitFor("[r]")
	dragPixels(tm, g, rig.MouseRight, 0, 0, 1, 0)
	park(tm, g)
	expectPixel(t, tm, g, 0, 0, blue)
	finish(t, tm)
}

func TestAddColourDialogShowsALiveSwatch(t *testing.T) {
	t.Parallel()
	tm := openCanvas(t, artNote, harness.Launch{})
	g := locate(t, tm)
	s := tm.Screen()
	x, y := find(t, s, "Flag")
	tm.Click(x-4, y)
	tm.WaitFor("Add Colour")
	tm.WaitFor("Not a colour yet")
	tm.Type("zz")
	tm.WaitFor("Not a colour yet")
	tm.Press("enter")
	tm.WaitFor("Add Colour")
	tm.Press("ctrl+a")
	tm.Type("#F0A")
	s = tm.WaitFor("#FF00AA")
	tm.SnapshotPNG("add-colour")
	hx, hy := find(t, s, "#FF00AA")
	if got := s.Cell(hx, hy).Bg; got != rig.Hex("#FF00AA") {
		t.Fatalf("the live swatch is %s", got)
	}
	tm.Press("esc")
	tm.WaitGone("Add Colour")
	if s := tm.Screen(); s.Contains("Art.md ●") {
		t.Fatalf("a cancelled colour changed the document:\n%s", s.Text())
	}

	tm.Press("N")
	tm.WaitFor("Add Colour")
	tm.Type("ff00aa")
	tm.Press("enter")
	tm.WaitFor("[a]")
	clickPixel(tm, g, 0, 0)
	park(tm, g)
	expectPixel(t, tm, g, 0, 0, rig.Hex("#FF00AA"))
	want := strings.Replace(artNote, "  b: #004DFF blue\n", "  b: #004DFF blue\n  a: #FF00AA\n", 1)
	want = strings.Replace(want, "---\n........\n", "---\na.......\n", 1)
	expectFile(t, tm, want)

	tm.Press("N")
	tm.WaitFor("Add Colour")
	tm.Type("E40303")
	tm.Press("enter")
	tm.WaitFor("#E40303 is already in the palette")
	tm.WaitFor("[r]")
	tm.Press("ctrl+z", "ctrl+z")
	expectFile(t, tm, artNote)
	harness.Quit(t, tm)
}

func TestEditColourPreviewsLiveAndRewritesOnePaletteLine(t *testing.T) {
	t.Parallel()
	tm := openCanvas(t, artNote, harness.Launch{})
	g := locate(t, tm)
	lime := rig.Hex("#00FF00")
	tm.Press("down", "down", "down", "down", "down")
	tm.Press("E")
	tm.WaitFor("Edit Colour r")
	tm.Type("#00ff00")
	expectPixel(t, tm, g, 1, 1, lime)
	if s := tm.Screen(); s.Contains("Art.md ●") {
		t.Fatalf("the live preview changed the document:\n%s", s.Text())
	}
	tm.Press("esc")
	tm.WaitGone("Edit Colour r")
	expectPixel(t, tm, g, 1, 1, red)

	s := tm.Screen()
	x, y := find(t, s, "[r]")
	tm.DoubleClick(x+1, y)
	tm.WaitFor("Edit Colour r")
	tm.Type("#00ff00")
	tm.Press("enter")
	tm.WaitGone("Edit Colour r")
	expectPixel(t, tm, g, 1, 1, lime)
	expectFile(t, tm, strings.Replace(artNote, "r: #E40303 red", "r: #00FF00 red", 1))
	tm.Press("ctrl+z")
	expectPixel(t, tm, g, 1, 1, red)

	tm.Press("1", "E")
	tm.WaitFor("Transparent has no colour to edit")
	finish(t, tm)
}

func TestRemoveUnusedAndReplaceColour(t *testing.T) {
	t.Parallel()
	tm := openCanvas(t, artNote, harness.Launch{})
	g := locate(t, tm)
	tm.Press("U")
	tm.WaitFor("Removed 1 unused colour")
	trimmed := strings.Replace(artNote, "  b: #004DFF blue\n", "", 1)
	expectFile(t, tm, trimmed)

	tm.Press("Y")
	tm.WaitFor("Which colour should go?")
	s := tm.WaitFor("r  #E40303 red")
	if !s.Contains("4 pixels") || !s.Contains("40 pixels") {
		t.Fatalf("the colour list does not count pixels:\n%s", s.Text())
	}
	tm.Type("red")
	tm.Press("enter")
	tm.WaitFor("Paint those pixels with")
	tm.Type("green")
	tm.Press("enter")
	tm.WaitGone("Paint those pixels with")
	expectPixel(t, tm, g, 1, 1, green)
	expectFile(t, tm, strings.ReplaceAll(trimmed, "rr", "gg"))

	tm.Press("Y")
	tm.WaitFor("Which colour should go?")
	tm.Press("esc")
	tm.WaitGone("Which colour should go?")
	tm.Press("ctrl+z", "ctrl+z")
	expectFile(t, tm, artNote)
	harness.Quit(t, tm)
}

func TestPaletteFromFlagPreviewsLiveBeforeRemapping(t *testing.T) {
	t.Parallel()
	tm := openCanvas(t, artNote, harness.Launch{})
	g := locate(t, tm)
	tm.ClickText("Flag")
	tm.WaitFor("Palette from Flag")
	tm.Type("Trans")
	want := artCanvas(t)
	want.RemapPalette(px.FlagPalettes()[2].Colours)
	entry, _ := want.Entry(want.At(1, 1))
	expectPixel(t, tm, g, 1, 1, pixelColor(entry.Colour))
	tm.SnapshotPNG("flag-preview")
	if s := tm.Screen(); s.Contains("Art.md ●") {
		t.Fatalf("the flag preview changed the document:\n%s", s.Text())
	}
	tm.Press("esc")
	tm.WaitGone("Palette from Flag")
	expectPixel(t, tm, g, 1, 1, red)

	tm.Press("P")
	tm.WaitFor("Palette from Flag")
	tm.Type("Trans")
	tm.Press("enter")
	tm.WaitFor("Palette is now Trans")
	expectPixel(t, tm, g, 1, 1, pixelColor(entry.Colour))
	expectFile(t, tm, noteWith(want))
	tm.Press("ctrl+z")
	expectPixel(t, tm, g, 1, 1, red)
	expectFile(t, tm, artNote)
	harness.Quit(t, tm)
}

func wideNote() string {
	keys := "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMN"
	var b strings.Builder
	b.WriteString("```pixels\nsize: 4x2\npalette:\n  .: transparent\n")
	for i, key := range keys {
		fmt.Fprintf(&b, "  %c: #%02X%02X%02X\n", key, 40+i*5, 250-i*6, (i*37)%256)
	}
	b.WriteString("---\nabcd\n....\n```\n")
	return b.String()
}

func TestALargePaletteScrolls(t *testing.T) {
	t.Parallel()
	tm := openCanvas(t, wideNote(), harness.Launch{})
	s := tm.WaitFor("[a]")
	if s.Contains(" N ") {
		t.Fatalf("all 41 swatches fit, the strip has nothing to scroll:\n%s", s.Text())
	}
	x, y := find(t, s, "[a]")
	tm.SnapshotPNG("many-colours")
	tm.Wheel(x, y, 30)
	tm.WaitFor(" N ")
	tm.WaitGone("[a]")
	tm.Wheel(x, y, -60)
	tm.WaitFor("[a]")
	for i := 0; i < 39; i++ {
		tm.Press(".")
	}
	tm.WaitFor("[N]")
	tm.Press("1")
	s = tm.WaitFor("[.]")
	sx, sy := find(t, s, "›")
	tm.Click(sx, sy)
	tm.WaitGone("[.]")
	harness.Quit(t, tm)
}
