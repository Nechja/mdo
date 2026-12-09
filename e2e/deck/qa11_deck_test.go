package deck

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
)

const docstringDeck = "# One\n\n```python\ndef f():\n    \"\"\"\n    ```\n    example\n    ```\n    \"\"\"\n```\n\n---\n\n## Two\n\nbeta\n\n---\n\n## Three\n\ngamma\n"

func TestQA11DocstringFenceKeepsSlides(t *testing.T) {
	tm := start(t, launch{files: map[string]string{"py.md": docstringDeck}})
	tm.WaitFor("# One")
	tm.WaitFor("Slide 1/3")
	tm.Press("f5")
	tm.WaitFor("1 / 3")
}

func TestQA11DocstringDocExportAgrees(t *testing.T) {
	tm := start(t, launch{files: map[string]string{"py.md": docstringDeck}})
	tm.WaitFor("# One")
	runPalette(tm, "export as html", "Export as HTML")
	tm.WaitFor("Save to")
	tm.Press("enter")
	tm.WaitFor("Exported to")
	out := harness.ReadFile(t, filepath.Join(tm.Dir(), "exports", "py.html"))
	if !strings.Contains(out, `<h2 id="two">Two</h2>`) {
		t.Fatalf("doc export lost the heading:\n%s", out)
	}
}

func TestQA11AngleBracketPictureOnSlide(t *testing.T) {
	files := map[string]string{"deck.md": "# Pics\n\n![c](<my pic.png>)\n", "my pic.png": solidPNG(color.NRGBA{200, 10, 10, 255})}
	tm := start(t, launch{files: files, open: "deck.md"})
	tm.WaitFor("# Pics")
	tm.Press("f5")
	tm.WaitFor("1 / 1")
	s := tm.WaitStable(500 * time.Millisecond)
	if s.Contains("not found") {
		t.Fatalf("the slide cannot find <my pic.png>:\n%s", s.Dump())
	}
}

func TestQA11AngleBracketPictureDeckExport(t *testing.T) {
	files := map[string]string{"deck.md": "# Pics\n\n![c](<my pic.png>)\n", "my pic.png": solidPNG(color.NRGBA{200, 10, 10, 255})}
	tm := start(t, launch{files: files, open: "deck.md"})
	tm.WaitFor("# Pics")
	runPalette(tm, "export to html", "Deck: Export to HTML")
	tm.WaitFor("Exported 1 slide")
	out := harness.ReadFile(t, filepath.Join(tm.Dir(), "exports", "deck.html"))
	if !strings.Contains(out, `<img src="data:image/png;base64,`) {
		i := strings.Index(out, "<img")
		t.Fatalf("the in-vault picture was not embedded: %s", out[i:i+60])
	}
}

func TestQA11ReplacedPictureRefreshesInPresenter(t *testing.T) {
	files := map[string]string{"pic.md": "# Pic\n\n![logo](logo.png)\n", "logo.png": solidPNG(color.NRGBA{255, 0, 0, 255})}
	tm := start(t, launch{files: files, open: "pic.md"})
	tm.WaitFor("# Pic")
	has := func(c rig.Color) func(*rig.Screen) bool {
		return func(s *rig.Screen) bool { return screenHas(s, func(x rig.Cell) bool { return x.Fg == c }) }
	}
	red, green := rig.RGB(255, 0, 0), rig.RGB(0, 255, 0)
	tm.Press("f5")
	tm.WaitFor("1 / 1")
	tm.WaitForFunc("red picture", has(red))
	if err := os.WriteFile(filepath.Join(tm.Dir(), "logo.png"), []byte(solidPNG(color.NRGBA{0, 255, 0, 255})), 0o644); err != nil {
		t.Fatal(err)
	}
	tm.Press("esc")
	tm.WaitFor("# Pic")
	tm.WaitForFunc("green picture in Write", has(green), 8*time.Second)
	tm.Press("f5")
	tm.WaitFor("1 / 1")
	tm.WaitForFunc("green picture on the slide", has(green), 8*time.Second)
}

func gallery(n int) map[string]string {
	var sb strings.Builder
	sb.WriteString("# Gallery\n\n")
	files := map[string]string{}
	for i := range n {
		fmt.Fprintf(&sb, "![p%d](p%02d.png)\n\n", i, i)
		files[fmt.Sprintf("p%02d.png", i)] = solidPNG(color.NRGBA{uint8(i * 4), 100, 200, 255})
	}
	files["gal.md"] = sb.String()
	return files
}

func picturesSettle(t *testing.T, n int) {
	tm := start(t, launch{files: gallery(n), open: "gal.md"})
	tm.WaitFor("# Gallery")
	tm.Press("f5")
	tm.WaitFor("1 / 1")
	tm.WaitForFunc("every picture loaded", func(s *rig.Screen) bool { return !s.Contains("loading") }, 15*time.Second)
}

func TestQA11EightyPicturesSettle(t *testing.T) { picturesSettle(t, 80) }

func TestQA11WideTextStaysDuringTransition(t *testing.T) {
	for _, name := range []string{"wipe", "fade", "zoom", "dissolve", "slide-left"} {
		t.Run(name, func(t *testing.T) {
			src := "# Title\n\n---\n\n<!-- transition: " + name + " 2000ms -->\n\n## 日本語 Second\n\n- 中文 item one\n"
			tm := start(t, launch{files: map[string]string{"t.md": src}, motion: true, cols: 70, rows: 20})
			tm.WaitFor("Title")
			tm.Press("f5")
			tm.WaitFor("1 / 2")
			tm.WaitStable(300 * time.Millisecond)
			tm.Press("right")
			begin := time.Now()
			for time.Since(begin) < 2500*time.Millisecond {
				s := tm.Screen()
				if s.Contains("Second") && s.Contains("item one") && !s.Contains("日本語") {
					t.Fatalf("%v into %s: ASCII text drawn but the CJK beside it is blank:\n%s", time.Since(begin), name, s.Dump())
				}
				time.Sleep(20 * time.Millisecond)
			}
		})
	}
}

func TestQA11QuotedFenceDropsQuoteMarkers(t *testing.T) {
	tm := start(t, launch{files: map[string]string{"q.md": "# Q\n\n> ```\n> let x = 1\n> ```\n"}})
	tm.WaitFor("# Q")
	tm.Press("f5")
	tm.WaitFor("1 / 1")
	s := tm.WaitFor("let x = 1")
	if s.Contains("> let x = 1") {
		t.Fatalf("the quote marker is shown as code:\n%s", s.Dump())
	}
}

func TestQA11ReplaceFileDefaultIsSafe(t *testing.T) {
	files := map[string]string{"talk.md": "# T\n", "exports/talk.html": "<p>mine</p>\n"}
	tm := start(t, launch{files: files, open: "talk.md"})
	tm.WaitFor("# T")
	runPalette(tm, "export to html", "Deck: Export to HTML")
	tm.WaitFor("Replace File?")
	tm.Press("enter")
	tm.WaitGone("Replace File?")
	tm.WaitStable(500 * time.Millisecond)
	if got := harness.ReadFile(t, filepath.Join(tm.Dir(), "exports", "talk.html")); got != "<p>mine</p>\n" {
		t.Fatalf("Enter on Replace File? overwrote the foreign file")
	}
}
func outsidePicture(t *testing.T) string {
	outside := t.TempDir()
	path := filepath.Join(outside, "away.png")
	harness.WriteFile(t, path, solidPNG(color.NRGBA{10, 200, 10, 255}))
	return path
}

func TestQA11DeckExportCountsAPictureLeftOutOnce(t *testing.T) {
	away := outsidePicture(t)
	src := "# Twice\n\n![a](" + away + ")\n\n---\n\n## Again\n\n![b](" + away + ")\n"
	tm := start(t, launch{files: map[string]string{"deck.md": src}, open: "deck.md"})
	tm.WaitFor("# Twice")
	runPalette(tm, "export to html", "Deck: Export to HTML")
	s := tm.WaitFor("left")
	if !s.Contains("1 picture left") {
		t.Fatalf("one picture used twice should count once:\n%s", s.Dump())
	}
}

func TestQA11DocExportCountsAPictureLeftOutOnce(t *testing.T) {
	away := outsidePicture(t)
	src := "# Twice\n\n![a](" + away + ")\n\n![b](" + away + ")\n"
	tm := start(t, launch{files: map[string]string{"note.md": src}, open: "note.md"})
	tm.WaitFor("# Twice")
	runPalette(tm, "export as html", "Export as HTML")
	tm.WaitFor("Save to")
	tm.Press("enter")
	s := tm.WaitFor("left")
	if !s.Contains("1 picture left") {
		t.Fatalf("one picture used twice should count once:\n%s", s.Dump())
	}
}

func TestQA11OfflinePDFSaysWebPicturesWereNotLoaded(t *testing.T) {
	if chromePath() == "" {
		t.Skip("needs Chrome")
	}
	src := "# Web\n\n![w](http://127.0.0.1:9/w.png)\n"
	tm := start(t, launch{files: map[string]string{"web.md": src}, open: "web.md"})
	tm.WaitFor("# Web")
	runPalette(tm, "slides to pdf", "Deck: Export Slides to PDF")
	tm.WaitFor("eb pictures not loaded", 90*time.Second)
}

func solidPNG(c color.NRGBA) string {
	m := image.NewNRGBA(image.Rect(0, 0, 8, 8))
	for y := range 8 {
		for x := range 8 {
			m.SetNRGBA(x, y, c)
		}
	}
	var b bytes.Buffer
	if err := png.Encode(&b, m); err != nil {
		panic(err)
	}
	return b.String()
}

func TestQA11OfflineDocPDFSaysWebPicturesWereNotLoaded(t *testing.T) {
	if chromePath() == "" {
		t.Skip("needs Chrome")
	}
	src := "# Web\n\n![w](http://127.0.0.1:9/w.png)\n"
	tm := start(t, launch{files: map[string]string{"web.md": src}, open: "web.md"})
	tm.WaitFor("# Web")
	runPalette(tm, "export as pdf", "Export as PDF (via Browser)")
	tm.WaitFor("Save to")
	tm.Press("enter")
	tm.WaitFor("web pictures not", 90*time.Second)
}
