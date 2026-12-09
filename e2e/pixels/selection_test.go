package pixels

import (
	"testing"

	"mdoffice/e2e/harness"
	"mdoffice/e2e/rig"
)

const paletteLines = "palette:\n  .: transparent\n  r: #E40303 red\n  g: #008026 green\n  b: #004DFF blue\n---\n"

func clip(size string, rows string) string {
	return "```pixels\nsize: " + size + "\n" + paletteLines + rows + "```\n"
}

func TestSelectionMovesCopiesAndNudgesWithExactUndo(t *testing.T) {
	t.Parallel()
	tm := openCanvas(t, artNote, harness.Launch{})
	g := locate(t, tm)
	th := builtinTheme("rainbow-dark")
	tm.Press("s")
	waitTool(tm, "Select")
	dragPixels(tm, g, rig.MouseLeft, 1, 1, 2, 2)
	tm.WaitFor("Sel 2×2")
	tm.SnapshotPNG("marquee")
	tm.Press("ctrl+c")
	tm.ExpectClipboard(clip("2x2", "rr\nrr\n"))
	tm.WaitFor("Copied 2×2")

	dragPixels(tm, g, rig.MouseLeft, 1, 1, 5, 0)
	park(tm, g)
	expectClear(t, tm, g, th, 2, 2)
	moved := artHeader + block(
		".....rr.",
		".....rr.",
		"........",
		"....gg..",
		"....gg..",
		"........",
	) + artFooter
	expectFile(t, tm, moved)

	tm.Press("down")
	nudged := artHeader + block(
		"........",
		".....rr.",
		".....rr.",
		"....gg..",
		"....gg..",
		"........",
	) + artFooter
	expectFile(t, tm, nudged)

	tm.Press("ctrl+z")
	expectFile(t, tm, moved)
	tm.WaitFor("Sel 2×2")
	tm.Press("shift+left")
	expectFile(t, tm, artHeader+block(
		".rr.....",
		".rr.....",
		"........",
		"....gg..",
		"....gg..",
		"........",
	)+artFooter)

	tm.Press("esc")
	tm.WaitGone("Sel 2×2")
	waitTool(tm, "Select")
	tm.Press("ctrl+z", "ctrl+z")
	expectFile(t, tm, artNote)
	tm.Press("ctrl+z")
	tm.WaitFor("Nothing to undo")
	harness.Quit(t, tm)
}

func TestCutPasteDeleteAndSelectAll(t *testing.T) {
	t.Parallel()
	tm := openCanvas(t, artNote, harness.Launch{})
	g := locate(t, tm)
	th := builtinTheme("rainbow-dark")
	tm.Press("s")
	dragPixels(tm, g, rig.MouseLeft, 4, 3, 5, 4)
	tm.WaitFor("Sel 2×2")
	tm.Press("ctrl+x")
	tm.ExpectClipboard(clip("2x2", "gg\ngg\n"))
	tm.WaitFor("Cut 2×2")
	park(tm, g)
	expectClear(t, tm, g, th, 4, 3)
	tm.Press("esc")
	tm.WaitGone("Sel 2×2")

	cx, cy := g.cell(0, 0)
	tm.MouseMove(cx, cy)
	tm.WaitFor("X 0, Y 0")
	tm.Press("ctrl+v")
	tm.WaitFor("Pasted 2×2")
	tm.WaitFor("Sel 2×2")
	park(tm, g)
	expectFile(t, tm, artHeader+block(
		"gg......",
		"ggr.....",
		".rr.....",
		"........",
		"........",
		"........",
	)+artFooter)

	tm.Press("right", "right", "right")
	expectFile(t, tm, artHeader+block(
		"...gg...",
		".rrgg...",
		".rr.....",
		"........",
		"........",
		"........",
	)+artFooter)

	tm.Press("ctrl+a")
	tm.WaitFor("Sel 8×6")
	tm.Press("delete")
	park(tm, g)
	expectClear(t, tm, g, th, 1, 1)
	expectFile(t, tm, artHeader+block(
		"........",
		"........",
		"........",
		"........",
		"........",
		"........",
	)+artFooter)
	tm.Press("ctrl+z")
	expectPixel(t, tm, g, 3, 0, green)
	finish(t, tm)
}

func TestSelectionTransformsAndCrop(t *testing.T) {
	t.Parallel()
	tm := openCanvas(t, artNote, harness.Launch{})
	g := locate(t, tm)
	tm.Press("4")
	clickPixel(tm, g, 3, 1)
	tm.Press("s")
	dragPixels(tm, g, rig.MouseLeft, 1, 1, 3, 2)
	tm.WaitFor("Sel 3×2")
	tm.Press("H")
	expectFile(t, tm, artHeader+block(
		"........",
		".brr....",
		"..rr....",
		"....gg..",
		"....gg..",
		"........",
	)+artFooter)
	tm.Press("V")
	expectFile(t, tm, artHeader+block(
		"........",
		"..rr....",
		".brr....",
		"....gg..",
		"....gg..",
		"........",
	)+artFooter)
	tm.ClickText("Rotate")
	tm.WaitFor("Sel 2×3")
	expectFile(t, tm, artHeader+block(
		"........",
		".b......",
		".rr.....",
		".rr.gg..",
		"....gg..",
		"........",
	)+artFooter)
	tm.Press("L")
	tm.WaitFor("Sel 3×2")
	tm.Press("C")
	tm.WaitFor("3×2 px")
	expectFile(t, tm, artHeader+"```pixels\nsize: 3x2\n"+paletteLines+".rr\nbrr\n```\n"+artFooter)
	tm.Press("ctrl+z")
	tm.WaitFor("8×6 px")
	finish(t, tm)
}

func TestTransparentPasteAndPastedText(t *testing.T) {
	t.Parallel()
	tm := openCanvas(t, artNote, harness.Launch{})
	g := locate(t, tm)
	cx, cy := g.cell(1, 1)
	tm.MouseMove(cx, cy)
	tm.WaitFor("X 1, Y 1")
	tm.Paste(clip("2x2", "b.\n.b\n"))
	tm.WaitFor("Pasted 2×2")
	park(tm, g)
	opaque := artHeader + block(
		"........",
		".b......",
		"..b.....",
		"....gg..",
		"....gg..",
		"........",
	) + artFooter
	expectFile(t, tm, opaque)
	tm.ClickText("Transparent paste")
	see := artHeader + block(
		"........",
		".br.....",
		".rb.....",
		"....gg..",
		"....gg..",
		"........",
	) + artFooter
	expectFile(t, tm, see)
	tm.Press("T")
	expectFile(t, tm, opaque)
	tm.Press("T", "esc")
	tm.WaitGone("Sel 2×2")
	tm.Press("ctrl+z", "ctrl+z", "ctrl+z", "ctrl+z")
	expectFile(t, tm, artNote)

	tm.Paste("just some words\n")
	tm.WaitFor("The clipboard does not hold a drawing")
	harness.Quit(t, tm)
}

func TestMarchingAntsAnimateUnlessMotionIsReduced(t *testing.T) {
	t.Parallel()
	tm := openCanvas(t, artNote, harness.Launch{Motion: true})
	g := locate(t, tm)
	tm.Press("ctrl+a")
	tm.WaitFor("Sel 8×6")
	park(tm, g)
	x, y := g.x0+g.zoom*3, g.y0
	first := tm.Screen().Cell(x, y).Fg
	tm.WaitForFunc("the marquee to march", func(s *rig.Screen) bool { return s.Cell(x, y).Fg != first })
	harness.Quit(t, tm)
}
