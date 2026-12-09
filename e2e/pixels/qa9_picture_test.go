package pixels

import (
	"strings"
	"testing"

	"mdoffice/e2e/harness"
	"mdoffice/e2e/rig"
)

func closingFence(t testing.TB, s *rig.Screen) (x, y int) {
	t.Helper()
	x, y, ok := closingFenceOn(s)
	if !ok {
		t.Fatalf("no closing fence below the drawing:\n%s", s.Text())
	}
	return x, y
}

func closingFenceOn(s *rig.Screen) (x, y int, ok bool) {
	opens := s.FindAll("```pixels")
	if len(opens) == 0 {
		return 0, 0, false
	}
	_, rows := s.Size()
	for y := opens[0].Y + 1; y < rows; y++ {
		line := s.Line(y)
		if i := strings.Index(line, "```"); i >= 0 && strings.Fields(line[i:])[0] == "```" {
			return len([]rune(line[:i])), y, true
		}
	}
	return 0, 0, false
}

func pictureMatches(s *rig.Screen, x, y int, rows []string, colours map[byte]rig.Color) bool {
	for dy, row := range rows {
		for dx := 0; dx < len(row); dx++ {
			cell := s.Cell(x+dx, y+dy)
			want, painted := colours[row[dx]]
			if painted && cell.Bg != want || !painted && (cell.Bg == red || cell.Bg == green) {
				return false
			}
		}
	}
	return true
}

func shown(c rig.Cell) rig.Color {
	if c.Content == "▀" {
		return c.Fg
	}
	return c.Bg
}

var zoomedArt = []string{
	"................",
	"..rrrr..........",
	"..rrrr..........",
	"........gggg....",
	"........gggg....",
	"................",
}

func TestQAWriteShowsTheDrawingAsAPictureUnderItsClosingFence(t *testing.T) {
	t.Parallel()
	for _, icons := range []string{"unicode", "ascii"} {
		t.Run(icons, func(t *testing.T) {
			t.Parallel()
			tm := openArt(t, artNote, harness.Launch{Env: []string{"MDO_ICONS=" + icons}})
			s := tm.WaitFor("After the drawing.")
			fx, fy := closingFence(t, s)
			colours := map[byte]rig.Color{'r': red, 'g': green}
			if !pictureMatches(s, fx, fy+1, zoomedArt, colours) {
				t.Fatalf("the picture under the fence is not the drawing at twice its size:\n%s", s.Text())
			}
			for y := fy + 1; y <= fy+len(zoomedArt); y++ {
				for x := fx; x < fx+len(zoomedArt[0]); x++ {
					if content := s.Cell(x, y).Content; content != " " && content != "" {
						t.Fatalf("picture cell (%d,%d) shows %q instead of plain colour:\n%s", x, y, content, s.Text())
					}
				}
			}
			if _, ry := find(t, s, ".rr....."); s.Cell(fx+20, ry).Bg == red || ry > fy {
				t.Fatalf("the picture is still beside the text rows:\n%s", s.Text())
			}
			if _, ay := find(t, s, "After the drawing."); ay != fy+len(zoomedArt)+2 {
				t.Fatalf("the text below the drawing does not make room for the picture:\n%s", s.Text())
			}
			tm.SnapshotPNG("picture-" + icons)
			harness.Quit(t, tm)
		})
	}
}

func TestQAThePictureFollowsEditsToTheDrawing(t *testing.T) {
	t.Parallel()
	tm := openArt(t, artNote, harness.Launch{})
	s := tm.WaitFor("After the drawing.")
	fx, fy := closingFence(t, s)
	tm.Press("alt+u")
	tm.WaitFor("8×6 px")
	tm.Press("space", "esc")
	tm.WaitFor("After the drawing.")
	tm.WaitForFunc("the picture to show the new pixel", func(s *rig.Screen) bool {
		return s.Cell(fx, fy+1).Bg == red && s.Cell(fx+1, fy+1).Bg == red
	})
	harness.Quit(t, tm)
}

func TestQADoubleClickingThePictureOpensItInPixels(t *testing.T) {
	t.Parallel()
	tm := openArt(t, twoDrawings, harness.Launch{})
	s := tm.WaitFor("Between.")
	fx, fy := closingFence(t, s)
	tm.Click(fx+3, fy+2)
	tm.WaitFor("Double-click the picture or press Alt+U to paint it")
	if s := tm.Screen(); s.Contains("Zoom ") {
		t.Fatalf("a single click opened the canvas:\n%s", s.Text())
	}
	tm.Click(fx+3, fy+2)
	tm.Click(fx+3, fy+2)
	tm.WaitFor("Zoom ")
	tm.WaitFor("8×6 px")
	harness.Quit(t, tm)
}

func TestQAAWideDrawingIsScaledToFitANarrowWindow(t *testing.T) {
	t.Parallel()
	row := strings.Repeat("r", 48) + strings.Repeat("b", 16)
	note := "# Wide\n\n```pixels\nsize: 64x2\npalette:\n  .: transparent\n  r: #E40303 red\n  b: #004DFF blue\n---\n" + row + "\n" + row + "\n```\n\nEnd.\n"
	tm := openArt(t, note, harness.Launch{Cols: 50, Rows: 24})
	s := tm.WaitFor("End.")
	fx, fy := closingFence(t, s)
	cols, _ := s.Size()
	sawBlue, last := false, fx
	for x := fx; x < cols; x++ {
		switch shown(s.Cell(x, fy+1)) {
		case blue:
			sawBlue, last = true, x
		case red:
			last = x
		}
	}
	if !sawBlue {
		t.Fatalf("the right end of the drawing is cut off instead of scaled down:\n%s", s.Text())
	}
	if last >= cols-1 {
		t.Fatalf("the picture runs into the scrollbar column:\n%s", s.Text())
	}
	harness.Quit(t, tm)
}

func TestQAAnEmptyDrawingLeavesNoBlankPictureUnderItsFence(t *testing.T) {
	t.Parallel()
	empty := artHeader + block("........", "........", "........", "........", "........", "........") + artFooter
	tm := openArt(t, empty, harness.Launch{})
	s := tm.WaitFor("After the drawing.")
	_, fy := closingFence(t, s)
	if _, ay := find(t, s, "After the drawing."); ay != fy+2 {
		t.Fatalf("an empty drawing reserves blank rows under its fence:\n%s", s.Text())
	}
	tm.Press("alt+u")
	tm.WaitFor("8×6 px")
	tm.Press("space", "esc")
	tm.WaitForFunc("the picture to appear once something is painted", func(s *rig.Screen) bool {
		fx, fy, ok := closingFenceOn(s)
		return ok && s.Cell(fx, fy+1).Bg == red
	})
	harness.Quit(t, tm)
}
