package pixels

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"mdoffice/e2e/harness"
	"mdoffice/e2e/rig"
	px "mdoffice/internal/core/pixels"
)

func leftDragTo(x, y int) string { return fmt.Sprintf("\x1b[<32;%d;%dM", x+1, y+1) }

func TestQAAStrokeWhoseReleaseWasLostIsKeptWhenTheButtonIsPressedAgain(t *testing.T) {
	t.Parallel()
	tm := openCanvas(t, artNote, harness.Launch{})
	g := locate(t, tm)
	th := builtinTheme("rainbow-dark")
	ax, ay := g.cell(0, 0)
	bx, by := g.cell(3, 0)
	tm.MouseDown(ax, ay, rig.MouseLeft)
	tm.SendRaw(leftDragTo(bx, by))
	expectPixel(t, tm, g, 2, 0, red)
	cx, cy := g.cell(6, 4)
	tm.MouseDown(cx, cy, rig.MouseLeft)
	tm.MouseUp(cx, cy, rig.MouseLeft)
	park(tm, g)
	expectPixel(t, tm, g, 6, 4, red)
	expectPixel(t, tm, g, 2, 0, red)
	stroke := artHeader + block(
		"rrrr....",
		".rr.....",
		".rr.....",
		"....gg..",
		"....gg..",
		"........",
	) + artFooter
	expectFile(t, tm, strings.Replace(stroke, "....gg..\n........", "....ggr.\n........", 1))
	tm.Press("ctrl+z")
	expectFile(t, tm, stroke)

	dx, dy := g.cell(0, 5)
	ex, ey := g.cell(3, 5)
	tm.MouseDown(dx, dy, rig.MouseLeft)
	tm.SendRaw(leftDragTo(ex, ey))
	expectPixel(t, tm, g, 2, 5, red)
	tm.MouseDown(ex, ey, rig.MouseRight)
	expectClear(t, tm, g, th, 2, 5)
	tm.MouseUp(ex, ey, rig.MouseRight)
	tm.MouseUp(ex, ey, rig.MouseLeft)
	park(tm, g)
	expectClear(t, tm, g, th, 0, 5)
	expectFile(t, tm, stroke)
	tm.Press("ctrl+z")
	expectFile(t, tm, artNote)
	harness.Quit(t, tm)
}

func TestQATheCompactBarOffersEveryToolAtFortyColumns(t *testing.T) {
	t.Parallel()
	tm := openCanvas(t, artNote, harness.Launch{Cols: 40, Rows: 10})
	s := tm.WaitFor("Zoom ×1")
	_, y := find(t, s, "‹")
	tools := []struct{ glyph, name string }{
		{"⌫", "Eraser"}, {"╱", "Line"}, {"▭", "Rectangle"}, {"○", "Ellipse"}, {"▧", "Fill"},
		{"⌖", "Picker"}, {"⬚", "Select"}, {"✥", "Pan"}, {"✎", "Pencil"},
	}
	for _, tool := range tools {
		x := strings.Index(s.Line(y), tool.glyph)
		if x < 0 {
			t.Fatalf("the %s tool is not on the compact bar %q", tool.name, s.Line(y))
		}
		tm.Click(len([]rune(s.Line(y)[:x])), y)
		waitTool(tm, tool.name)
	}
	plus := strings.LastIndex(s.Line(y), "+")
	if plus < 0 {
		t.Fatalf("the compact bar lost its zoom buttons: %q", s.Line(y))
	}
	tm.Click(len([]rune(s.Line(y)[:plus])), y)
	tm.WaitFor("Zoom ×2")
	minus := strings.LastIndex(s.Line(y), "-")
	tm.Click(len([]rune(s.Line(y)[:minus])), y)
	tm.WaitFor("Zoom ×1")
	harness.Quit(t, tm)
}

func TestQAConstrainSnapsShapesWithoutTheShiftKey(t *testing.T) {
	t.Parallel()
	tm := openCanvas(t, artNote, harness.Launch{})
	g := locate(t, tm)
	tm.Press("l")
	waitTool(tm, "Line")
	tm.WaitFor("Constrain")
	tm.Press("q")
	tm.WaitFor("Constrained: lines snap to 45 degrees")
	tm.Press("enter", "right", "right", "right", "right", "right", "right", "right", "down")
	tm.WaitFor("X 7, Y 1")
	expectPixel(t, tm, g, 5, 0, red)
	tm.Press("enter")
	line := artHeader + block(
		"rrrrrrrr",
		".rr.....",
		".rr.....",
		"....gg..",
		"....gg..",
		"........",
	) + artFooter
	expectFile(t, tm, line)
	tm.Press("ctrl+z", "r")
	waitTool(tm, "Rectangle")
	dragPixels(tm, g, rig.MouseLeft, 0, 0, 5, 2)
	park(tm, g)
	expectFile(t, tm, artHeader+block(
		"rrrrrr..",
		"rrr..r..",
		"rrr..r..",
		"r...gr..",
		"r...gr..",
		"rrrrrr..",
	)+artFooter)
	tm.Press("ctrl+z")
	tm.ClickText("Constrain")
	tm.WaitFor("Shapes are free again")
	dragPixels(tm, g, rig.MouseLeft, 0, 0, 5, 2)
	park(tm, g)
	expectFile(t, tm, artHeader+block(
		"rrrrrr..",
		"rrr..r..",
		"rrrrrr..",
		"....gg..",
		"....gg..",
		"........",
	)+artFooter)
	harness.Quit(t, tm)
}

func TestQAExportAsksBeforeReplacingAnExistingPNG(t *testing.T) {
	t.Parallel()
	tm := openCanvas(t, artNote, harness.Launch{})
	export := func() {
		tm.Press("O")
		tm.WaitFor("Scale: how many image pixels per drawing pixel")
		tm.Press("enter")
	}
	export()
	tm.WaitFor("Exported Art.png")
	file := filepath.Join(tm.Dir(), "Art.png")
	first, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	tm.Press("space")
	tm.WaitFor("Art.md ●")
	export()
	tm.WaitFor("Replace File?")
	tm.WaitFor("Art.png already exists.")
	tm.Press("esc")
	tm.WaitGone("Replace File?")
	if kept, _ := os.ReadFile(file); !bytes.Equal(kept, first) {
		t.Fatal("declining the overwrite still replaced the image")
	}
	export()
	tm.WaitFor("Replace File?")
	tm.ClickText("Replace  ")
	tm.WaitGone("Replace File?")
	tm.WaitForFunc("the new image on disk", func(*rig.Screen) bool {
		data, err := os.ReadFile(file)
		return err == nil && !bytes.Equal(data, first)
	})
	finish(t, tm)
}

func TestQAAPasteLargerThanTheCanvasSaysWhatWillBeCut(t *testing.T) {
	t.Parallel()
	tm := openCanvas(t, artNote, harness.Launch{})
	big := "```pixels\nsize: 10x8\npalette:\n  .: transparent\n  b: #004DFF\n---\n" + strings.Repeat("bbbbbbbbbb\n", 8) + "```\n"
	tm.Paste(big)
	tm.WaitFor("Sel 10×8")
	tm.WaitFor("Pasted 10×8 into a 8×6 canvas")
	tm.Press("esc")
	tm.WaitGone("Sel 10×8")
	expectFile(t, tm, artHeader+block(
		"bbbbbbbb",
		"bbbbbbbb",
		"bbbbbbbb",
		"bbbbbbbb",
		"bbbbbbbb",
		"bbbbbbbb",
	)+artFooter)
	tm.Press("ctrl+z")
	expectFile(t, tm, artNote)
	harness.Quit(t, tm)
}

func TestQAUndoWithAShapeAnchorPendingOnlyCancelsTheShape(t *testing.T) {
	t.Parallel()
	tm := openCanvas(t, artNote, harness.Launch{})
	tm.Press("space")
	dot := artHeader + block(
		"r.......",
		".rr.....",
		".rr.....",
		"....gg..",
		"....gg..",
		"........",
	) + artFooter
	expectFile(t, tm, dot)
	tm.Press("l", "down", "down", "down", "down", "down", "enter", "right", "right")
	tm.WaitFor("X 2, Y 5")
	tm.Press("ctrl+z")
	tm.WaitFor("Cancelled the shape in progress")
	tm.Press("right", "enter", "right", "right", "enter")
	expectFile(t, tm, strings.Replace(dot, "....gg..\n........", "....gg..\n...rrr..", 1))
	tm.Press("ctrl+z")
	expectFile(t, tm, dot)
	tm.Press("ctrl+z")
	expectFile(t, tm, artNote)
	harness.Quit(t, tm)
}

func TestQAWheelZoomAndScrollKeepTheReadoutOnThePixelUnderThePointer(t *testing.T) {
	t.Parallel()
	note := emptyNote(128, 128)
	tm := openCanvas(t, note, harness.Launch{})
	tm.WaitFor("128×128 px")
	tm.WaitFor("Zoom ×2")
	g := locate(t, tm)
	cx, cy := g.x0+40, g.y0+10
	tm.MouseMove(cx, cy)
	tm.WaitFor("X 20, Y 10")
	tm.Wheel(cx, cy, -1, rig.Ctrl)
	s := tm.WaitFor("Zoom ×4")
	s = tm.WaitFor("X 20, Y 10")
	if mark := strings.TrimSpace(s.Region(cx, g.viewY+2, 4, 1).Text()); mark != "20" {
		t.Fatalf("the ruler mark above the pointer reads %q after zooming in around pixel 20:\n%s", mark, s.Text())
	}
	tm.Wheel(cx, cy, 1)
	tm.WaitFor("X 20, Y 11")
	tm.WheelH(cx, cy, 1)
	tm.WaitFor("X 21, Y 11")
	tm.Click(cx, cy)
	expectFile(t, tm, painted(note, 128, [2]int{21, 11}))
	tm.Wheel(cx, cy, 1, rig.Ctrl)
	tm.WaitFor("Zoom ×2")
	tm.WaitFor("X 21, Y 11")
	tm.Type("+")
	tm.WaitFor("Zoom ×4")
	tm.WaitFor("X 21, Y 11")
	harness.Quit(t, tm)
}

func floorDivide(a, b int) int {
	q := a / b
	if a%b != 0 && (a < 0) != (b < 0) {
		q--
	}
	return q
}

func TestQAAStrokeDraggedOntoTheToolRailKeepsPaintingAndLeavesTheToolsAlone(t *testing.T) {
	t.Parallel()
	tm := openCanvas(t, artNote, harness.Launch{})
	g := locate(t, tm)
	s := tm.Screen()
	fx, fy := find(t, s, "Fill")
	ax, ay := g.cell(7, 2)
	tm.MouseDown(ax, ay, rig.MouseLeft)
	tm.SendRaw(leftDragTo(fx, fy))
	tm.MouseUp(fx, fy, rig.MouseLeft)
	canvas, err := px.Parse(strings.TrimSuffix(strings.TrimPrefix(artBlock, "```pixels\n"), "```\n"))
	if err != nil {
		t.Fatal(err)
	}
	end := px.Point{X: floorDivide(fx-g.x0, g.zoom), Y: floorDivide(2*(fy-g.y0), g.zoom)}
	canvas.DrawStroke(px.Point{X: 7, Y: 2}, end, px.Brush{Size: 1}, px.Symmetry{}, 1)
	expectFile(t, tm, artHeader+"```pixels\n"+px.Format(canvas)+"```\n"+artFooter)
	waitTool(tm, "Pencil")
	if s := tm.Screen(); strings.Contains(s.Line(35), "X ") {
		t.Fatalf("the status bar still shows a pixel while the pointer is on the rail: %q", s.Line(35))
	}
	tm.Press("ctrl+z")
	expectFile(t, tm, artNote)
	harness.Quit(t, tm)
}
