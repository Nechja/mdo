package pixels

import (
	"strings"
	"testing"

	"mdoffice/e2e/harness"
	"mdoffice/e2e/rig"
)

func TestUndoingTheInsertedDrawingClosesTheCanvasGracefully(t *testing.T) {
	t.Parallel()
	tm := openPlain(t, harness.Launch{})
	runFromPalette(tm, "Insert Drawing")
	tm.WaitFor("Canvas size in pixels")
	tm.Press("enter")
	tm.WaitFor("Palette for the 16×16 drawing")
	tm.Press("enter")
	tm.WaitFor("16×16 px")
	tm.Press("ctrl+z")
	tm.WaitFor("The drawing is gone, so back to Write")
	s := tm.WaitFor("First paragraph.")
	tm.WaitGone("16×16 px")
	if s = tm.Screen(); s.Contains("```pixels") || strings.Contains(s.Line(0), "Pixels") {
		t.Fatalf("the canvas did not close cleanly:\n%s", s.Text())
	}
	tm.Press("ctrl+y")
	tm.WaitFor("16×16 · 6 colours · Alt+U to paint")
	tm.Press("ctrl+z")
	tm.WaitGone("```pixels")
	harness.Quit(t, tm)
}

func TestChangesOnDiskRebuildTheCanvasOrCloseIt(t *testing.T) {
	t.Parallel()
	tm := openCanvas(t, artNote, harness.Launch{})
	g := locate(t, tm)
	tm.Press("l")
	waitTool(tm, "Line")
	tm.Type("-")
	tm.WaitFor("Zoom ×6")
	edited := strings.Replace(artNote, "---\n........\n", "---\nbbbb....\n", 1)
	harness.WriteFile(t, artPath(tm), edited)
	tm.Blur()
	tm.Focus()
	tm.WaitFor("Reloaded Art.md")
	s := tm.WaitFor("Zoom ×6")
	waitTool(tm, "Line")
	g = locate(t, tm)
	unhover(tm, g)
	expectPixel(t, tm, g, 2, 0, blue)
	if !s.Contains("‹ Write") {
		t.Fatalf("the canvas closed on a harmless reload:\n%s", s.Text())
	}

	harness.WriteFile(t, artPath(tm), strings.Replace(edited, "bbbb....", "bbbbz...", 1))
	tm.Blur()
	tm.Focus()
	tm.WaitFor("The drawing broke, so back to Write")
	tm.WaitFor("1 problem · Alt+U to fix")
	tm.WaitFor("Ln 5, Col 1")
	tm.WaitGone("Zoom ×6")
	harness.Quit(t, tm)
}

func TestUndoReachesChangesMadeOutsideTheDrawing(t *testing.T) {
	t.Parallel()
	tm := openArt(t, artNote, harness.Launch{})
	tm.Type("Hi")
	tm.WaitFor("Hi# Art")
	tm.Press("alt+u")
	tm.WaitFor("8×6 px")
	g := locate(t, tm)
	clickPixel(tm, g, 0, 0)
	park(tm, g)
	expectPixel(t, tm, g, 0, 0, red)
	tm.Press("ctrl+z")
	expectClear(t, tm, g, builtinTheme("rainbow-dark"), 0, 0)
	tm.Press("ctrl+z")
	tm.WaitFor("Undid a change outside the drawing")
	expectFile(t, tm, artNote)
	tm.Press("ctrl+y")
	tm.WaitFor("Redid a change outside the drawing")
	tm.Press("ctrl+y")
	expectPixel(t, tm, g, 0, 0, red)
	tm.Press("ctrl+y")
	tm.WaitFor("Nothing to redo")
	expectFile(t, tm, "Hi"+strings.Replace(artNote, "---\n........\n", "---\nr.......\n", 1))
	harness.Quit(t, tm)
}

const listedNote = "# List\r\n\r\n- A sprite:\r\n\r\n  ```pixels\r\n  title: Heart\r\n  size: 3x3\r\n  author: nobody\r\n  palette:\r\n    .: transparent\r\n    r: #E40303 red\r\n  ---\r\n  r.r\r\n  rrr\r\n  .r.\r\n  ```\r\n\r\n- After\r\n"

func TestIndentedDrawingInAWindowsFileKeepsEveryOtherByte(t *testing.T) {
	t.Parallel()
	tm := openCanvas(t, listedNote, harness.Launch{})
	tm.WaitFor("3×3 px")
	tm.WaitFor("CRLF")
	tm.Press("right", "space")
	want := strings.Replace(listedNote, "  r.r\r\n", "  rrr\r\n", 1)
	expectFile(t, tm, want)
	tm.Press("1", "down", "down", "space")
	want = strings.Replace(want, "  .r.\r\n", "  ...\r\n", 1)
	expectFile(t, tm, want)
	tm.Press("esc")
	tm.WaitFor("Ln 5, Col")
	tm.WaitFor("3×3 · 1 colour · Alt+U to paint")
	tm.Press("ctrl+z", "ctrl+z")
	expectFile(t, tm, listedNote)
	harness.Quit(t, tm)
}

func TestASinglePixelDrawing(t *testing.T) {
	t.Parallel()
	one := "```pixels\nsize: 1x1\npalette:\n  .: transparent\n  r: #E40303 red\n---\n.\n```\n"
	tm := openCanvas(t, one, harness.Launch{})
	tm.WaitFor("1×1 px")
	g := locate(t, tm)
	tm.Press("right", "down", "space")
	unhover(tm, g)
	expectPixel(t, tm, g, 0, 0, red)
	expectFile(t, tm, strings.Replace(one, "---\n.\n", "---\nr\n", 1))
	tm.Press("ctrl+a")
	tm.WaitFor("Sel 1×1")
	tm.Press("delete", "esc")
	expectFile(t, tm, one)
	tm.Press("r")
	dragPixels(tm, g, rig.MouseLeft, 0, 0, 0, 0)
	expectFile(t, tm, strings.Replace(one, "---\n.\n", "---\nr\n", 1))
	harness.Quit(t, tm)
}
