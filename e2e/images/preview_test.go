package images

import (
	"strings"
	"testing"

	"mdoffice/e2e/harness"
	"mdoffice/e2e/rig"
	"mdoffice/internal/core/theme"
)

const previewGap = 2

const tripNote = "# Trip\n\n![red](red.png)\n\nWe went north.\nIt rained.\n\n- tent\n- stove\n- map\n- boots\n\nThe end.\n"

func TestWritePaintsALinkedPictureBesideTheLinkInItsOwnColours(t *testing.T) {
	t.Parallel()
	dir := vault(t, map[string]string{"Trip.md": tripNote}, map[string][]byte{"red.png": flag(32, 16)})
	tm := open(t, dir, "Trip.md", harness.Launch{})
	s, reds := waitForPicture(t, tm, rigColor(red), rigColor(red), 32*4)
	blues := halfBlocks(s, rigColor(blue), rigColor(blue))
	if len(blues) != 32*4 {
		t.Fatalf("found %d blue cells, want %d:\n%s", len(blues), 32*4, s.Dump())
	}
	link := lineOf(s, "![red](red.png)")
	if reds[0].y != link {
		t.Fatalf("the picture starts on row %d, the link is on row %d", reds[0].y, link)
	}
	x, _, _ := s.Find("![red](red.png)")
	if reds[0].x <= x+len("![red](red.png)") {
		t.Fatalf("the picture covers the link text at column %d", reds[0].x)
	}
	if blues[len(blues)-1].y != link+7 {
		t.Fatalf("the picture ends on row %d, want %d", blues[len(blues)-1].y, link+7)
	}
	if !strings.Contains(s.Line(link+2), "We went north.") {
		t.Fatalf("the text beside the picture moved:\n%s", s.Text())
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
				c := s.Cell(x+len("![ball](ball.png)")+previewGap, y)
				return c.Content == "▀" && c.Fg == paper && c.Bg == paper
			})
			x, y, _ := s.Find("![ball](ball.png)")
			left := x + len("![ball](ball.png)") + previewGap
			if c := s.Cell(left+11, y+5); c.Content != "▀" || c.Fg == paper || c.Bg == paper {
				t.Fatalf("the middle of the ball is not painted: %+v", c)
			}
			tm.SnapshotPNG(name)
			harness.Quit(t, tm)
		})
	}
}

func TestAMissingPictureShowsAPlaceholderWithItsPath(t *testing.T) {
	t.Parallel()
	note := "# Gone\n\n![a lost cat](pics/cat.png)\n\none\ntwo\nthree\nfour\n"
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
	note := "```\n![red](red.png)\n```\n\nInline `![red](red.png)` code.\n\n![blue](red.png)\n\na\nb\nc\nd\ne\nf\ng\nh\n"
	dir := vault(t, map[string]string{"Code.md": note}, map[string][]byte{"red.png": flag(32, 16)})
	tm := open(t, dir, "Code.md", harness.Launch{})
	s, reds := waitForPicture(t, tm, rigColor(red), rigColor(red), 32*4)
	if link := lineOf(s, "![blue](red.png)"); reds[0].y != link {
		t.Fatalf("the picture is on row %d, want the real link on row %d:\n%s", reds[0].y, link, s.Text())
	}
	if got := len(reds); got != 32*4 {
		t.Fatalf("%d red cells: a picture in code was drawn", got)
	}
	harness.Quit(t, tm)
}

func TestAPictureAtTheEndOfANoteNamesItselfAndViewImageShowsItWhole(t *testing.T) {
	t.Parallel()
	dir := vault(t, map[string]string{"End.md": "# End\n\n![red](red.png)\n"}, map[string][]byte{"red.png": flag(64, 32)})
	tm := open(t, dir, "End.md", harness.Launch{})
	tm.WaitFor("red.png 64×32 png")
	tm.Press("down", "down")
	runCommand(tm, "View Image")
	s, _ := waitForPicture(t, tm, rigColor(red), rigColor(red), 64*8)
	if blues := halfBlocks(s, rigColor(blue), rigColor(blue)); len(blues) != 64*8 {
		t.Fatalf("the viewer shows %d blue cells, want the whole 64x32 picture:\n%s", len(blues), s.Text())
	}
	if !s.Contains("red.png · 64×32 png") {
		t.Fatalf("the viewer has no title:\n%s", s.Text())
	}
	tm.SnapshotPNG("viewer")
	tm.Press("esc")
	tm.WaitForFunc("the viewer closed", func(s *rig.Screen) bool { return len(halfBlocks(s, rigColor(red), rigColor(red))) == 0 })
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

func TestAPictureStopsBeforeAFencedBlock(t *testing.T) {
	t.Parallel()
	note := "![red](red.png)\n\n```\ncode\n```\n\nmore\nlines\nhere\n"
	dir := vault(t, map[string]string{"Fence.md": note}, map[string][]byte{"red.png": flag(16, 8)})
	tm := open(t, dir, "Fence.md", harness.Launch{})
	s := tm.WaitFor("red.png 16×8 png")
	if len(halfBlocks(s, rigColor(red), rigColor(red))) > 0 {
		t.Fatalf("the picture was drawn beside the fenced code:\n%s", s.Text())
	}
	harness.Quit(t, tm)
}
