package deck

import (
	"bytes"
	"fmt"
	"image/color"
	"image/png"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"mdoffice/e2e/harness"
	"mdoffice/e2e/rig"
)

func qa7Rows(s *rig.Screen, r, g, b int) map[int]bool {
	rows := map[int]bool{}
	cols, height := s.Size()
	for y := 0; y < height; y++ {
		for x := 0; x < cols; x++ {
			c := s.Cell(x, y)
			if near(c.Bg, r, g, b) || near(c.Fg, r, g, b) {
				rows[y] = true
			}
		}
	}
	return rows
}

func qa7Shared(a, b map[int]bool) bool {
	for y := range a {
		if b[y] {
			return true
		}
	}
	return false
}

func TestQA7PicturesSharingAParagraphStandSideBySideWhenTheyFitAndStackWhenNot(t *testing.T) {
	t.Parallel()
	solid := func(c color.NRGBA) string {
		return encoded(t, func(b *bytes.Buffer) error { return png.Encode(b, square(c)) })
	}
	src := "# Pictures\n\n---\n\n## Pair\n\n![Red](red.png) ![Blue](blue.png)\n"
	files := map[string]string{"p.md": src, "red.png": solid(color.NRGBA{R: 0xE0, A: 0xFF}), "blue.png": solid(color.NRGBA{B: 0xE0, A: 0xFF})}
	for _, c := range []struct {
		cols, rows int
		side       bool
	}{{120, 40, true}, {30, 40, false}} {
		tm := start(t, launch{files: files, open: "p.md", cols: c.cols, rows: c.rows})
		tm.WaitFor("# Pictures")
		present(tm, 2)
		tm.Press("right")
		s := tm.WaitForFunc("both pictures drawn", func(s *rig.Screen) bool {
			return len(qa7Rows(s, 0xE0, 0, 0)) > 0 && len(qa7Rows(s, 0, 0, 0xE0)) > 0 && !s.Contains("loading")
		})
		if got := qa7Shared(qa7Rows(s, 0xE0, 0, 0), qa7Rows(s, 0, 0, 0xE0)); got != c.side {
			t.Fatalf("%dx%d: side by side = %v, want %v:\n%s", c.cols, c.rows, got, c.side, s.Text())
		}
		tm.Press("esc")
		quit(t, tm)
	}
}

func TestQA7ExportedPicturesShareARowAndSmallOnesAreNotTiny(t *testing.T) {
	t.Parallel()
	src := "# Gallery\n\n![One](a.png) ![Two](b.png)\n\n---\n\n![Icon](i.png)\n"
	tm := start(t, launch{files: map[string]string{"g.md": src}})
	tm.WaitFor("# Gallery")
	runPalette(tm, "export to html", "Deck: Export to HTML")
	tm.WaitFor("Exported 2 slides to exports/g.html")
	out := harness.ReadFile(t, filepath.Join(tm.Dir(), "exports", "g.html"))
	row := strings.Index(out, `<div class="pictures`)
	end := strings.Index(out[max(row, 0):], "</div>")
	if row < 0 || end < 0 || !strings.Contains(out[row:row+end], `<figure><img src="a.png" alt="One">`) || !strings.Contains(out[row:row+end], `<figure><img src="b.png" alt="Two">`) {
		t.Fatalf("the two pictures are not laid out in one row:\n%s", out)
	}
	for _, want := range []string{".pictures{display:flex;flex-wrap:wrap", "min-height:4em", "image-rendering:pixelated"} {
		if !strings.Contains(out, want) {
			t.Fatalf("exported HTML lacks %q", want)
		}
	}
	quit(t, tm)
}

func TestQA7NotesScrollWithBracketsShiftArrowsOrAfterClickingThem(t *testing.T) {
	t.Parallel()
	var notes, bullets strings.Builder
	for i := 1; i <= 20; i++ {
		fmt.Fprintf(&notes, "note line %d.\n", i)
	}
	for i := 1; i <= 30; i++ {
		fmt.Fprintf(&bullets, "- bullet %d\n", i)
	}
	src := "# Opening\n\n" + bullets.String() + "\n<!-- notes: " + notes.String() + "-->\n\n---\n\n## Next one\n"
	for _, key := range []string{"]", "shift+down", "click"} {
		tm := start(t, launch{files: map[string]string{"n.md": src}, config: autosaveOff, cols: 80, rows: 24})
		tm.WaitFor("# Opening")
		present(tm, 2)
		tm.Press("n")
		s := tm.WaitFor("note line 1.")
		if key == "click" {
			x, y := find(t, s, "note line 3.")
			tm.Click(x, y)
			tm.Press("down")
		} else {
			tm.Press(key)
		}
		s = tm.WaitGone("note line 1.")
		if !s.Contains("1 / 2") || !s.Contains("bullet 1") {
			t.Fatalf("%s scrolls the notes, not the slide:\n%s", key, s.Text())
		}
		tm.Press("esc")
		quit(t, tm)
	}
}

func TestQA7TheUnderlineFixIsOfferedOnlyWhereThereIsAnUnderline(t *testing.T) {
	t.Parallel()
	src := "# Title\n\nIntro text\n---\n## Second\n\nbody\n"
	tm := start(t, launch{files: map[string]string{"two.md": src}, config: autosaveOff, cols: 100, rows: 20})
	tm.WaitFor("heading underline, not a slide break")
	goToLine(tm, 7)
	tm.Press("f1")
	tm.WaitFor("Type a command")
	tm.Type("underline into slide")
	tm.ExpectNoText("Turn Heading Underline", 500*time.Millisecond)
	tm.Press("esc")
	tm.WaitGone("Type a command")
	goToLine(tm, 3)
	runPalette(tm, "underline into slide", "Deck: Turn Heading Underline into Slide Break")
	tm.WaitGone("heading underline, not a slide break")
	quitDiscarding(t, tm, "two.md")
}
