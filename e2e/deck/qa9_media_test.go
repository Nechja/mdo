package deck

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"path/filepath"
	"strings"
	"testing"

	"mdoffice/e2e/harness"
	"mdoffice/e2e/rig"
)

func qa9Picture(t *testing.T) string {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, 64, 32))
	for y := 0; y < 32; y++ {
		for x := 0; x < 64; x++ {
			c := color.RGBA{R: 0xe0, G: 0x10, B: 0x10, A: 0xff}
			if x >= 32 {
				c = color.RGBA{R: 0x10, G: 0x30, B: 0xf0, A: 0xff}
			}
			img.Set(x, y, c)
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	return buf.String()
}

func qa9Count(s *rig.Screen, want func(rig.Color) bool) int {
	n := 0
	w, h := s.Size()
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			c := s.Cell(x, y)
			if want(c.Fg) || want(c.Bg) {
				n++
			}
		}
	}
	return n
}

const qa9MediaDeck = "---\ndeck:\n  footer: media\n---\n<!-- layout: image-left -->\n## Real picture\n\nred meets blue\n\n![Two halves](halves.png)\n\n---\n## Flow\n\n```mermaid\nflowchart LR\n  A[Write it] --> B[Show it]\n```\n\n---\n## Lost\n\n![Gone](missing.png)\n"

func TestQA9PicturesAndDiagramsShowOnSlides(t *testing.T) {
	t.Parallel()
	tm := start(t, launch{cols: 120, rows: 36, files: map[string]string{"media.md": qa9MediaDeck, "halves.png": qa9Picture(t)}, open: "media.md"})
	tm.WaitFor("## Real picture")
	present(tm, 3)
	s := qa9PictureShown(tm)
	red := qa9Count(s, func(c rig.Color) bool { return c.R > 0xc0 && c.G < 0x40 && c.B < 0x40 })
	blue := qa9Count(s, func(c rig.Color) bool { return c.B > 0xc0 && c.R < 0x40 && c.G < 0x60 })
	if red < 40 || blue < 40 {
		t.Fatalf("the picture did not paint its halves (red %d, blue %d cells):\n%s", red, blue, s.Text())
	}
	rx, _, _ := s.Find("red meets blue")
	if rx < 40 {
		t.Fatalf("image-left should put the text beside the picture, found it at column %d", rx)
	}
	tm.Press("right")
	s = tm.WaitFor("2 / 3")
	if !s.Contains("Write it") || !s.Contains("Show it") || s.Contains("flowchart LR") {
		t.Fatalf("the mermaid block should render as a diagram, not as source:\n%s", s.Text())
	}
	tm.Press("right")
	s = tm.WaitFor("3 / 3")
	if !s.Contains("missing.png") || !s.Contains("not found") {
		t.Fatalf("a missing picture should leave a friendly placeholder:\n%s", s.Text())
	}
	tm.Press("esc")
	tm.WaitFor("Slide 3/3")
	runPalette(tm, "export to html", "Deck: Export to HTML")
	tm.WaitFor("Exported 3 slides to exports/media.html")
	out := harness.ReadFile(t, filepath.Join(tm.Dir(), "exports", "media.html"))
	if !strings.Contains(out, `<img src="data:image/png;base64,`) {
		t.Fatalf("the exported HTML should embed the picture as a data URI")
	}
	if !strings.Contains(out, `<figure class="diagram"`) || !strings.Contains(out, "<svg") || !strings.Contains(out, "Write it") {
		t.Fatalf("the exported HTML should carry the diagram as SVG")
	}
	quit(t, tm)
}

func qa9PictureShown(tm *rig.Term) *rig.Screen {
	return tm.WaitForFunc("the picture to finish loading", func(s *rig.Screen) bool {
		l, r := qa9PictureSpan(s)
		return l >= 0 && r-l > 8 && !s.Contains("loading")
	})
}

func qa9PictureSpan(s *rig.Screen) (left, right int) {
	paint := func(c rig.Color) bool {
		return c.R > 0xc0 && c.G < 0x40 && c.B < 0x40 || c.B > 0xc0 && c.R < 0x40 && c.G < 0x60
	}
	left, right = -1, -1
	w, h := s.Size()
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			if c := s.Cell(x, y); c.Content == "▀" && (paint(c.Fg) || paint(c.Bg)) {
				if left < 0 || x < left {
					left = x
				}
				right = max(right, x)
			}
		}
	}
	return left, right
}

func TestQA9PictureFillsTheSlideAndAWidthHintHalvesIt(t *testing.T) {
	t.Parallel()
	source := "## Full\n\n![Halves](halves.png)\n\n---\n## Half\n\n![Halves](halves.png){width=50%}\n"
	tm := start(t, launch{cols: 120, rows: 36, files: map[string]string{"sized.md": source, "halves.png": qa9Picture(t)}, open: "sized.md"})
	tm.WaitFor("## Full")
	present(tm, 2)
	s := qa9PictureShown(tm)
	fl, fr := qa9PictureSpan(s)
	full := fr - fl + 1
	if fl < 0 || full < 60 {
		t.Fatalf("a small picture should grow to fill the slide, it spans %d columns:\n%s", full, s.Text())
	}
	mid := (fl + fr) / 2
	redLeft, blueRight := 0, 0
	w, h := s.Size()
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			c := s.Cell(x, y).Bg
			if c.R > 0xc0 && c.G < 0x40 && c.B < 0x40 && x < mid {
				redLeft++
			}
			if c.B > 0xc0 && c.R < 0x40 && x > mid {
				blueRight++
			}
		}
	}
	if redLeft == 0 || blueRight == 0 {
		t.Fatalf("red should sit left of blue (red-left %d, blue-right %d)", redLeft, blueRight)
	}
	tm.Press("right")
	tm.WaitFor("2 / 2")
	s = qa9PictureShown(tm)
	hl, hr := qa9PictureSpan(s)
	half := hr - hl + 1
	if hl < 0 || half*10 < full*4 || half*10 > full*6 {
		t.Fatalf("{width=50%%} should halve the picture: full %d columns, hinted %d:\n%s", full, half, s.Text())
	}
	tm.Press("esc")
	quit(t, tm)
}
