package pixels

import (
	"testing"

	"mdoffice/e2e/harness"
	"mdoffice/e2e/rig"
)

func TestPencilDragPaintsOneUndoStepAndSavesTheExactBlock(t *testing.T) {
	t.Parallel()
	tm := openCanvas(t, artNote, harness.Launch{})
	g := locate(t, tm)
	th := builtinTheme("rainbow-dark")
	expectPixel(t, tm, g, 1, 1, red)
	expectPixel(t, tm, g, 4, 3, green)
	expectClear(t, tm, g, th, 6, 1)

	dragPixels(tm, g, rig.MouseLeft, 3, 0, 6, 0)
	park(tm, g)
	for x := 3; x <= 6; x++ {
		expectPixel(t, tm, g, x, 0, red)
	}
	tm.WaitFor("Art.md ●")
	tm.SnapshotPNG("stroke")
	painted := artHeader + block(
		"...rrrr.",
		".rr.....",
		".rr.....",
		"....gg..",
		"....gg..",
		"........",
	) + artFooter
	expectFile(t, tm, painted)

	tm.Press("ctrl+z")
	expectClear(t, tm, g, th, 3, 0)
	expectClear(t, tm, g, th, 6, 0)
	expectFile(t, tm, artNote)

	tm.Press("ctrl+y")
	expectPixel(t, tm, g, 5, 0, red)
	expectFile(t, tm, painted)
	harness.Quit(t, tm)
}

func TestRightDragPaintsTheSecondaryColour(t *testing.T) {
	t.Parallel()
	tm := openCanvas(t, artNote, harness.Launch{})
	g := locate(t, tm)
	th := builtinTheme("rainbow-dark")
	dragPixels(tm, g, rig.MouseRight, 1, 1, 2, 1)
	park(tm, g)
	expectClear(t, tm, g, th, 1, 1)
	expectClear(t, tm, g, th, 2, 1)
	expectPixel(t, tm, g, 1, 2, red)

	tm.Press("4", "x")
	dragPixels(tm, g, rig.MouseRight, 0, 5, 7, 5)
	park(tm, g)
	expectPixel(t, tm, g, 0, 5, blue)
	expectPixel(t, tm, g, 7, 5, blue)
	expectFile(t, tm, artHeader+block(
		"........",
		"........",
		".rr.....",
		"....gg..",
		"....gg..",
		"bbbbbbbb",
	)+artFooter)
	harness.Quit(t, tm)
}

func TestEscapeDuringADragCancelsTheStroke(t *testing.T) {
	t.Parallel()
	tm := openCanvas(t, artNote, harness.Launch{})
	g := locate(t, tm)
	th := builtinTheme("rainbow-dark")
	ax, ay := g.cell(0, 0)
	bx, by := g.cell(5, 0)
	tm.MouseDown(ax, ay, rig.MouseLeft)
	tm.MouseMove(bx, by)
	expectPixel(t, tm, g, 2, 0, red)
	tm.Press("esc")
	expectClear(t, tm, g, th, 2, 0)
	tm.MouseUp(bx, by, rig.MouseLeft)
	park(tm, g)
	expectClear(t, tm, g, th, 4, 0)
	s := tm.Screen()
	if s.Contains("Art.md ●") {
		t.Fatalf("a cancelled stroke modified the document:\n%s", s.Text())
	}
	tm.Press("esc")
	tm.WaitFor("Before the drawing.")
	harness.Quit(t, tm)
}
