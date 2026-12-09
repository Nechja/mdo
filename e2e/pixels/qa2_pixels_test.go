package pixels

import (
	"bytes"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"mdoffice/e2e/harness"
	"mdoffice/e2e/rig"
	px "mdoffice/internal/core/pixels"
	"mdoffice/internal/core/theme"
)

const highContrastConfig = "theme = \"high-contrast\"\n[ui]\n"

func cellContrast(c rig.Cell) float64 {
	return theme.Contrast(theme.RGB(c.Fg.R, c.Fg.G, c.Fg.B), theme.RGB(c.Bg.R, c.Bg.G, c.Bg.B))
}

func savedCanvas(t testing.TB, tm *rig.Term) *px.Canvas {
	t.Helper()
	tm.WaitFor("Art.md ●")
	tm.Press("ctrl+s")
	tm.WaitFor("Art.md ×")
	lines := strings.Split(harness.ReadFile(t, artPath(tm)), "\n")
	blocks := px.FindBlocks(lines)
	if len(blocks) != 1 {
		t.Fatalf("want one drawing on disk, found %d", len(blocks))
	}
	c, err := px.ParseLines(blocks[0].Body(lines))
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func rowsOf(c *px.Canvas) []string {
	rows := make([]string, c.Height())
	for y := range rows {
		var b strings.Builder
		for x := 0; x < c.Width(); x++ {
			entry, _ := c.Entry(c.At(x, y))
			b.WriteRune(entry.Key)
		}
		rows[y] = b.String()
	}
	return rows
}

func TestQA2HighContrastSwatchKeysKeepTheSevenToOnePromise(t *testing.T) {
	t.Parallel()
	note := "```pixels\nsize: 4x2\npalette:\n  .: transparent\n  p: #FF80FF\n  q: #9FC0FF\n  w: #FFA040\n---\npqw.\n....\n```\n"
	tm := openArt(t, note, harness.Launch{Config: highContrastConfig})
	s := tm.WaitFor("#9FC0FF")
	for _, hex := range []string{"#FF80FF", "#9FC0FF", "#FFA040"} {
		x, y := find(t, s, hex)
		if ratio := cellContrast(s.Cell(x+1, y)); ratio < 7 {
			t.Errorf("the %s swatch in Write is %.2f:1 in High Contrast, want 7:1", hex, ratio)
		}
	}
	tm.Press("alt+u")
	tm.WaitFor("Zoom ")
	s = tm.WaitFor("[p]")
	_, strip := find(t, s, "[p]")
	lx, _ := find(t, s, "Left")
	surface := s.Cell(lx, strip).Bg
	cols, _ := s.Size()
	for _, key := range []string{"p", "q", "w"} {
		found := false
		for x := 0; x < cols; x++ {
			cell := s.Cell(x, strip)
			if cell.Content != key || cell.Bg == surface {
				continue
			}
			found = true
			if ratio := cellContrast(cell); ratio < 7 {
				t.Errorf("the %s key on its swatch is %.2f:1 (fg %s on %s), want 7:1", key, ratio, cell.Fg, cell.Bg)
			}
		}
		if !found {
			t.Fatalf("no %s swatch on the palette strip:\n%s", key, s.Text())
		}
	}
	harness.Quit(t, tm)
}

func TestQA2MirrorPaintsExactlySymmetricOnOddAndEvenCanvases(t *testing.T) {
	t.Parallel()
	for _, size := range [][2]int{{7, 5}, {8, 6}} {
		tm := openCanvas(t, emptyNote(size[0], size[1]), harness.Launch{})
		tm.Press("m", "m", "m")
		tm.WaitFor("Mirror four ways")
		tm.Press("right", "space")
		tm.Press("]", "down", "down", "space", "[")
		tm.Press(".", "r", "space", "right", "down")
		tm.WaitFor("X 2, Y 3")
		tm.Press("space", "l", "down", "space", "left")
		tm.WaitFor("X 1, Y 4")
		tm.Press("space")
		c := savedCanvas(t, tm)
		w, h := c.Width(), c.Height()
		rows := rowsOf(c)
		painted, empty := 0, 0
		for y := 0; y < h; y++ {
			for x := 0; x < w; x++ {
				if c.At(x, y) != c.At(w-1-x, y) || c.At(x, y) != c.At(x, h-1-y) {
					t.Fatalf("%dx%d is not symmetric at %d,%d:\n%s", w, h, x, y, strings.Join(rows, "\n"))
				}
				if c.IsTransparent(c.At(x, y)) {
					empty++
				} else {
					painted++
				}
			}
		}
		if painted == 0 || empty == 0 {
			t.Fatalf("%dx%d proves nothing:\n%s", w, h, strings.Join(rows, "\n"))
		}
		harness.Quit(t, tm)
	}
}

func TestQA2RotatingASelectionAtTheEdgeKeepsEveryPixelOnTheCanvas(t *testing.T) {
	t.Parallel()
	note := artHeader + block("rgb.....", "g.......", "........", "........", "........", "........") + artFooter
	tm := openCanvas(t, note, harness.Launch{})
	tm.Press("s", "space", "right", "right", "right", "down", "space")
	tm.WaitFor("Sel 4×2")
	tm.Press("R")
	tm.WaitFor("Sel 2×4")
	tm.Press("L")
	tm.WaitFor("Sel 4×2")
	tm.WaitFor("X 3, Y 1")
	tm.Press("R", "esc")
	tm.WaitGone("Sel ")
	expectFile(t, tm, artHeader+block(".gr.....", "..g.....", "..b.....", "........", "........", "........")+artFooter)
	tm.Press("ctrl+z")
	expectFile(t, tm, note)
	harness.Quit(t, tm)
}

func TestQA2AScrolledPaletteKeepsTheColourNameClearOfTheArrows(t *testing.T) {
	t.Parallel()
	var b strings.Builder
	b.WriteString("```pixels\nsize: 4x2\npalette:\n  .: transparent\n")
	pool := "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789@%&*+=?!$^/|<>;,_¡¢£¤¥¦§"
	for i, key := range pool {
		fmt.Fprintf(&b, "  %c: #%02X%02X%02X\n", key, (i*3)%256, 255-(i*3)%256, (i*37)%256)
	}
	b.WriteString("---\n....\n....\n```\n")
	note := b.String()
	tm := openCanvas(t, note, harness.Launch{})
	for i := 0; i < 30; i++ {
		tm.Press(".")
	}
	s := tm.WaitFor("[E]")
	_, y := find(t, s, "[E]")
	line := []rune(s.Line(y))
	arrow := strings.IndexRune(string(line), '‹')
	if arrow < 0 {
		t.Fatalf("the strip scrolled without a left arrow: %q", string(line))
	}
	arrow = len([]rune(string(line)[:arrow]))
	if !strings.Contains(string(line[:arrow]), "Left      E #") || line[arrow-1] != ' ' {
		t.Fatalf("the colour name runs into the scroll arrow: %q", string(line))
	}
	harness.Quit(t, tm)

	tm = openCanvas(t, note, harness.Launch{Cols: 60, Rows: 16})
	s = tm.WaitFor("[a]")
	_, y = find(t, s, "[a]")
	for i := 0; i < 30; i++ {
		tm.Press(".")
	}
	tm.WaitForFunc("the compact strip to show where it scrolled", func(s *rig.Screen) bool {
		line := s.Line(y)
		return strings.HasPrefix(line, " ‹ ") && strings.Contains(line, "[E]")
	})
	harness.Quit(t, tm)
}

func TestQA2ThePNGImportMakesTheSizeItOffers(t *testing.T) {
	t.Parallel()
	dir := vaultWith(t, map[string]string{"Art.md": artNote})
	img := image.NewNRGBA(image.Rect(0, 0, 2000, 300))
	for y := 0; y < 300; y++ {
		for x := 0; x < 2000; x++ {
			img.SetNRGBA(x, y, color.NRGBA{uint8(x / 8), 0x40, 0x80, 0xFF})
		}
	}
	var data bytes.Buffer
	if err := png.Encode(&data, img); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "wide.png"), data.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}
	tm := start(t, harness.Launch{Dir: dir, Args: []string{"Art.md"}})
	tm.WaitFor("```pixels")
	tm.Press("alt+u")
	tm.WaitFor("Zoom ")
	tm.Press("I")
	tm.WaitFor("Path of a PNG")
	tm.Type("wide.png")
	tm.Press("enter")
	tm.WaitFor("The image is 2000×300")
	tm.WaitFor("256x38")
	tm.Press("enter")
	tm.WaitFor("The most colours")
	tm.Press("enter")
	tm.WaitFor("Imported wide.png as 256×38")
	tm.WaitFor("256×38 px")
	finish(t, tm)
}

func TestQA2AFlagSearchThatMatchesNothingShowsTheDrawingAsItIs(t *testing.T) {
	t.Parallel()
	tm := openCanvas(t, artNote, harness.Launch{})
	g := locate(t, tm)
	park(tm, g)
	tm.Press("P")
	tm.WaitFor("Palette from Flag")
	tm.Type("Trans")
	want := artCanvas(t)
	want.RemapPalette(px.FlagPalettes()[2].Colours)
	entry, _ := want.Entry(want.At(1, 1))
	expectPixel(t, tm, g, 1, 1, pixelColor(entry.Colour))
	tm.Type("zzz")
	expectPixel(t, tm, g, 1, 1, red)
	expectPixel(t, tm, g, 4, 3, green)
	tm.Press("backspace", "backspace", "backspace")
	expectPixel(t, tm, g, 1, 1, pixelColor(entry.Colour))
	tm.Press("esc")
	tm.WaitGone("Palette from Flag")
	expectPixel(t, tm, g, 1, 1, red)
	if s := tm.Screen(); s.Contains("Art.md ●") {
		t.Fatalf("cancelling the flag palette changed the document:\n%s", s.Text())
	}
	harness.Quit(t, tm)
}

func TestQA2ChangingColourWithThePenDownKeepsThePenDown(t *testing.T) {
	t.Parallel()
	tm := openCanvas(t, emptyNote(6, 3), harness.Launch{})
	tm.Press("d", "right")
	tm.WaitFor("pen down")
	tm.Press(".")
	tm.WaitFor("g green")
	tm.Press("right", ",", "right", "d")
	tm.WaitGone("pen down")
	tm.Press("right", "space")
	expectFile(t, tm, strings.Replace(emptyNote(6, 3), "---\n......", "---\nrrgrr.", 1))
	tm.Press("ctrl+z", "ctrl+z")
	expectFile(t, tm, emptyNote(6, 3))
	harness.Quit(t, tm)
}

func TestQA2TheLightCheckerboardStandsApartFromTheWorkspace(t *testing.T) {
	t.Parallel()
	th := builtinTheme("rainbow-light")
	tm := openCanvas(t, emptyNote(4, 4), harness.Launch{Config: lightConfig})
	g := locate(t, tm)
	park(tm, g)
	s := tm.WaitStable(quiet)
	workspace := rigColor(th.Style(theme.AppBG).BG)
	if got := s.Cell(g.x0+4*g.zoom+1, g.y0+1).Bg; !got.Near(workspace, 2) {
		t.Fatalf("the cell right of the canvas is %s, not the workspace %s", got, workspace)
	}
	light, dark := checker(th)
	for _, tone := range []rig.Color{light, dark} {
		ratio := theme.Contrast(theme.RGB(tone.R, tone.G, tone.B), theme.RGB(workspace.R, workspace.G, workspace.B))
		if ratio < 1.15 {
			t.Fatalf("a checker tone %s is %.2f:1 against the workspace %s, so the canvas edge vanishes", tone, ratio, workspace)
		}
	}
	for x := 0; x < 4; x++ {
		cx, cy := g.probe(x, 2)
		if got := s.Cell(cx, cy).Bg; !isChecker(th, got) {
			t.Fatalf("pixel %d,2 shows %s, not a checker tone", x, got)
		}
	}
	harness.Quit(t, tm)
}

func TestQA2MarchingAntsStandStillUnderReducedMotion(t *testing.T) {
	t.Parallel()
	tm := openCanvas(t, artNote, harness.Launch{})
	g := locate(t, tm)
	tm.Press("ctrl+a")
	tm.WaitFor("Sel 8×6")
	park(tm, g)
	tm.WaitStable(500*time.Millisecond, 5*time.Second)
	harness.Quit(t, tm)
}

func TestQA2ScaleTellsTheNewSizeAndWhyItStops(t *testing.T) {
	t.Parallel()
	tm := openCanvas(t, emptyNote(7, 5), harness.Launch{})
	tm.Press("space", "A")
	tm.WaitFor("Scaled to 4×3")
	tm.WaitFor("4×3 px")
	for _, size := range []string{"8×6", "16×12", "32×24", "64×48", "128×96", "256×192"} {
		tm.Press("D")
		tm.WaitFor("Scaled to " + size)
	}
	tm.Press("D")
	tm.WaitFor("Scale 2× would make 512×384, and drawings stop")
	tm.WaitFor("at 256 pixels a side")
	tm.WaitFor("256×192 px")
	tm.Press("ctrl+z")
	tm.WaitFor("128×96 px")
	finish(t, tm)
}

func TestQA2ResizeKeepsThePictureAtEachOfTheNineAnchorsWithOneUndo(t *testing.T) {
	t.Parallel()
	note := emptyNote(5, 3)
	tm := openCanvas(t, painted(note, 5, [2]int{0, 0}, [2]int{2, 1}), harness.Launch{})
	before := savedCanvasNow(t, tm)
	for anchor := 0; anchor < 9; anchor++ {
		for _, side := range []int{7, 3} {
			tm.Press("S")
			tm.WaitFor("Resize Canvas")
			tm.Press("ctrl+a")
			tm.Type(fmt.Sprint(side))
			tm.Press("tab", "ctrl+a")
			tm.Type(fmt.Sprint(side))
			tm.Press("tab")
			for i := 0; i < anchor%3; i++ {
				tm.Press("right")
			}
			for i := 0; i < anchor/3; i++ {
				tm.Press("down")
			}
			tm.WaitFor(anchorWords[anchor])
			tm.Press("enter")
			tm.WaitFor(fmt.Sprintf("%d×%d px", side, side))
			got := savedCanvas(t, tm)
			dx := [3]int{0, (side - 5) / 2, side - 5}[anchor%3]
			dy := [3]int{0, (side - 3) / 2, side - 3}[anchor/3]
			for y := 0; y < side; y++ {
				for x := 0; x < side; x++ {
					want := uint8(0)
					if bx, by := x-dx, y-dy; bx >= 0 && by >= 0 && bx < 5 && by < 3 {
						want = before.At(bx, by)
					}
					if got.At(x, y) != want {
						t.Fatalf("anchor %s at %d×%d put the wrong pixel at %d,%d:\n%s", anchorWords[anchor], side, side, x, y, strings.Join(rowsOf(got), "\n"))
					}
				}
			}
			tm.Press("ctrl+z")
			tm.WaitFor("5×3 px")
		}
	}
	tm.Press("ctrl+s")
	tm.WaitFor("Art.md ×")
	if got := savedCanvasNow(t, tm); !got.Equal(before) {
		t.Fatalf("eighteen resizes and undos did not come back:\n%s", strings.Join(rowsOf(got), "\n"))
	}
	harness.Quit(t, tm)
}

var anchorWords = [9]string{
	"the top left", "the top", "the top right", "the left", "the centre", "the right",
	"the bottom left", "the bottom", "the bottom right",
}

func savedCanvasNow(t testing.TB, tm *rig.Term) *px.Canvas {
	t.Helper()
	lines := strings.Split(harness.ReadFile(t, artPath(tm)), "\n")
	blocks := px.FindBlocks(lines)
	c, err := px.ParseLines(blocks[0].Body(lines))
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func TestQA2ZoomOneReachesBothHalvesOfAnOddCanvasByKeyboard(t *testing.T) {
	t.Parallel()
	note := emptyNote(5, 5)
	tm := openCanvas(t, note, harness.Launch{})
	for i := 0; i < 9; i++ {
		tm.Press("-")
	}
	tm.WaitFor("Zoom ×1")
	tm.WaitFor("Top pixel ▀")
	tm.Press("down", "down", "down", "down", "down", "space")
	tm.WaitFor("X 0, Y 4")
	tm.Press("up", "right", "space")
	tm.WaitFor("X 1, Y 3")
	tm.Press("tab")
	tm.WaitFor("Bottom pixel ▄")
	tm.Press("up", "right", "space")
	expectFile(t, tm, painted(note, 5, [2]int{0, 4}, [2]int{1, 3}, [2]int{2, 2}))
	harness.Quit(t, tm)
}

func TestQA2AnOutsideChangeRedrawsTheOpenCanvasAndAsksWhenThereAreEdits(t *testing.T) {
	t.Parallel()
	tm := openCanvas(t, artNote, harness.Launch{})
	g := locate(t, tm)
	park(tm, g)
	harness.WriteFile(t, artPath(tm), strings.Replace(artNote, ".rr.....\n.rr.....", "bbbbbbbb\n.rr.....", 1))
	tm.Blur()
	tm.Focus()
	tm.WaitFor("Reloaded Art.md")
	expectPixel(t, tm, g, 6, 1, blue)
	tm.Press("i")
	waitTool(tm, "Picker")
	clickPixel(tm, g, 6, 1)
	tm.WaitFor("b blue")
	tm.Press("f")
	waitTool(tm, "Fill")
	clickPixel(tm, g, 7, 5)
	tm.WaitFor("Art.md ●")
	park(tm, g)
	harness.WriteFile(t, artPath(tm), strings.Replace(artNote, ".rr.....\n.rr.....", "gggggggg\n.rr.....", 1))
	tm.Blur()
	tm.Focus()
	tm.WaitFor("File changed on disk")
	tm.ClickText("Reload from disk")
	tm.WaitGone("File changed on disk")
	expectPixel(t, tm, g, 6, 1, green)
	expectClear(t, tm, g, builtinTheme(theme.DefaultID), 7, 5)
	harness.Quit(t, tm)
}

func TestQA2TheMarqueeSelectsTheSameBoxWhicheverWayItIsDragged(t *testing.T) {
	t.Parallel()
	tm := openCanvas(t, artNote, harness.Launch{})
	g := locate(t, tm)
	tm.Press("s")
	waitTool(tm, "Select")
	for _, drag := range [][4]int{{1, 1, 4, 3}, {4, 3, 1, 1}, {4, 1, 1, 3}, {1, 3, 4, 1}} {
		dragPixels(tm, g, rig.MouseLeft, drag[0], drag[1], drag[2], drag[3])
		tm.WaitFor("Sel 4×3")
		tm.Press("ctrl+c")
		tm.ExpectClipboard(clip("4x3", "rr..\nrr..\n...g\n"))
		tm.Press("esc")
		tm.WaitGone("Sel ")
	}
	harness.Quit(t, tm)
}
