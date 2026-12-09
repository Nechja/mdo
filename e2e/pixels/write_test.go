package pixels

import (
	"strings"
	"testing"

	"mdoffice/e2e/harness"
	"mdoffice/e2e/rig"
	"mdoffice/internal/core/theme"
)

const twoDrawings = artHeader + artBlock + "\nBetween.\n\n" +
	"```pixels\nsize: 3x2\npalette:\n  .: transparent\n  k: #000000\n---\nk.k\n.k.\n```\n" + artFooter

func TestWriteShowsSwatchesThumbnailTextAndTheFenceSummary(t *testing.T) {
	t.Parallel()
	tm := openArt(t, artNote, harness.Launch{})
	tm.WaitFor("8×6 · 3 colours · Alt+U to paint")
	s := tm.WaitFor("After the drawing.")
	th := builtinTheme("rainbow-dark")
	x, y := find(t, s, "```pixels")
	muted := rigColor(th.On(theme.TextMuted, theme.EditorBG).FG)
	if got := s.Cell(x+11, y).Fg; got != muted {
		t.Fatalf("the fence summary is %s, want the muted text colour %s", got, muted)
	}
	for hex, want := range map[string]rig.Color{"#E40303": red, "#008026": green, "#004DFF": blue} {
		hx, hy := find(t, s, hex)
		for i := range hex {
			if got := s.Cell(hx+i, hy).Bg; got != want {
				t.Fatalf("swatch %s cell %d has background %s", hex, i, got)
			}
		}
		if got := s.Cell(hx-1, hy).Bg; got == want {
			t.Fatalf("the swatch for %s bleeds onto the text before it", hex)
		}
	}
	rx, ry := find(t, s, ".rr.....")
	editor := rigColor(th.Style(theme.EditorBG).BG)
	if s.Cell(rx+1, ry).Bg != red || s.Cell(rx+2, ry).Bg != red {
		t.Fatalf("the r pixels are not painted red in the text:\n%s", s.Text())
	}
	if got := s.Cell(rx, ry).Bg; got == red || s.Cell(rx+3, ry).Bg == red {
		t.Fatalf("transparent pixels are painted (%s, editor is %s)", got, editor)
	}
	gx, gy := find(t, s, "....gg..")
	if s.Cell(gx+4, gy).Bg != green || s.Cell(gx+5, gy).Bg != green {
		t.Fatalf("the g pixels are not painted green in the text:\n%s", s.Text())
	}
	tm.SnapshotPNG("write")

	tm.Press("ctrl+g")
	tm.WaitFor("Go to Line")
	tm.Type("13")
	tm.Press("enter")
	tm.WaitFor("Ln 13, Col 1")
	tm.Type("b")
	s = tm.WaitFor("9×6 · 3 colours")
	bx, by := find(t, s, "b........")
	if s.Cell(bx, by).Bg != blue {
		t.Fatalf("a typed pixel is not painted at once:\n%s", s.Text())
	}
	tm.Press("ctrl+z")
	tm.WaitFor("8×6 · 3 colours")
	harness.Quit(t, tm)
}

func TestWriteShowsParseProblemsOnTheirLines(t *testing.T) {
	t.Parallel()
	broken := strings.Replace(artNote, "....gg..", "..z.gg..", 1)
	broken = strings.Replace(broken, "#008026", "#00802", 1)
	tm := openArt(t, broken, harness.Launch{})
	tm.WaitFor("6 problems · Alt+U to fix")
	s := tm.WaitFor(`"g" is not in the palette (+1 more)`)
	th := builtinTheme("rainbow-dark")
	tm.SnapshotPNG("problems")
	wantFG := rigColor(th.Style(theme.GutterError).FG)
	x, y := find(t, s, `colour "#00802" must look like #RGB or #RRGGBB`)
	if got := s.Cell(x, y).Fg; got != wantFG {
		t.Fatalf("the palette problem is %s, want the error colour %s", got, wantFG)
	}
	if !strings.Contains(s.Line(y), "g: #00802 green") {
		t.Fatalf("the palette problem is not on the palette line: %q", s.Line(y))
	}
	zx, zy := find(t, s, `"z" is not in the palette (+2 more)`)
	if !strings.Contains(s.Line(zy), "..z.gg..") {
		t.Fatalf("the pixel problem is not on its row: %q", s.Line(zy))
	}
	rowX := strings.Index(s.Line(zy), "..z.gg..")
	if cell := s.Cell(len([]rune(s.Line(zy)[:rowX]))+2, zy); !cell.Underlined() {
		t.Fatalf("the unknown pixel is not underlined: %s (annotation at %d)", cell, zx)
	}
	tm.Press("alt+u")
	s = tm.WaitFor("Fix the Drawing?")
	tm.WaitFor("This drawing has 6 problems, starting at line 10:")
	if s.Contains("Zoom ") {
		t.Fatalf("a broken drawing opened in the canvas without asking")
	}
	tm.Press("esc")
	tm.WaitGone("Fix the Drawing?")
	if s := tm.Screen(); s.Contains("Zoom ") || s.Contains("Art.md ●") {
		t.Fatalf("declining the fix changed something:\n%s", s.Text())
	}
	clickMenu(t, tm, "View")
	tm.ClickText("Open As")
	disabled := rigColor(th.Style(theme.MenuItemDisabled).FG)
	tm.ExpectStyleAt("Pixels", func(c rig.Cell) bool { return c.Fg == disabled })
	tm.Press("esc", "esc")
	harness.Quit(t, tm)
}

func TestEveryWayToOpenTheCanvas(t *testing.T) {
	t.Parallel()
	tm := openArt(t, artNote, harness.Launch{})
	tm.Press("alt+u")
	tm.WaitFor("8×6 px")
	tm.Press("alt+u")
	tm.WaitFor("Before the drawing.")
	tm.WaitFor("Ln 5, Col 1")

	clickMenu(t, tm, "Tools")
	tm.ClickText("Edit Drawing")
	tm.WaitFor("8×6 px")
	tm.Press("esc")
	tm.WaitFor("Before the drawing.")

	runFromPalette(tm, "Edit Drawing")
	tm.WaitFor("8×6 px")
	tm.Press("ctrl+e")
	tm.WaitFor("Before the drawing.")

	clickMenu(t, tm, "View")
	tm.ClickText("Open As")
	tm.ClickText("Pixels")
	s := tm.WaitFor("8×6 px")
	if !strings.Contains(s.Line(0), " Go  Pixels  Help") {
		t.Fatalf("the canvas menu is not in the menu bar: %q", s.Line(0))
	}
	tm.ClickText("Write")
	s = tm.WaitFor("Before the drawing.")
	tm.WaitFor("Ln 5, Col 1")
	if strings.Contains(s.Line(0), "Pixels") || s.Contains("8×6 px") {
		t.Fatalf("the canvas chrome outlived the view:\n%s", s.Text())
	}
	harness.Quit(t, tm)
}

func TestSeveralDrawingsOfferAPicker(t *testing.T) {
	t.Parallel()
	tm := openArt(t, twoDrawings, harness.Launch{})
	tm.Press("alt+u")
	s := tm.WaitFor("Which drawing?")
	if !s.Contains("Drawing 1") || !s.Contains("8×6 · 3 colours") || !s.Contains("3×2 · 1 colour") || !s.Contains("line 23") {
		t.Fatalf("the picker does not describe both drawings:\n%s", s.Text())
	}
	tm.Press("esc")
	tm.WaitGone("Which drawing?")
	if tm.Screen().Contains("Zoom ") {
		t.Fatalf("cancelling the picker opened a canvas")
	}
	tm.Press("alt+u")
	tm.WaitFor("Which drawing?")
	tm.Press("down", "enter")
	tm.WaitFor("3×2 px")
	tm.WaitFor("drawing 2 of 2")
	tm.Press("space")
	tm.Press("esc")
	tm.WaitFor("Ln 23, Col 1")
	if s := tm.Screen(); s.Contains("Art.md ●") || harness.ReadFile(t, artPath(tm)) != twoDrawings {
		t.Fatalf("painting an already black pixel changed the document:\n%s", s.Text())
	}
	harness.Quit(t, tm)
}

func TestTheCursorPicksTheDrawingAndTheOtherStaysByteForByte(t *testing.T) {
	t.Parallel()
	tm := openArt(t, twoDrawings, harness.Launch{})
	tm.Press("ctrl+g")
	tm.WaitFor("Go to Line")
	tm.Type("29")
	tm.Press("enter")
	tm.WaitFor("Ln 29, Col 1")
	tm.Press("alt+u")
	tm.WaitFor("3×2 px")
	tm.WaitFor("drawing 2 of 2")
	tm.Press("right", "space")
	want := strings.Replace(twoDrawings, "k.k\n.k.\n", "kkk\n.k.\n", 1)
	expectFile(t, tm, want)
	tm.Press("esc")
	tm.WaitFor("Ln 23, Col 1")
	tm.Press("ctrl+z")
	expectFile(t, tm, twoDrawings)
	harness.Quit(t, tm)
}
