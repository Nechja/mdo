package deck

import (
	"bytes"
	"image"
	"image/color"
	"image/gif"
	"image/jpeg"
	"image/png"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"mdoffice/e2e/harness"
	"mdoffice/e2e/rig"
)

func TestQA5TypingTheHeadingMarksOverANewSlideTitleKeepsOneHeading(t *testing.T) {
	t.Parallel()
	tm := startOps(t, launch{})
	tm.Press("alt+shift+n")
	tm.WaitFor("Added slide 2")
	tm.Type("## Results")
	tm.WaitFor("Slide 2 · Results")
	expectOps(t, tm, strings.Replace(afterNewSlide, "## New slide", "## Results", 1), "typing ## over the new slide title")
	tm.Press("ctrl+z")
	tm.WaitGone("Slide 2 · Results")
	tm.Press("ctrl+z")
	tm.WaitFor("## New slide")
	expectOps(t, tm, afterNewSlide, "undo word by word brings the placeholder back")
	tm.Press("ctrl+z")
	tm.WaitFor("Slide 1/3")

	goToLine(tm, 15)
	tm.Press("alt+shift+n")
	tm.WaitFor("Slide 4/4")
	tm.Type("# Big finish")
	tm.WaitFor("Slide 4 · Big finish")
	expectOps(t, tm, opsSource+"\n---\n\n# Big finish\n", "typing a level one heading over the title")

	tm.Press("alt+shift+n")
	tm.WaitFor("Slide 5/5")
	tm.Type("Plain")
	tm.WaitFor("Slide 5 · Plain")
	tm.Press("home")
	tm.Type("#")
	expectOps(t, tm, opsSource+"\n---\n\n# Big finish\n\n---\n\n### Plain\n", "a # typed later is ordinary text")
	quit(t, tm)
}

func TestQA5SlideCommandsThatRewriteSlidesNeedADeckInWriteOrDeck(t *testing.T) {
	t.Parallel()
	note := "# Solo\n\ntext\n\n| A | B |\n|---|---|\n| 1 | 2 |\n"
	tm := start(t, launch{files: map[string]string{"solo.md": note}})
	tm.WaitFor("# Solo")
	commands := func(where string) *rig.Screen {
		tm.Press("f1")
		tm.WaitFor("Type a command")
		tm.Type("slide")
		s := tm.WaitFor("Deck: Slide Overview")
		tm.Press("esc")
		tm.WaitGone("Type a command")
		for _, name := range []string{"Deck: Duplicate Slide", "Deck: Delete Slide", "Deck: Move Slide Up", "Deck: Move Slide Down"} {
			if s.Contains(name) {
				t.Fatalf("%s offers %q on a note that is not a deck:\n%s", where, name, s.Text())
			}
		}
		return s
	}
	if s := commands("Write"); !s.Contains("Deck: New Slide") {
		t.Fatalf("New Slide starts a deck from a note in Write:\n%s", s.Text())
	}
	goToLine(tm, 7)
	tm.Press("alt+a")
	tm.WaitFor("Cell A2")
	if s := commands("the Mathlines grid"); s.Contains("Deck: New Slide") {
		t.Fatalf("the grid must not offer New Slide:\n%s", s.Text())
	}
	tm.Press("alt+shift+n")
	tm.Press("ctrl+e")
	tm.WaitFor("| 1 | 2 |")
	tm.Press("ctrl+s")
	waitFile(t, tm.Dir()+"/solo.md", note, "slide keys in the grid leave the note alone")
	quit(t, tm)
}

func square(c color.Color) image.Image {
	img := image.NewNRGBA(image.Rect(0, 0, 12, 8))
	for y := 0; y < 8; y++ {
		for x := 0; x < 12; x++ {
			img.Set(x, y, c)
		}
	}
	return img
}

func encoded(t testing.TB, encode func(*bytes.Buffer) error) string {
	t.Helper()
	var out bytes.Buffer
	if err := encode(&out); err != nil {
		t.Fatal(err)
	}
	return out.String()
}

func redSquarePNG(t testing.TB) string {
	return encoded(t, func(b *bytes.Buffer) error {
		return png.Encode(b, square(color.NRGBA{R: 0xE4, G: 0x03, B: 0x03, A: 0xFF}))
	})
}

func near(c rig.Color, r, g, b int) bool {
	d := func(x uint8, y int) bool { return int(x)-y < 40 && y-int(x) < 40 }
	return !c.Default && d(c.R, r) && d(c.G, g) && d(c.B, b)
}

func TestQA5PicturesShowWhilePresentingAndMissingOnesSayWhy(t *testing.T) {
	t.Parallel()
	talk := "# Pictures\n\n---\n\n## Local\n\n![Our logo](img/logo.png)\n\n---\n\n## Missing\n\n![Team photo](photo.png)\n\n---\n\n## Web\n\n![Chart](https://example.com/chart.png)\n\n---\n\n## Photo\n\n![Sky](sky.jpg)\n\n---\n\n## Animation\n\n![Leaf](leaf.gif)\n\n---\n\n## Drawing\n\n![Plan](plan.svg)\n"
	files := map[string]string{
		"pics.md": talk, "img/logo.png": redSquarePNG(t),
		"sky.jpg":  encoded(t, func(b *bytes.Buffer) error { return jpeg.Encode(b, square(color.NRGBA{B: 0xF0, A: 0xFF}), nil) }),
		"leaf.gif": encoded(t, func(b *bytes.Buffer) error { return gif.Encode(b, square(color.NRGBA{G: 0xC0, A: 0xFF}), nil) }),
		"plan.svg": "<svg xmlns=\"http://www.w3.org/2000/svg\"/>",
	}
	tm := start(t, launch{files: files, open: "pics.md"})
	tm.WaitFor("# Pictures")
	present(tm, 7)
	tm.Press("right")
	s := tm.WaitFor("Our logo")
	red := rig.Hex("#E40303")
	if !screenHas(s, func(c rig.Cell) bool { return c.Bg == red || c.Fg == red }) {
		t.Fatalf("the local PNG is drawn on the slide:\n%s", s.Text())
	}
	tm.SnapshotPNG("local-picture")
	tm.Press("right")
	s = tm.WaitFor("photo.png · not found")
	tm.SnapshotPNG("missing-picture")
	if !s.Contains("Team photo") || !s.Contains("╭") {
		t.Fatalf("a missing picture shows a box with its alt text:\n%s", s.Text())
	}
	tm.Press("right")
	tm.WaitFor("chart.png · web image")
	for _, c := range []struct {
		alt     string
		r, g, b int
	}{{"Sky", 0, 0, 0xF0}, {"Leaf", 0, 0xC0, 0}} {
		tm.Press("right")
		tm.WaitFor(c.alt)
		tm.WaitForFunc(c.alt+" drawn in its colour", func(s *rig.Screen) bool {
			return screenHas(s, func(cell rig.Cell) bool { return near(cell.Bg, c.r, c.g, c.b) || near(cell.Fg, c.r, c.g, c.b) })
		})
	}
	tm.Press("right")
	tm.WaitFor("plan.svg · only PNG, JPEG and GIF pictures show here")
	tm.Press("esc")
	tm.WaitFor("Slide 7/7")
	quit(t, tm)
}

func TestQA5AwkwardDecksPresentAndExport(t *testing.T) {
	t.Parallel()
	nested := "# Deep\n\n"
	for i := 0; i < 10; i++ {
		nested += strings.Repeat("  ", i) + "- level " + strconv.Itoa(i+1) + "\n"
	}
	notes := "## Notes\n\nshort\n\n<!-- notes: first words. " + strings.Repeat("A long speaker note sentence. ", 120) + "last words. -->\n"
	files := map[string]string{
		"front.md":  "---\ntitle: Only front matter\ndeck: true\n---\n",
		"dashes.md": "---\n\n---\n\n---\n\n---\n",
		"mixed.md":  nested + "\n---\n\n" + notes + "\n---\n\n# Ünïcødé 日本語 🎉 Ωmega\n",
	}
	for _, c := range []struct {
		name, first string
		slides      int
	}{{"front.md", "Empty slide", 1}, {"dashes.md", "Empty slide", 3}, {"mixed.md", "level 10", 3}} {
		tm := start(t, launch{files: map[string]string{c.name: files[c.name]}, open: c.name, cols: 80, rows: 24})
		tm.WaitFor(c.name)
		present(tm, c.slides)
		tm.WaitFor(c.first)
		if c.name == "mixed.md" {
			tm.Press("right")
			tm.WaitFor("2 / 3")
			tm.Press("n")
			tm.WaitFor("first words.")
			for i := 0; i < 120; i++ {
				tm.Press("down")
			}
			tm.WaitFor("last words.")
			tm.WaitGone("first words.")
			tm.Press("n", "right")
			s := tm.WaitFor("3 / 3")
			if !s.Contains("日本語") || !s.Contains("Ωmega") {
				t.Fatalf("a title the block font cannot draw still shows in full:\n%s", s.Text())
			}
		}
		tm.Press("esc")
		tm.WaitGone(" / " + strconv.Itoa(c.slides))
		runPalette(tm, "export to html", "Deck: Export to HTML")
		html := strings.TrimSuffix(c.name, ".md") + ".html"
		tm.WaitFor("Exported " + strconv.Itoa(c.slides) + " slide")
		if data := harness.ReadFile(t, filepath.Join(tm.Dir(), "exports", html)); strings.Count(data, "<section") < c.slides {
			t.Fatalf("%s holds fewer than %d slides", html, c.slides)
		}
		tm.Close()
	}
}
