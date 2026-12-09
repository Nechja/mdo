package pixels

import (
	"strings"
	"testing"

	"mdoffice/e2e/harness"
	"mdoffice/e2e/rig"
)

func lineWith(t testing.TB, s *rig.Screen, text string) string {
	t.Helper()
	_, y := find(t, s, text)
	return s.Line(y)
}

func TestQAThePaletteStripNamesWhatEachMouseButtonPaints(t *testing.T) {
	t.Parallel()
	tm := openCanvas(t, artNote, harness.Launch{})
	g := locate(t, tm)
	s := tm.WaitFor("Right")
	if left := lineWith(t, s, "Left"); !strings.Contains(left, "r red") {
		t.Fatalf("the left button row does not name red: %q", left)
	}
	if right := lineWith(t, s, "Right"); !strings.Contains(right, ". erases") {
		t.Fatalf("the right button row does not say that it erases: %q", right)
	}
	x, y := find(t, s, "[r]")
	tm.RightClick(x+9, y)
	tm.WaitForFunc("the right button row to name blue", func(s *rig.Screen) bool {
		_, ry, ok := s.Find("Right")
		return ok && strings.Contains(s.Line(ry), "b blue")
	})
	dragPixels(tm, g, rig.MouseRight, 0, 0, 1, 0)
	park(tm, g)
	expectPixel(t, tm, g, 1, 0, blue)
	tm.Press("x")
	tm.WaitForFunc("the swap to show in both rows", func(s *rig.Screen) bool {
		_, ly, okLeft := s.Find("Left")
		_, ry, okRight := s.Find("Right")
		return okLeft && okRight && strings.Contains(s.Line(ly), "b blue") && strings.Contains(s.Line(ry), "r red")
	})
	finish(t, tm)
}

const brokenNote = "# Art\n\n```pixels\ntitle: Heart\nsize: 4x3\nauthor: nobody\npalette:\n  .: transparent\n  r: #E40303 red\n  g: #00802 green\n  b: #004DFF blue\nlicence: CC0\n---\nrz..\n.gg\n..bb\n```\n\nAfter.\n"

const repairedNote = "# Art\n\n```pixels\ntitle: Heart\nsize: 4x3\nauthor: nobody\npalette:\n  .: transparent\n  r: #E40303 red\n  b: #004DFF blue\nlicence: CC0\n---\nr...\n....\n..bb\n```\n\nAfter.\n"

func TestQAABrokenDrawingOffersAFixThatOpensItAndUndoBringsTheTextBack(t *testing.T) {
	t.Parallel()
	tm := openArt(t, brokenNote, harness.Launch{})
	tm.WaitFor("4 problems · Alt+U to fix")
	tm.Press("alt+u")
	tm.WaitFor("Fix the Drawing?")
	tm.WaitFor("This drawing has 4 problems, starting at line 10:")
	tm.WaitFor("Fix and Paint")
	tm.Press("esc")
	tm.WaitGone("Fix the Drawing?")
	if s := tm.Screen(); s.Contains("Art.md ●") || s.Contains("Zoom ") {
		t.Fatalf("cancelling the fix changed the document:\n%s", s.Text())
	}
	tm.Press("alt+u")
	tm.WaitFor("Fix the Drawing?")
	tm.Press("enter")
	tm.WaitFor("4×3 px")
	g := locate(t, tm)
	unhover(tm, g)
	expectPixel(t, tm, g, 0, 0, red)
	expectPixel(t, tm, g, 3, 2, blue)
	expectClear(t, tm, g, builtinTheme("rainbow-dark"), 1, 1)
	expectFile(t, tm, repairedNote)
	tm.Press("ctrl+z")
	tm.WaitFor("The drawing broke, so back to Write")
	tm.WaitFor("4 problems · Alt+U to fix")
	expectFile(t, tm, brokenNote)
	harness.Quit(t, tm)
}

func TestQAABrokenDrawingWithoutAClosingFenceIsFixedAtTheEndOfTheFile(t *testing.T) {
	t.Parallel()
	open := "Intro.\n\n```pixels\nsize: 2x2\npalette:\n  .: transparent\n  r: #E40303\n---\nrz\n.r"
	tm := openArt(t, open, harness.Launch{})
	tm.WaitFor("1 problem · Alt+U to fix")
	tm.Press("alt+u")
	tm.WaitFor("Fix the Drawing?")
	tm.Press("enter")
	tm.WaitFor("2×2 px")
	expectFile(t, tm, "Intro.\n\n```pixels\nsize: 2x2\npalette:\n  .: transparent\n  r: #E40303\n---\nr.\n.r\n```")
	harness.Quit(t, tm)
}

const keyedNote = "```pixels\ntitle: Heart\nsize:  3x2\nauthor: nobody\n\npalette:\n  .: transparent\n  r:  #e40303 red\nlicence: CC0\n---\nr.r\n.r.\n```\n"

func TestQAResizingAndRecolouringKeepUnknownHeaderKeysWhereTheyStand(t *testing.T) {
	t.Parallel()
	tm := openCanvas(t, keyedNote, harness.Launch{})
	tm.WaitFor("3×2 px")
	tm.Press("S")
	tm.WaitFor("Resize Canvas")
	tm.Press("ctrl+a")
	tm.Type("4")
	tm.Press("enter")
	tm.WaitFor("4×2 px")
	resized := "```pixels\ntitle: Heart\nsize: 4x2\nauthor: nobody\n\npalette:\n  .: transparent\n  r:  #e40303 red\nlicence: CC0\n---\nr.r.\n.r..\n```\n"
	expectFile(t, tm, resized)
	tm.Press("N")
	tm.WaitFor("Add Colour")
	tm.Type("00F")
	tm.WaitFor("#0000FF")
	tm.Press("enter")
	tm.WaitGone("Add Colour")
	added := strings.Replace(resized, "  r:  #e40303 red\n", "  r:  #e40303 red\n  a: #0000FF\n", 1)
	expectFile(t, tm, added)
	tm.Press("ctrl+z", "ctrl+z")
	tm.WaitFor("3×2 px")
	expectFile(t, tm, keyedNote)
	harness.Quit(t, tm)
}

func TestQAWriteShowsAHalfBlockThumbnailBesideTheHeader(t *testing.T) {
	t.Parallel()
	tm := openArt(t, artNote, harness.Launch{})
	s := tm.WaitFor("8×6 · 3 colours · Alt+U to paint")
	sx, sy := find(t, s, "size: 8x6")
	left := sx + len("  .: transparent") + 2
	type want struct {
		x, y   int
		glyph  string
		colour rig.Color
	}
	for _, w := range []want{
		{1, 0, "▄", red}, {2, 0, "▄", red},
		{1, 1, "▀", red}, {2, 1, "▀", red}, {4, 1, "▄", green}, {5, 1, "▄", green},
		{4, 2, "▀", green}, {5, 2, "▀", green},
	} {
		cell := s.Cell(left+w.x, sy+w.y)
		if cell.Content != w.glyph || cell.Fg != w.colour {
			t.Fatalf("thumbnail cell %d,%d is %s, want %s in %s:\n%s", w.x, w.y, cell, w.glyph, w.colour, s.Text())
		}
	}
	for _, blank := range [][2]int{{0, 0}, {3, 1}, {0, 2}, {7, 2}} {
		if cell := s.Cell(left+blank[0], sy+blank[1]); cell.Content != " " && cell.Content != "" {
			t.Fatalf("thumbnail cell %d,%d should be empty, it is %s", blank[0], blank[1], cell)
		}
	}
	tm.Press("alt+u")
	tm.WaitFor("8×6 px")
	tm.Press("space", "esc")
	tm.WaitFor("After the drawing.")
	tm.WaitForFunc("the thumbnail to follow the canvas", func(s *rig.Screen) bool {
		cell := s.Cell(left, sy)
		return cell.Content == "▀" && cell.Fg == red
	})
	finish(t, tm)
}

const messyNote = "# T\r\n\r\n- item\twith tab  \r\n\r\n  ```pixels\r\n  title: Heart  \r\n  size: 3x3\r\n  palette:\r\n  \t.: transparent\r\n  \tr: #e40303   red \r\n  note: x\r\n  ---\r\n  r.r \r\n  rrr\r\n  .r.\r\n  ```\r\n\r\ntrailing  \r\n\r\n~~~pixels\r\nsize: 2x1\r\npalette:\r\n  .: transparent\r\n  k: #000\r\n---\r\nk.\r\n~~~\r\nlast line no newline"

func TestQACanvasOpsLeaveEveryOtherByteOfAMessyWindowsFileAlone(t *testing.T) {
	t.Parallel()
	tm := start(t, harness.Launch{Dir: vaultWith(t, map[string]string{"Art.md": messyNote}), Args: []string{"Art.md"}})
	tm.WaitFor("```pixels")
	tm.Press("ctrl+g")
	tm.WaitFor("Go to Line")
	tm.Type("7")
	tm.Press("enter")
	tm.WaitFor("Ln 7,")
	tm.Press("alt+u")
	tm.WaitFor("3×3 px")
	tm.Press("right", "space")
	painted := strings.Replace(messyNote, "  r.r \r\n", "  rrr\r\n", 1)
	expectFile(t, tm, painted)
	tm.Press("S")
	tm.WaitFor("Resize Canvas")
	tm.Press("ctrl+a")
	tm.Type("4")
	tm.Press("enter")
	tm.WaitFor("4×3 px")
	resized := strings.Replace(painted, "size: 3x3", "size: 4x3", 1)
	resized = strings.Replace(resized, "  rrr\r\n  rrr\r\n  .r.\r\n", "  rrr.\r\n  rrr.\r\n  .r..\r\n", 1)
	expectFile(t, tm, resized)
	tm.Press("N")
	tm.WaitFor("Add Colour")
	tm.Type("00F")
	tm.WaitFor("#0000FF")
	tm.Press("enter")
	tm.WaitGone("Add Colour")
	added := strings.Replace(resized, "red \r\n", "red \r\n    a: #0000FF\r\n", 1)
	expectFile(t, tm, added)
	tm.Press("R")
	tm.WaitFor("3×4 px")
	rotated := strings.Replace(added, "size: 4x3", "size: 3x4", 1)
	rotated = strings.Replace(rotated, "  rrr.\r\n  rrr.\r\n  .r..\r\n", "  .rr\r\n  rrr\r\n  .rr\r\n  ...\r\n", 1)
	expectFile(t, tm, rotated)
	tm.Press("ctrl+z", "ctrl+z", "ctrl+z", "ctrl+z")
	tm.WaitFor("3×3 px")
	expectFile(t, tm, messyNote)
	harness.Quit(t, tm)
}

const looseNote = "# Loose\n\n```pixels\nsize: 4x3\npalette:\n  .: transparent\n  r: #E40303 red\n---\nr\n\n..r\n\n```\n\nAfter.\n"

func TestQASelectingInALooselyWrittenDrawingDoesNotTouchTheText(t *testing.T) {
	t.Parallel()
	tm := openCanvas(t, looseNote, harness.Launch{})
	tm.WaitFor("4×3 px")
	g := locate(t, tm)
	tm.Press("ctrl+a")
	tm.WaitFor("Sel 4×3")
	tm.Press("esc")
	tm.WaitGone("Sel 4×3")
	tm.Press("s")
	dragPixels(tm, g, rig.MouseLeft, 0, 0, 1, 1)
	tm.WaitFor("Sel 2×2")
	tm.Press("ctrl+c")
	tm.WaitFor("Copied 2×2")
	tm.Press("esc")
	tm.WaitGone("Sel 2×2")
	tm.Press("ctrl+z")
	s := tm.WaitFor("Nothing to undo")
	if s.Contains("Art.md ●") {
		t.Fatalf("selecting and copying changed the document:\n%s", s.Text())
	}
	if got := harness.ReadFile(t, artPath(tm)); got != looseNote {
		t.Fatalf("the file changed:\n%s", got)
	}
	tm.Press("p", "right", "space")
	tm.WaitFor("X 2, Y 1")
	expectFile(t, tm, strings.Replace(looseNote, "---\nr\n\n..r\n\n```", "---\nr...\n..r.\n..r.\n```", 1))
	tm.Press("ctrl+z")
	expectFile(t, tm, looseNote)
	harness.Quit(t, tm)
}
