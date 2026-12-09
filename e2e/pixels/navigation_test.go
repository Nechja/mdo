package pixels

import (
	"strconv"
	"strings"
	"testing"
	"time"

	"mdoffice/e2e/harness"
	"mdoffice/e2e/rig"
)

func emptyNote(w, h int) string {
	row := strings.Repeat(".", w) + "\n"
	return "```pixels\nsize: " + strconv.Itoa(w) + "x" + strconv.Itoa(h) +
		"\npalette:\n  .: transparent\n  r: #E40303 red\n  g: #008026 green\n---\n" + strings.Repeat(row, h) + "```\n"
}

func painted(note string, w int, points ...[2]int) string {
	head, rows, _ := strings.Cut(note, "---\n")
	lines := strings.Split(rows, "\n")
	for _, p := range points {
		row := []byte(lines[p[1]])
		row[p[0]] = 'r'
		lines[p[1]] = string(row)
	}
	return head + "---\n" + strings.Join(lines, "\n")
}

func within(t *testing.T, limit time.Duration, what string, step func()) {
	t.Helper()
	began := time.Now()
	step()
	if took := time.Since(began); took > limit {
		t.Fatalf("%s took %v, the limit is %v", what, took, limit)
	} else {
		t.Logf("%s: %v", what, took.Round(time.Millisecond))
	}
}

func TestHoverHighlightsThePixelUnderThePointer(t *testing.T) {
	t.Parallel()
	tm := openCanvas(t, artNote, harness.Launch{})
	g := locate(t, tm)
	th := builtinTheme("rainbow-dark")
	unhover(tm, g)
	expectClear(t, tm, g, th, 3, 2)
	cx, cy := g.cell(3, 2)
	tm.MouseMove(cx, cy)
	tm.WaitFor("X 3, Y 2")
	px, py := g.probe(3, 2)
	s := tm.WaitForFunc("a highlighted pixel", func(s *rig.Screen) bool { return !isChecker(th, s.Cell(px, py).Bg) })
	if got := s.Cell(px, py).Bg; got.R <= got.G || got.R <= got.B {
		t.Fatalf("the hover shows %s, want a hint of the primary colour %s", got, red)
	}
	tm.SnapshotPNG("hover")
	park(tm, g)
	tm.WaitGone("X 3, Y 2")
	expectClear(t, tm, g, th, 3, 2)
	if s := tm.Screen(); s.Contains("Art.md ●") {
		t.Fatalf("hovering changed the document:\n%s", s.Text())
	}
	harness.Quit(t, tm)
}

func TestZoomByKeysButtonsStatusAndWheelAroundThePointer(t *testing.T) {
	t.Parallel()
	tm := openCanvas(t, artNote, harness.Launch{})
	tm.WaitFor("Zoom ×8")
	tm.Type("-")
	tm.WaitFor("Zoom ×6")
	tm.Type("+")
	tm.WaitFor("Zoom ×8")
	tm.Type("=")
	tm.WaitFor("Zoom ×10")
	tm.Type("0")
	tm.WaitFor("Zoom ×8")
	s := tm.Screen()
	x, y := find(t, s, "Fit")
	tm.Click(x-4, y)
	tm.WaitFor("Zoom ×10")
	tm.Click(x-14, y)
	tm.Click(x-14, y)
	tm.WaitFor("Zoom ×6")
	tm.Click(x, y)
	tm.WaitFor("Zoom ×8")
	tm.Type("--")
	tm.WaitFor("Zoom ×4")
	tm.ClickText("Zoom ×4")
	tm.WaitFor("Zoom ×8")

	g := locate(t, tm)
	cx, cy := g.cell(6, 4)
	tm.MouseMove(cx, cy)
	tm.WaitFor("X 6, Y 4")
	tm.Wheel(cx, cy, -1, rig.Ctrl)
	tm.WaitFor("Zoom ×10")
	tm.WaitFor("X 6, Y 4")
	tm.Wheel(cx, cy, 3, rig.Ctrl)
	tm.WaitFor("Zoom ×4")
	tm.WaitGone("X 6, Y 4")
	for i := 0; i < 4; i++ {
		tm.Type("-")
	}
	s = tm.WaitFor("Zoom ×1")
	if !s.Contains("Top pixel ▀") {
		t.Fatalf("zoom 1 does not show which half the pointer paints:\n%s", s.Text())
	}
	tm.Type("+")
	tm.WaitGone("Top pixel ▀")
	harness.Quit(t, tm)
}

func TestALargeCanvasScrollsPansAndStaysInstant(t *testing.T) {
	t.Parallel()
	note := emptyNote(128, 128)
	tm := openCanvas(t, note, harness.Launch{})
	tm.WaitFor("128×128 px")
	s := tm.WaitFor("Zoom ×2")
	g := locate(t, tm)
	top := func(s *rig.Screen) string { return s.Line(g.viewY + 2) }
	atTop := func(s *rig.Screen) bool { return strings.HasSuffix(s.Line(g.y0), "e   0") }
	if !strings.Contains(top(s), " 0   2   4 ") {
		t.Fatalf("the ruler does not start at 0: %q", top(s))
	}
	tm.SnapshotPNG("large")
	cx, cy := g.x0+20, g.y0+6
	tm.Wheel(cx, cy, 5)
	tm.WaitForFunc("the canvas to scroll down", func(s *rig.Screen) bool { return !atTop(s) })
	tm.Wheel(cx, cy, -40)
	tm.WaitForFunc("the canvas to scroll back", atTop)
	tm.WheelH(cx, cy, 6)
	tm.WaitForFunc("the canvas to scroll right", func(s *rig.Screen) bool { return !strings.Contains(top(s), " 0   2 ") })
	tm.WheelH(cx, cy, -40)
	tm.WaitForFunc("the canvas to scroll left", func(s *rig.Screen) bool { return strings.Contains(top(s), " 0   2 ") })
	tm.Wheel(cx, cy, 6, rig.Shift)
	tm.WaitForFunc("shift and the wheel to scroll sideways", func(s *rig.Screen) bool { return !strings.Contains(top(s), " 0   2 ") })
	tm.Wheel(cx, cy, -40, rig.Shift)
	tm.WaitForFunc("the canvas to scroll left", func(s *rig.Screen) bool { return strings.Contains(top(s), " 0   2 ") })

	tm.Press("h")
	waitTool(tm, "Pan")
	tm.Drag(g.x0+60, g.y0+10, g.x0+20, g.y0+4)
	tm.WaitForFunc("the pan tool to drag the canvas", func(s *rig.Screen) bool { return !strings.Contains(top(s), " 0   2 ") })
	for i := 0; i < 24; i++ {
		tm.Press("left", "up")
	}
	tm.WaitForFunc("the arrows to pan back", func(s *rig.Screen) bool {
		return strings.Contains(top(s), " 0   2 ") && atTop(s)
	})
	tm.Press("p")
	tm.DragButton(rig.MouseMiddle, g.x0+60, g.y0+10, g.x0+20, g.y0+10)
	tm.WaitForFunc("a middle drag to pan", func(s *rig.Screen) bool { return !strings.Contains(top(s), " 0   2 ") })
	if s := tm.Screen(); s.Contains("Art.md ●") {
		t.Fatalf("panning changed the document:\n%s", s.Text())
	}
	tm.Type("0")
	tm.WaitFor("Zoom ×1")
	tm.Type("+")
	tm.WaitFor("Zoom ×2")
	tm.Press("h")
	for i := 0; i < 40; i++ {
		tm.Press("left", "up")
	}
	tm.WaitForFunc("the canvas back at its corner", func(s *rig.Screen) bool {
		return strings.Contains(top(s), " 0   2 ") && atTop(s)
	})
	tm.Press("p")
	waitTool(tm, "Pencil")

	g = locate(t, tm)
	within(t, 3*time.Second, "a stroke across a 128×128 canvas", func() {
		dragPixels(tm, g, rig.MouseLeft, 0, 0, 30, 0)
		tm.WaitFor("Art.md ●")
	})
	var points [][2]int
	for x := 0; x <= 30; x++ {
		points = append(points, [2]int{x, 0})
	}
	want := painted(note, 128, points...)
	expectFile(t, tm, want)
	tm.Press("f")
	within(t, 3*time.Second, "filling a 128×128 canvas", func() {
		clickPixel(tm, g, 5, 5)
		tm.WaitFor("Art.md ●")
	})
	within(t, 3*time.Second, "undoing the fill", func() {
		tm.Press("ctrl+z")
		expectFile(t, tm, want)
	})

	tm.Press("p", "up", "up", "up", "up", "up", "up", "up", "up")
	for i := 0; i < 40; i++ {
		tm.Press("shift+right")
	}
	tm.WaitFor("X 127, Y 0")
	tm.WaitForFunc("the cursor to pull the canvas along", func(s *rig.Screen) bool { return strings.Contains(top(s), "127") })
	tm.Press("space")
	expectFile(t, tm, painted(want, 128, [2]int{127, 0}))
	harness.Quit(t, tm)
}

func TestDrawingPastTheEdgesIsClamped(t *testing.T) {
	t.Parallel()
	tm := openCanvas(t, artNote, harness.Launch{})
	g := locate(t, tm)
	ax, ay := g.cell(6, 5)
	tm.DragButton(rig.MouseLeft, ax, ay, 119, ay+3)
	expectFile(t, tm, artHeader+block(
		"........",
		".rr.....",
		".rr.....",
		"....gg..",
		"....gg..",
		"......rr",
	)+artFooter)
	tm.Press("r")
	bx, by := g.cell(1, 4)
	tm.DragButton(rig.MouseLeft, bx, by, g.x0-3, by+6)
	expectFile(t, tm, artHeader+block(
		"........",
		".rr.....",
		".rr.....",
		"....gg..",
		"rr..gg..",
		"rr....rr",
	)+artFooter)
	tm.Press("p", "left", "left", "left", "left", "left", "left", "left", "left", "left", "up", "up", "up", "up", "up", "up", "up", "up")
	tm.WaitFor("X 0, Y 0")
	tm.Press("space")
	expectFile(t, tm, artHeader+block(
		"r.......",
		".rr.....",
		".rr.....",
		"....gg..",
		"rr..gg..",
		"rr....rr",
	)+artFooter)
	harness.Quit(t, tm)
}

func TestHalfPixelRuleAtZoomOne(t *testing.T) {
	t.Parallel()
	note := emptyNote(9, 5)
	tm := openCanvas(t, note, harness.Launch{})
	tm.WaitFor("9×5 px")
	tm.ClickText("Zoom ×")
	for !tm.Screen().Contains("Zoom ×1 ") && !strings.HasSuffix(strings.TrimRight(tm.Screen().Line(35), " "), "Zoom ×1") {
		before := tm.Screen().Line(35)
		tm.Type("-")
		tm.WaitForFunc("the zoom to change", func(s *rig.Screen) bool { return s.Line(35) != before })
	}
	tm.WaitFor("Top pixel ▀")
	g := locate(t, tm)
	tm.SnapshotPNG("zoom-one")
	tm.Click(g.x0+2, g.y0)
	want := painted(note, 9, [2]int{2, 0})
	expectFile(t, tm, want)
	park(tm, g)
	tm.WaitForFunc("the upper half pixel in red", func(s *rig.Screen) bool {
		cell := s.Cell(g.x0+2, g.y0)
		return cell.Content == "▀" && cell.Fg == red
	})
	tm.Press("tab")
	tm.WaitFor("Bottom pixel ▄")
	tm.Click(g.x0+4, g.y0+1)
	want = painted(want, 9, [2]int{4, 3})
	expectFile(t, tm, want)
	tm.Click(g.x0+6, g.y0+1, rig.Alt)
	want = painted(want, 9, [2]int{6, 2})
	expectFile(t, tm, want)
	tm.ClickText("Bottom pixel ▄")
	tm.WaitFor("Top pixel ▀")
	tm.Click(g.x0+8, g.y0+2)
	want = painted(want, 9, [2]int{8, 4})
	expectFile(t, tm, want)
	tm.Press("tab")
	tm.WaitFor("Bottom pixel ▄")
	tm.Click(g.x0, g.y0+2)
	expectFile(t, tm, painted(want, 9, [2]int{0, 4}))
	harness.Quit(t, tm)
}
