package pixels

import (
	"strings"
	"testing"

	"mdoffice/e2e/harness"
	"mdoffice/e2e/rig"
)

func TestQC6FillResizeRecolourUndoAndRedoRoundTripAcrossARestart(t *testing.T) {
	tm := openCanvas(t, artNote, harness.Launch{})
	g := locate(t, tm)
	tm.Press("4", "f")
	tm.WaitFor("Contiguous")
	clickPixel(tm, g, 7, 5)
	park(tm, g)
	expectPixel(t, tm, g, 0, 0, blue)
	tm.Press("S")
	tm.WaitFor("Resize Canvas")
	tm.Press("ctrl+a")
	tm.Type("10")
	tm.Press("tab")
	tm.Type("4")
	tm.Press("enter")
	tm.WaitGone("Resize Canvas")
	tm.WaitFor("10×4 px")
	tm.Press("2", "E")
	tm.WaitFor("Edit Colour r")
	tm.Type("#00ff00")
	tm.Press("enter")
	tm.WaitGone("Edit Colour r")
	edited := strings.Replace(artHeader+"```pixels\nsize: 10x4\npalette:\n  .: transparent\n  r: #E40303 red\n  g: #008026 green\n  b: #004DFF blue\n---\n"+
		"bbbbbbbb..\nbrrbbbbb..\nbrrbbbbb..\nbbbbggbb..\n```\n"+artFooter, "r: #E40303 red", "r: #00FF00 red", 1)
	expectFile(t, tm, edited)
	tm.Press("ctrl+z", "ctrl+z", "ctrl+z")
	tm.WaitFor("8×6 px")
	expectFile(t, tm, artNote)
	tm.Press("ctrl+y", "ctrl+y", "ctrl+y")
	tm.WaitFor("10×4 px")
	expectFile(t, tm, edited)
	harness.Quit(t, tm)

	again := start(t, harness.Launch{Dir: tm.Dir(), Args: []string{"Art.md"}})
	again.WaitFor("```pixels")
	again.Press("alt+u")
	again.WaitFor("10×4 px")
	g = locate(t, again)
	expectPixel(t, again, g, 1, 1, rig.Hex("#00FF00"))
	expectPixel(t, again, g, 3, 0, blue)
	again.Press("ctrl+z")
	again.WaitFor("Nothing to undo")
	harness.Quit(t, again)
}
