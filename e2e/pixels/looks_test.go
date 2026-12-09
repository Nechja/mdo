package pixels

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"mdoffice/e2e/harness"
	"mdoffice/e2e/rig"
)

const lightConfig = "theme = \"rainbow-light\"\n[ui]\n"

func locateByColour(t testing.TB, tm *rig.Term, zoom int) geometry {
	t.Helper()
	g := geometry{zoom: zoom, x0: -1}
	s := tm.WaitForFunc("the red square", func(s *rig.Screen) bool {
		cols, rows := s.Size()
		for y := 2; y < rows-2; y++ {
			for x := 0; x < cols; x++ {
				if s.Cell(x, y).Bg == red && s.Cell(x, y).Content == " " {
					g.x0, g.y0 = x-zoom, y-zoom/2
					return true
				}
			}
		}
		return false
	})
	_, g.viewY, _ = s.Find("Fit")
	return g
}

func TestTinyTerminalCollapsesTheRailAndSurvivesResizing(t *testing.T) {
	t.Parallel()
	tm := openCanvas(t, artNote, harness.Launch{Cols: 60, Rows: 16})
	s := tm.WaitFor("Zoom ×2")
	if s.Contains("Eraser") || s.Contains("Preview") {
		t.Fatalf("the rail did not collapse at 60x16:\n%s", s.Text())
	}
	tm.SnapshotPNG("tiny")
	g := locateByColour(t, tm, 2)
	x, y := find(t, s, "▧")
	tm.Click(x, y)
	waitTool(tm, "Fill")
	tm.Click(g.x0+1, g.y0)
	filled := artHeader + block(
		"rrrrrrrr",
		"rrrrrrrr",
		"rrrrrrrr",
		"rrrrggrr",
		"rrrrggrr",
		"rrrrrrrr",
	) + artFooter
	expectFile(t, tm, filled)
	tm.Press("ctrl+z")
	expectFile(t, tm, artNote)
	tm.Press("p", "space")
	withDot := artHeader + block(
		"r.......",
		".rr.....",
		".rr.....",
		"....gg..",
		"....gg..",
		"........",
	) + artFooter
	expectFile(t, tm, withDot)
	lx, ly := find(t, tm.Screen(), "‹")
	_ = ly

	tm.MouseDown(g.x0+8, g.y0+2, rig.MouseLeft)
	tm.WaitFor("X 4, Y 2")
	tm.MouseMove(g.x0+10, g.y0+2)
	tm.WaitFor("X 5, Y 2")
	tm.Resize(120, 36)
	s = tm.WaitFor("Eraser     e")
	if !s.Contains("Preview") || !s.Contains("‹ Write") {
		t.Fatalf("the rail did not come back at 120x36:\n%s", s.Text())
	}
	wide := locate(t, tm)
	expectPixel(t, tm, wide, 4, 2, red)
	tm.Press("esc")
	expectClear(t, tm, wide, builtinTheme("rainbow-dark"), 4, 2)
	tm.MouseUp(60, 20, rig.MouseLeft)
	tm.Press("l")
	waitTool(tm, "Line")
	if s := tm.Screen(); s.Contains("Art.md ●") {
		t.Fatalf("a drag cancelled across a resize still changed the drawing:\n%s", s.Text())
	}
	expectFile(t, tm, withDot)

	tm.Resize(60, 16)
	tm.WaitGone("Eraser     e")
	tm.Resize(30, 8)
	tm.Resize(60, 16)
	s = tm.WaitFor("Zoom ×")
	tm.Click(lx, find2(t, s, "‹"))
	tm.WaitFor("```pixels")
	harness.Quit(t, tm)
}

func find2(t testing.TB, s *rig.Screen, text string) int {
	t.Helper()
	_, y := find(t, s, text)
	return y
}

func TestLightThemeAndSwitchingThemesWhileOpen(t *testing.T) {
	t.Parallel()
	tm := openArt(t, artNote, harness.Launch{Config: lightConfig})
	light := builtinTheme("rainbow-light")
	s := tm.WaitFor("Rainbow Light")
	hx, hy := find(t, s, "#E40303")
	if got := s.Cell(hx, hy).Bg; got != red {
		t.Fatalf("the swatch in the light theme is %s", got)
	}
	tm.SnapshotPNG("write-light")
	tm.Press("alt+u")
	tm.WaitFor("8×6 px")
	g := locate(t, tm)
	unhover(tm, g)
	expectPixel(t, tm, g, 1, 1, red)
	expectPixel(t, tm, g, 4, 3, green)
	expectClear(t, tm, g, light, 6, 0)
	tm.Press("s")
	dragPixels(tm, g, rig.MouseLeft, 1, 1, 5, 4)
	tm.WaitFor("Sel 5×4")
	park(tm, g)
	tm.SnapshotPNG("canvas-light")
	tm.Press("esc", "p")

	runFromPalette(tm, "Color Theme")
	tm.WaitFor("Pick a theme")
	tm.Type("trans dark")
	tm.Press("enter")
	tm.WaitGone("Pick a theme")
	tm.WaitFor("Trans Dark")
	dark := builtinTheme("trans-dark")
	expectPixel(t, tm, g, 1, 1, red)
	expectClear(t, tm, g, dark, 6, 0)
	if lightTile, _ := checker(light); isChecker(dark, lightTile) {
		t.Fatalf("the two themes share a checkerboard, the test proves nothing")
	}
	tm.SnapshotPNG("canvas-trans-dark")
	clickPixel(tm, g, 6, 0)
	park(tm, g)
	expectPixel(t, tm, g, 6, 0, red)
	finish(t, tm)
}

func TestASCIIIconsKeepTheCanvasPlain(t *testing.T) {
	t.Parallel()
	tm := openCanvas(t, artNote, harness.Launch{Env: []string{"MDO_ICONS=ascii"}})
	s := tm.WaitFor("Zoom x8")
	for _, want := range []string{"< Write", "Pencil     p", "8x6 px", "(.) [r]"} {
		if !s.Contains(want) {
			t.Fatalf("%q is missing with ascii icons:\n%s", want, s.Text())
		}
	}
	g := locate(t, tm)
	check := func(s *rig.Screen) {
		t.Helper()
		cols, rows := s.Size()
		for y := g.viewY; y < rows; y++ {
			for x := g.viewX; x < cols; x++ {
				content := s.Cell(x, y).Content
				for _, r := range content {
					if r > 127 && !strings.ContainsRune("▀▄", r) && (r < 0x2500 || r > 0x257F) {
						t.Fatalf("cell (%d,%d) shows %q with ascii icons:\n%s", x, y, content, s.Text())
					}
				}
			}
		}
	}
	check(s)
	tm.SnapshotPNG("ascii")
	tm.Press("s")
	dragPixels(tm, g, rig.MouseLeft, 1, 1, 2, 2)
	check(tm.WaitFor("Sel 2x2"))
	tm.Press("ctrl+c")
	tm.WaitFor("Copied 2x2")
	tm.Press("esc")
	tm.Type("-----")
	check(tm.WaitFor("Top pixel "))
	tm.Press("S")
	check(tm.WaitFor("Resize Canvas"))
	tm.Press("esc")
	tm.Press("N")
	check(tm.WaitFor("Add Colour"))
	tm.Press("esc")
	tm.Press("esc")
	check(tm.WaitFor("8x6 - 3 colours - Alt+U to paint"))
	harness.Quit(t, tm)
}

func TestTheCanvasMenuListsEveryAction(t *testing.T) {
	t.Parallel()
	tm := openCanvas(t, artNote, harness.Launch{})
	clickMenu(t, tm, "Pixels")
	s := tm.WaitFor("Export PNG…")
	for _, item := range []string{"Undo", "Redo", "Tool", "Selection", "Canvas", "Palette", "Options", "Import PNG…", "Back to Write"} {
		if !s.Contains(item) {
			t.Fatalf("the Pixels menu lacks %q:\n%s", item, s.Text())
		}
	}
	tm.SnapshotPNG("menu")
	groups := map[string][]string{
		"Tool":      {"Pencil", "Eraser", "Line", "Rectangle", "Ellipse", "Fill", "Picker", "Select", "Pan"},
		"Selection": {"Select All", "Deselect", "Copy", "Cut", "Paste", "Delete Selection", "Flip Horizontal", "Flip Vertical", "Rotate 90° Right", "Rotate 90° Left", "Crop to Selection", "Transparent Paste"},
		"Canvas":    {"Resize Canvas…", "Crop to Content", "Scale 2×", "Scale ½", "Shift Left", "Shift Right", "Shift Up", "Shift Down", "Clear Canvas"},
		"Palette":   {"Add Colour…", "Edit Colour…", "Replace Colour…", "Remove Unused Colours", "Swap Primary and Secondary", "Palette from Flag…"},
		"Options":   {"Zoom In", "Zoom Out", "Zoom to Fit", "Pixel Grid", "Cycle Mirror Mode", "Smaller Brush", "Larger Brush", "Round Brush", "Filled Shapes", "Global Fill", "Pen Down"},
	}
	for _, group := range []string{"Tool", "Selection", "Canvas", "Palette", "Options"} {
		clickBelow(t, tm, group)
		s := tm.WaitFor(groups[group][len(groups[group])-1])
		for _, item := range groups[group] {
			if !s.Contains(item) {
				t.Fatalf("the %s menu lacks %q:\n%s", group, item, s.Text())
			}
		}
	}
	clickBelow(t, tm, "Filled Shapes")
	tm.WaitGone("Export PNG…")
	clickMenu(t, tm, "Pixels")
	tm.WaitFor("Export PNG…")
	clickBelow(t, tm, "Tool")
	clickBelow(t, tm, "Ellipse")
	waitTool(tm, "Ellipse")
	tm.WaitFor("Filled")

	for _, title := range []string{"Pixels: Tool: Line", "Pixels: Flip Horizontal", "Pixels: Global Fill", "Pixels: Edit Drawing", "Pixels: Insert Drawing…", "Pixels: Export PNG…"} {
		tm.Press("f1")
		tm.WaitFor("Type a command")
		tm.Type(title)
		tm.WaitFor(title)
		tm.Press("esc")
		tm.WaitGone("─ Command Palette ─")
	}
	runFromPalette(tm, "Pixels: Flip Horizontal")
	expectFile(t, tm, artHeader+block(
		"........",
		".....rr.",
		".....rr.",
		"..gg....",
		"..gg....",
		"........",
	)+artFooter)
	harness.Quit(t, tm)
}

func TestADrawingInAHugeDocumentStaysInstant(t *testing.T) {
	t.Parallel()
	var b strings.Builder
	for i := 1; i <= 50000; i++ {
		fmt.Fprintf(&b, "Line %05d of the **large** document, with *some* markdown.\n", i)
	}
	prose := b.String()
	doc := prose + "\n" + artBlock + "\nThe end.\n"
	tm := openHuge(t, doc)
	tm.Press("ctrl+end")
	tm.WaitFor("The end.")
	tm.WaitFor("8×6 · 3 colours · Alt+U to paint")
	within(t, 3*time.Second, "opening the canvas at the end of 50,000 lines", func() {
		tm.Press("alt+u")
		tm.WaitFor("8×6 px")
	})
	g := locate(t, tm)
	within(t, 3*time.Second, "a stroke written through to line 50,010", func() {
		dragPixels(tm, g, rig.MouseLeft, 0, 0, 7, 0)
		tm.WaitFor("Art.md ●")
	})
	want := prose + "\n" + block(
		"rrrrrrrr",
		".rr.....",
		".rr.....",
		"....gg..",
		"....gg..",
		"........",
	) + "\nThe end.\n"
	within(t, 3*time.Second, "saving", func() { expectFile(t, tm, want) })
	within(t, 3*time.Second, "undo", func() {
		tm.Press("ctrl+z")
		expectFile(t, tm, doc)
	})
	tm.Press("esc")
	tm.WaitFor("Ln 50002, Col 1")
	harness.Quit(t, tm)
}

func openHuge(t testing.TB, doc string) *rig.Term {
	t.Helper()
	dir := vaultWith(t, map[string]string{"Art.md": doc})
	tm := start(t, harness.Launch{Dir: dir, Args: []string{"Art.md"}})
	tm.WaitFor("Line 00001")
	return tm
}

func clickBelow(t testing.TB, tm *rig.Term, text string) {
	t.Helper()
	want := []rune(text)
	cx, cy := -1, -1
	tm.WaitForFunc("the menu item "+text, func(s *rig.Screen) bool {
		_, rows := s.Size()
		for y := 1; y < rows; y++ {
			line := []rune(s.Line(y))
			for x := 4; x+len(want) <= len(line); x++ {
				if string(line[x:x+len(want)]) != text {
					continue
				}
				for back := 2; back <= 4; back++ {
					if line[x-back] == '│' && strings.TrimLeft(string(line[x-back+1:x]), " ✓●•*") == "" {
						cx, cy = x+1, y
						return true
					}
				}
			}
		}
		return false
	})
	tm.Click(cx, cy)
}
