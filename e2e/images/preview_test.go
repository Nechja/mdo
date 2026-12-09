package images

import (
	"strings"
	"testing"

	"mdoffice/e2e/harness"
	"mdoffice/e2e/rig"
	"mdoffice/internal/core/theme"
)

const tripNote = "# Trip\n\n![red](red.png)\n\nWe went north.\nIt rained.\n"

func linkAt(t testing.TB, s *rig.Screen, link string) (x, y int) {
	t.Helper()
	x, y, ok := s.Find(link)
	if !ok {
		t.Fatalf("%q is not on the screen:\n%s", link, s.Text())
	}
	return x, y
}

func TestWritePaintsALinkedPictureUnderItsLinkInItsOwnColours(t *testing.T) {
	t.Parallel()
	dir := vault(t, map[string]string{"Trip.md": tripNote}, map[string][]byte{"red.png": flag(32, 16)})
	tm := open(t, dir, "Trip.md", harness.Launch{})
	s, reds := waitForPicture(t, tm, rigColor(red), rigColor(red), 32*4)
	blues := halfBlocks(s, rigColor(blue), rigColor(blue))
	if len(reds) != 32*4 || len(blues) != 32*4 {
		t.Fatalf("found %d red and %d blue cells, want %d each:\n%s", len(reds), len(blues), 32*4, s.Dump())
	}
	x, y := linkAt(t, s, "![red](red.png)")
	if reds[0] != (spot{x, y + 1}) {
		t.Fatalf("the picture starts at %v, want right under the link at %v", reds[0], spot{x, y + 1})
	}
	if last := blues[len(blues)-1]; last != (spot{x + 31, y + 8}) {
		t.Fatalf("the picture ends at %v, want %v", last, spot{x + 31, y + 8})
	}
	if got := lineOf(s, "We went north."); got != y+10 {
		t.Fatalf("the paragraph after the picture is on row %d, want %d:\n%s", got, y+10, s.Text())
	}
	tm.SnapshotPNG("dark")

	tm.Press("ctrl+end")
	tm.Type("More.")
	waitForPicture(t, tm, rigColor(red), rigColor(red), 32*4)
	harness.Quit(t, tm)
}

func TestTransparentPixelsTakeTheThemesPaperColour(t *testing.T) {
	t.Parallel()
	for name, l := range map[string]harness.Launch{"dark": {}, "light": {Config: lightConfig}} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			note := strings.Replace(tripNote, "![red](red.png)", "![ball](ball.png)", 1)
			dir := vault(t, map[string]string{"Trip.md": note}, map[string][]byte{"ball.png": ball(40, 40)})
			tm := open(t, dir, "Trip.md", l)
			id := "rainbow-dark"
			if name == "light" {
				id = "rainbow-light"
			}
			r, g, b := theme.NewRegistry().GetOrDefault(id).Style(theme.EditorBG).BG.RGB8()
			paper := rig.RGB(r, g, b)
			s := tm.WaitForFunc("the ball", func(s *rig.Screen) bool {
				x, y, ok := s.Find("![ball](ball.png)")
				if !ok {
					return false
				}
				c := s.Cell(x, y+1)
				return c.Content == "▀" && c.Fg == paper && c.Bg == paper
			})
			x, y := linkAt(t, s, "![ball](ball.png)")
			if c := s.Cell(x+20, y+10); c.Content != "▀" || c.Fg == paper || c.Bg == paper {
				t.Fatalf("the middle of the ball is not painted: %+v", c)
			}
			if got := lineOf(s, "We went north."); got != y+22 {
				t.Fatalf("a 40x40 picture should take 20 rows; the text after it is on row %d, want %d", got, y+22)
			}
			tm.SnapshotPNG(name)
			harness.Quit(t, tm)
		})
	}
}

func TestAWidthHintHalvesThePicture(t *testing.T) {
	t.Parallel()
	note := "![full](wide.png)\n\nbetween\n\n![half](wide.png){width=50%}\n\nafter\n"
	dir := vault(t, map[string]string{"Wide.md": note}, map[string][]byte{"wide.png": flag(400, 40)})
	tm := open(t, dir, "Wide.md", harness.Launch{})
	s := tm.WaitForFunc("both pictures", func(s *rig.Screen) bool {
		_, y, ok := s.Find("![half](wide.png){width=50%}")
		return ok && redRow(s, y+1) > 0 && redRow(s, 1+lineOf(s, "![full](wide.png)")) > 0
	})
	full := redRow(s, 1+lineOf(s, "![full](wide.png)"))
	half := redRow(s, 1+lineOf(s, "![half](wide.png){width=50%}"))
	if half < full/2-1 || half > full/2+1 || full < 40 {
		t.Fatalf("the full picture is %d columns and the half one %d:\n%s", full, half, s.Text())
	}
	tm.SnapshotPNG("widths")
	harness.Quit(t, tm)
}

func redRow(s *rig.Screen, y int) int {
	cols, _ := s.Size()
	n := 0
	for x := range cols {
		if c := s.Cell(x, y); c.Content == "▀" && c.Fg == rigColor(red) {
			n++
		}
	}
	return n
}

func TestAMissingPictureShowsAPlaceholderWithItsPath(t *testing.T) {
	t.Parallel()
	note := "# Gone\n\n![a lost cat](pics/cat.png)\n\none\ntwo\n"
	dir := vault(t, map[string]string{"Gone.md": note}, nil)
	tm := open(t, dir, "Gone.md", harness.Launch{})
	s := tm.WaitFor("not found: pics/cat.png")
	if !s.Contains("[image: a lost cat]") {
		t.Fatalf("the placeholder has no label:\n%s", s.Text())
	}
	tm.SnapshotPNG("missing")
	writeBytes(t, dir+"/pics/cat.png", flag(16, 8))
	waitForPicture(t, tm, rigColor(red), rigColor(red), 16*2)
	tm.WaitGone("not found")
	harness.Quit(t, tm)
}

func TestAsciiIconsAndNoColorShowAPlaceholderInsteadOfBlocks(t *testing.T) {
	t.Parallel()
	for name, l := range map[string]harness.Launch{
		"ascii":    {Config: asciiConfig},
		"no-color": {Env: []string{"NO_COLOR=1"}},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			dir := vault(t, map[string]string{"Trip.md": tripNote}, map[string][]byte{"red.png": flag(32, 16)})
			tm := open(t, dir, "Trip.md", l)
			s := tm.WaitFor("[image: red]")
			_, y := linkAt(t, s, "![red](red.png)")
			if label := lineOf(s, "[image: red]"); label != y+2 {
				t.Fatalf("the placeholder label is on row %d, want inside a frame under the link at row %d:\n%s", label, y+2, s.Text())
			}
			if !s.Contains("red.png 32") {
				t.Fatalf("the placeholder does not describe the picture:\n%s", s.Text())
			}
			if len(halfBlocks(s, rigColor(red), rigColor(red))) > 0 {
				t.Fatalf("half blocks drawn in %s mode", name)
			}
			harness.Quit(t, tm)
		})
	}
}

func TestPicturesInCodeAreLeftAlone(t *testing.T) {
	t.Parallel()
	note := "```\n![red](red.png)\n```\n\nInline `![red](red.png)` code.\n\n![blue](red.png)\n\nend\n"
	dir := vault(t, map[string]string{"Code.md": note}, map[string][]byte{"red.png": flag(32, 16)})
	tm := open(t, dir, "Code.md", harness.Launch{})
	s, reds := waitForPicture(t, tm, rigColor(red), rigColor(red), 32*4)
	if link := lineOf(s, "![blue](red.png)"); reds[0].y != link+1 {
		t.Fatalf("the picture is on row %d, want under the real link on row %d:\n%s", reds[0].y, link, s.Text())
	}
	if got := len(reds); got != 32*4 {
		t.Fatalf("%d red cells: a picture in code was drawn", got)
	}
	harness.Quit(t, tm)
}

func TestAPictureOnTheLastLineShowsAndDoubleClickViewsItWhole(t *testing.T) {
	t.Parallel()
	dir := vault(t, map[string]string{"End.md": "# End\n\n![red](red.png)"}, map[string][]byte{"red.png": flag(64, 32)})
	tm := open(t, dir, "End.md", harness.Launch{})
	s, reds := waitForPicture(t, tm, rigColor(red), rigColor(red), 64*8)
	_, y := linkAt(t, s, "![red](red.png)")
	if reds[0].y != y+1 {
		t.Fatalf("the picture on the last line starts on row %d, want %d", reds[0].y, y+1)
	}
	if s.Contains("· 64×32 png") {
		t.Fatalf("the viewer is open before the double click:\n%s", s.Text())
	}
	tm.DoubleClick(reds[10].x, reds[10].y)
	s = tm.WaitFor("red.png · 64×32 png")
	if blues := halfBlocks(s, rigColor(blue), rigColor(blue)); len(blues) < 64*8 {
		t.Fatalf("the viewer shows %d blue cells, want at least the whole 64x32 picture:\n%s", len(blues), s.Text())
	}
	tm.SnapshotPNG("viewer")
	tm.Press("esc")
	tm.WaitGone("red.png · 64×32 png")
	tm.Press("ctrl+end")
	runCommand(tm, "View Image")
	tm.WaitFor("red.png · 64×32 png")
	tm.Press("esc")
	tm.WaitGone("red.png · 64×32 png")
	harness.Quit(t, tm)
}

func TestAProblemHidesWhileTheCaretIsOnItsLinkAndReturnsWhenItLeaves(t *testing.T) {
	t.Parallel()
	dir := vault(t, map[string]string{"Gone.md": "# Gone\n\n![x](gone.png)\n\nafter\n"}, nil)
	tm := open(t, dir, "Gone.md", harness.Launch{})
	tm.WaitFor("not found: gone.png")
	tm.Press("down", "down")
	tm.WaitFor("Ln 3, Col 1")
	tm.WaitGone("not found: gone.png")
	tm.Press("down")
	tm.WaitFor("not found: gone.png")
	harness.Quit(t, tm)
}
