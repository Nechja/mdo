package deck

import (
	"bytes"
	"fmt"
	"image/color"
	"image/png"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"mdoffice/e2e/harness"
	"mdoffice/e2e/rig"
)

func TestQA6AnUnderlineThatIsTheOnlyBreakOfATwoSlideDeckIsFlaggedAndFixedInOneStep(t *testing.T) {
	t.Parallel()
	src := "# Title\n\nIntro text\n---\n## Second\n\nbody\n"
	tm := start(t, launch{files: map[string]string{"two.md": src}, config: autosaveOff, cols: 100, rows: 20})
	tm.WaitFor("# Title")
	tm.WaitFor("heading underline, not a slide break")
	goToLine(tm, 3)
	runPalette(tm, "underline into slide", "Deck: Turn Heading Underline into Slide Break")
	tm.WaitFor("Slide 2 now starts after this line")
	tm.WaitGone("heading underline, not a slide break")
	tm.WaitFor("Slide 2 · Second")
	save(tm, "two.md")
	if got := harness.ReadFile(t, filepath.Join(tm.Dir(), "two.md")); got != "# Title\n\nIntro text\n\n---\n## Second\n\nbody\n" {
		t.Fatalf("the fix adds exactly one blank line above the dashes:\n%q", got)
	}
	quit(t, tm)
}

func TestQA6APlainNoteWithASetextHeadingIsNotFlagged(t *testing.T) {
	t.Parallel()
	src := "Shopping\n---\n\n- milk\n- eggs\n"
	tm := start(t, launch{files: map[string]string{"note.md": src}, config: autosaveOff, cols: 100, rows: 20})
	tm.WaitFor("- eggs")
	tm.ExpectNoText("not a slide break", 300*time.Millisecond)
	quit(t, tm)
}

func TestQA6PastingAHeadingOverTheNewSlideTitleKeepsOneHeading(t *testing.T) {
	t.Parallel()
	for _, kb := range []rig.Keyboard{rig.KeyboardLegacy, rig.KeyboardKitty} {
		tm := startOps(t, launch{config: autosaveOff, keyboard: kb})
		tm.Press("alt+shift+n")
		tm.WaitFor("Added slide 2")
		tm.Paste("## Pasted title")
		tm.WaitFor("Slide 2 · Pasted title")
		goToLine(tm, 1)
		tm.Press("shift+end")
		tm.WaitFor("5 selected")
		tm.Press("ctrl+c")
		tm.Press("alt+shift+n")
		tm.WaitFor("Added slide 2")
		tm.Press("ctrl+v")
		tm.WaitFor("Slide 2 · One")
		save(tm, opsName)
		got := readOps(t, tm)
		if strings.Contains(got, "## #") || !strings.Contains(got, "\n## Pasted title\n") || strings.Count(got, "\n# One\n") != 1 {
			t.Fatalf("a pasted heading replaces the placeholder heading:\n%s", got)
		}
		quit(t, tm)
	}
}

func TestQA6ClickingTheNotesMoreHintScrollsTheNotesInsteadOfLeavingTheSlide(t *testing.T) {
	t.Parallel()
	var notes strings.Builder
	for i := 1; i <= 20; i++ {
		fmt.Fprintf(&notes, "note line %d.\n", i)
	}
	src := "# Opening\n\n<!-- notes: " + notes.String() + "-->\n\n---\n\n## Next one\n"
	tm := start(t, launch{files: map[string]string{"n.md": src}, config: autosaveOff, cols: 80, rows: 24})
	tm.WaitFor("# Opening")
	present(tm, 2)
	tm.Press("n")
	s := tm.WaitFor("note line 1.")
	x, y := find(t, s, "▼ more")
	tm.Click(x+2, y)
	s = tm.WaitGone("note line 1.")
	if !s.Contains("1 / 2") || !s.Contains("note line 5.") {
		t.Fatalf("the click scrolls the notes and stays on the slide:\n%s", s.Text())
	}
	x, y = find(t, s, "▲")
	tm.Click(x, y)
	s = tm.WaitFor("note line 1.")
	if !s.Contains("1 / 2") {
		t.Fatalf("the up hint scrolls the notes back:\n%s", s.Text())
	}
	tm.Press("esc")
	tm.WaitFor("# Opening")
	quit(t, tm)
}

func TestQA6SeveralPicturesInOneParagraphAreAllDrawn(t *testing.T) {
	t.Parallel()
	solid := func(c color.NRGBA) string {
		return encoded(t, func(b *bytes.Buffer) error { return png.Encode(b, square(c)) })
	}
	src := "# Pictures\n\n---\n\n## Side by side\n\n![Red](red.png) ![Blue](blue.png)\n![Gone](gone.png)\n"
	files := map[string]string{"p.md": src, "red.png": solid(color.NRGBA{R: 0xE0, A: 0xFF}), "blue.png": solid(color.NRGBA{B: 0xE0, A: 0xFF})}
	tm := start(t, launch{files: files, open: "p.md", cols: 120, rows: 40})
	tm.WaitFor("# Pictures")
	present(tm, 2)
	tm.Press("right")
	tm.WaitFor("2 / 2")
	tm.WaitFor("gone.png · not found")
	for _, c := range []struct{ r, g, b int }{{0xE0, 0, 0}, {0, 0, 0xE0}} {
		tm.WaitForFunc(fmt.Sprintf("picture %v to be drawn", c), func(s *rig.Screen) bool {
			return screenHas(s, func(cell rig.Cell) bool { return near(cell.Bg, c.r, c.g, c.b) || near(cell.Fg, c.r, c.g, c.b) })
		})
	}
	quit(t, tm)
}

func TestQA6ATallSlideFitsItsOwnPDFPage(t *testing.T) {
	t.Parallel()
	chrome, pdftotext := chromePath(), ""
	if p, err := exec.LookPath("pdftotext"); err == nil {
		pdftotext = p
	}
	if chrome == "" || pdftotext == "" {
		t.Skip("needs Chrome and pdftotext")
	}
	var src strings.Builder
	src.WriteString("# Opening\n\n---\n\n## Everything we shipped this year\n\n")
	for i := 1; i <= 30; i++ {
		fmt.Fprintf(&src, "- shipped item %d\n", i)
	}
	src.WriteString("\n---\n\n## Closing words\n\nThanks.\n")
	tm := start(t, launch{files: map[string]string{"year.md": src.String()}})
	tm.WaitFor("# Opening")
	runPalette(tm, "slides to pdf", "Deck: Export Slides to PDF")
	tm.WaitFor("Exported 3 slides to exports/year.pdf", 90*time.Second)
	out, err := exec.Command(pdftotext, "-f", "2", "-l", "3", "-bbox", filepath.Join(tm.Dir(), "exports", "year.pdf"), "-").Output()
	if err != nil {
		t.Fatal(err)
	}
	pages := strings.Split(string(out), "<page ")
	if len(pages) != 3 {
		t.Fatalf("pages 2 and 3 are in the PDF:\n%s", out)
	}
	word := regexp.MustCompile(`yMin="([-\d.]+)" xMax="[-\d.]+" yMax="([-\d.]+)">([^<]*)<`)
	height := regexp.MustCompile(`height="([\d.]+)"`)
	inside := map[string]bool{}
	for i, page := range pages[1:] {
		var h float64
		fmt.Sscan(height.FindStringSubmatch(page)[1], &h)
		for _, w := range word.FindAllStringSubmatch(page, -1) {
			var top, bottom float64
			fmt.Sscan(w[1], &top)
			fmt.Sscan(w[2], &bottom)
			if i == 1 && w[3] == "shipped" {
				t.Fatalf("the tall slide's text is on the next page:\n%s", page)
			}
			if i == 0 && (top < 0 || bottom > h) {
				t.Fatalf("%q at y %.0f..%.0f runs off the %.0f-point page", w[3], top, bottom, h)
			}
			if i == 0 {
				inside[w[3]] = true
			}
		}
	}
	for _, want := range []string{"Everything", "1", "30"} {
		if !inside[want] {
			t.Fatalf("page 2 lacks %q", want)
		}
	}
	quit(t, tm)
}
