package pixels

import (
	"strings"
	"testing"

	"mdoffice/e2e/harness"
	"mdoffice/e2e/rig"
	px "mdoffice/internal/core/pixels"
)

func artCanvas(t testing.TB) *px.Canvas {
	t.Helper()
	body := strings.TrimSuffix(strings.TrimPrefix(artBlock, "```pixels\n"), "```\n")
	canvas, err := px.Parse(body)
	if err != nil {
		t.Fatal(err)
	}
	return canvas
}

func noteWith(c *px.Canvas) string {
	return artHeader + strings.Join(px.FencedBlock(c), "\n") + "\n" + artFooter
}

func TestShapeToolsDrawKnownShapesWithALivePreview(t *testing.T) {
	t.Parallel()
	tm := openCanvas(t, artNote, harness.Launch{})
	g := locate(t, tm)
	th := builtinTheme("rainbow-dark")
	tm.Press("4", "r")
	tm.WaitFor("Outline")

	ax, ay := g.cell(0, 0)
	bx, by := g.cell(7, 5)
	tm.MouseDown(ax, ay, rig.MouseLeft)
	tm.MouseMove(bx, by)
	expectPixel(t, tm, g, 3, 0, blue)
	expectPixel(t, tm, g, 0, 3, blue)
	expectClear(t, tm, g, th, 3, 3)
	tm.SnapshotPNG("rubber-band")
	if s := tm.Screen(); s.Contains("Art.md ●") {
		t.Fatalf("the preview already changed the document:\n%s", s.Text())
	}
	tm.MouseUp(bx, by, rig.MouseLeft)
	park(tm, g)
	outlined := artHeader + block(
		"bbbbbbbb",
		"brr....b",
		"brr....b",
		"b...gg.b",
		"b...gg.b",
		"bbbbbbbb",
	) + artFooter
	expectFile(t, tm, outlined)

	tm.Press("t")
	tm.WaitFor("Filled")
	dragPixels(tm, g, rig.MouseLeft, 3, 1, 4, 2)
	park(tm, g)
	expectPixel(t, tm, g, 4, 2, blue)
	expectFile(t, tm, artHeader+block(
		"bbbbbbbb",
		"brrbb..b",
		"brrbb..b",
		"b...gg.b",
		"b...gg.b",
		"bbbbbbbb",
	)+artFooter)

	tm.Press("ctrl+z", "ctrl+z")
	expectClear(t, tm, g, th, 0, 0)
	expectFile(t, tm, artNote)
	harness.Quit(t, tm)
}

func TestLineAndEllipseMatchTheEngineAndShiftConstrains(t *testing.T) {
	t.Parallel()
	tm := openCanvas(t, artNote, harness.Launch{})
	g := locate(t, tm)
	tm.Press("4", "l")
	waitTool(tm, "Line")
	dragPixels(tm, g, rig.MouseLeft, 0, 5, 7, 3)
	park(tm, g)
	want := artCanvas(t)
	want.DrawShape(px.Shape{Kind: px.LineShape, From: px.Point{X: 0, Y: 5}, To: px.Point{X: 7, Y: 3}, Brush: px.Brush{Size: 1}}, 3)
	expectFile(t, tm, noteWith(want))

	dragPixels(tm, g, rig.MouseLeft, 0, 0, 7, 2, rig.Shift)
	park(tm, g)
	for x := 0; x < 8; x++ {
		want.Set(x, 0, 3)
	}
	expectFile(t, tm, noteWith(want))

	tm.Press("o")
	waitTool(tm, "Ellipse")
	dragPixels(tm, g, rig.MouseLeft, 2, 1, 6, 5)
	park(tm, g)
	want.DrawShape(px.Shape{Kind: px.EllipseShape, From: px.Point{X: 2, Y: 1}, To: px.Point{X: 6, Y: 5}, Brush: px.Brush{Size: 1}}, 3)
	expectFile(t, tm, noteWith(want))

	tm.Press("ctrl+z", "ctrl+z", "ctrl+z")
	tm.Press("r")
	waitTool(tm, "Rectangle")
	dragPixels(tm, g, rig.MouseLeft, 1, 0, 7, 3, rig.Shift)
	park(tm, g)
	expectFile(t, tm, artHeader+block(
		".bbbbbbb",
		".br....b",
		".br....b",
		".b..gg.b",
		".b..gg.b",
		".b.....b",
	)+artFooter)
	harness.Quit(t, tm)
}

func TestFillPickerAndEraser(t *testing.T) {
	t.Parallel()
	tm := openCanvas(t, artNote, harness.Launch{})
	g := locate(t, tm)
	th := builtinTheme("rainbow-dark")
	tm.Press("4", "f")
	tm.WaitFor("Contiguous")
	clickPixel(tm, g, 7, 5)
	park(tm, g)
	expectPixel(t, tm, g, 0, 0, blue)
	expectFile(t, tm, artHeader+block(
		"bbbbbbbb",
		"brrbbbbb",
		"brrbbbbb",
		"bbbbggbb",
		"bbbbggbb",
		"bbbbbbbb",
	)+artFooter)

	tm.ClickText("Contiguous")
	tm.WaitFor("Global")
	tm.Press("3")
	clickPixel(tm, g, 1, 1)
	park(tm, g)
	expectPixel(t, tm, g, 2, 2, green)
	expectFile(t, tm, artHeader+block(
		"bbbbbbbb",
		"bggbbbbb",
		"bggbbbbb",
		"bbbbggbb",
		"bbbbggbb",
		"bbbbbbbb",
	)+artFooter)

	tm.Press("ctrl+z", "ctrl+z")
	expectClear(t, tm, g, th, 0, 0)
	tm.Press("p", "i")
	waitTool(tm, "Picker")
	clickPixel(tm, g, 4, 3)
	waitTool(tm, "Pencil")
	tm.WaitFor("[g]")
	cx, cy := g.cell(1, 1)
	tm.Press("i")
	tm.RightClick(cx, cy)
	tm.WaitFor("(r)")
	waitTool(tm, "Pencil")
	clickPixel(tm, g, 0, 0)
	tm.Press("e")
	waitTool(tm, "Eraser")
	dragPixels(tm, g, rig.MouseLeft, 4, 3, 5, 3)
	park(tm, g)
	expectClear(t, tm, g, th, 4, 3)
	expectFile(t, tm, artHeader+block(
		"g.......",
		".rr.....",
		".rr.....",
		"........",
		"....gg..",
		"........",
	)+artFooter)
	harness.Quit(t, tm)
}

func TestKeyboardOnlyDrawing(t *testing.T) {
	t.Parallel()
	tm := openCanvas(t, artNote, harness.Launch{})
	g := locate(t, tm)
	tm.WaitFor("X 0, Y 0")
	tm.Press("space")
	tm.Press("right", "right", "down")
	tm.WaitFor("X 2, Y 1")
	tm.Press("shift+right")
	tm.WaitFor("X 6, Y 1")
	tm.Press("3", "enter")
	tm.Press("left", "left", "left", "left", "left", "left", "left", "left", "down", "down", "down", "down", "down", "down")
	tm.WaitFor("X 0, Y 5")
	tm.Press("4", "d")
	tm.WaitFor("pen down")
	tm.Press("right", "right", "right")
	tm.WaitFor("X 3, Y 5")
	if s := tm.Screen(); s.Contains("Art.md ●") == false {
		t.Fatalf("earlier dabs did not modify the document:\n%s", s.Text())
	}
	tm.Press("d")
	tm.WaitGone("pen down")
	tm.Press("up", "up")
	want := artHeader + block(
		"r.......",
		".rr...g.",
		".rr.....",
		"....gg..",
		"....gg..",
		"bbbb....",
	) + artFooter
	expectFile(t, tm, want)

	tm.Press("l", "enter")
	tm.Press("right", "right", "right", "right")
	tm.WaitFor("X 7, Y 3")
	expectPixelNear(t, tm, g, 5, 3, blue)
	tm.Press("esc")
	tm.WaitFor("Line   X 7, Y 3")
	expectPixelNear(t, tm, g, 5, 3, green)
	if s := tm.Screen(); s.Contains("Art.md ●") {
		t.Fatalf("a cancelled anchor changed the document:\n%s", s.Text())
	}
	tm.Press("enter", "left", "left", "left", "left", "left", "left", "left", "enter")
	expectFile(t, tm, artHeader+block(
		"r.......",
		".rr...g.",
		".rr.....",
		"bbbbbbbb",
		"....gg..",
		"bbbb....",
	)+artFooter)

	tm.Press("ctrl+z")
	expectPixelNear(t, tm, g, 5, 3, green)
	tm.Press("ctrl+z")
	expectFile(t, tm, artHeader+block(
		"r.......",
		".rr...g.",
		".rr.....",
		"....gg..",
		"....gg..",
		"........",
	)+artFooter)
	harness.Quit(t, tm)
}

func TestKeyboardPenCancelsWithEscape(t *testing.T) {
	t.Parallel()
	tm := openCanvas(t, artNote, harness.Launch{})
	g := locate(t, tm)
	th := builtinTheme("rainbow-dark")
	tm.Press("d", "right", "right", "right", "down")
	tm.WaitFor("X 3, Y 1")
	expectPixel(t, tm, g, 1, 0, red)
	tm.Press("esc")
	tm.WaitGone("pen down")
	expectClear(t, tm, g, th, 1, 0)
	s := tm.WaitFor("Pencil   X 3, Y 1")
	if s.Contains("Art.md ●") {
		t.Fatalf("a cancelled pen stroke changed the document:\n%s", s.Text())
	}
	harness.Quit(t, tm)
}

func TestToolOptionsByKeyAndMouse(t *testing.T) {
	t.Parallel()
	tm := openCanvas(t, artNote, harness.Launch{})
	g := locate(t, tm)
	tm.Press("]", "]")
	s := tm.WaitFor("Size  -  3  +")
	tm.Press("[")
	tm.WaitFor("Size  -  2  +")
	x, y := find(t, s, "Size  -  ")
	tm.Click(x+13, y)
	tm.WaitFor("Size  -  3  +")
	tm.Click(x+7, y)
	tm.Click(x+7, y)
	tm.WaitFor("Size  -  1  +")
	tm.Press("b")
	tm.WaitFor("Round")
	tm.ClickText("Round")
	tm.WaitFor("Square")

	tm.Press("]", "m")
	tm.WaitFor("Mirror left and right")
	clickPixel(tm, g, 0, 0)
	park(tm, g)
	expectFile(t, tm, artHeader+block(
		"rr....rr",
		"rrr...rr",
		".rr.....",
		"....gg..",
		"....gg..",
		"........",
	)+artFooter)
	tm.Press("m")
	tm.WaitFor("Mirror top and bottom")
	tm.Press("m")
	tm.WaitFor("Mirror four ways")
	tm.Press("m")
	tm.WaitFor("Mirror off")
	harness.Quit(t, tm)
}
