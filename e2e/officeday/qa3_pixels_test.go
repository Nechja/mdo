package officeday_test

import (
	"encoding/base64"
	"encoding/binary"
	"path/filepath"
	"strings"
	"testing"

	"mdoffice/e2e/harness"
	"mdoffice/e2e/rig"
)

func newDrawing(t testing.TB, tm *rig.Term, size string) geometry {
	t.Helper()
	palette(tm, "insert drawing", "Insert Drawing…")
	tm.WaitFor("Canvas size in pixels")
	tm.Press("ctrl+a")
	tm.Type(size)
	tm.Press("enter")
	tm.WaitFor("Classic 16 colours")
	tm.Press("down", "enter")
	tm.WaitFor(strings.Replace(size, "x", "×", 1) + " px")
	return locate(t, tm)
}

func pngSize(t testing.TB, path string) (int, int) {
	t.Helper()
	data := harness.ReadFile(t, path)
	if len(data) < 24 || data[1:4] != "PNG" {
		t.Fatalf("%s is not a PNG", path)
	}
	return int(binary.BigEndian.Uint32([]byte(data[16:20]))), int(binary.BigEndian.Uint32([]byte(data[20:24])))
}

func TestQA3IconDrawnWithTheMouseExportedAndEmbeddedInANoteAndASlide(t *testing.T) {
	t.Parallel()
	tm := start(t, day{files: map[string]string{"Icon.md": "# Icon\n\n"}, open: "Icon.md"})
	tm.WaitFor("# Icon")
	tm.Press("ctrl+end")
	g := newDrawing(t, tm, "16x16")
	black := rig.Hex("#000000")

	tm.Press("r")
	tm.WaitFor("Rectangle  X")
	dragPixels(tm, g, rig.MouseLeft, 1, 1, 14, 14)
	expectPixel(t, tm, g, 14, 14, black)
	tm.Press(".")
	tm.WaitFor("Left      d dark")
	tm.Press("f")
	clickPixel(tm, g, 5, 5)
	expectPixel(t, tm, g, 5, 5, rig.Hex("#404040"))
	tm.Press("ctrl+z")
	tm.MouseMove(g.viewX+40, g.viewY)
	tm.WaitForFunc("the fill to be undone", func(s *rig.Screen) bool {
		x, y := g.probe(5, 5)
		return s.Cell(x, y).Bg != rig.Hex("#404040")
	})
	expectPixel(t, tm, g, 1, 1, black)

	tm.Press("i")
	clickPixel(tm, g, 1, 1)
	tm.WaitFor("k black")
	tm.Press("o")
	dragPixels(tm, g, rig.MouseLeft, 4, 4, 11, 11)
	expectPixel(t, tm, g, 4, 7, black)
	tm.Press("p")
	dragPixels(tm, g, rig.MouseLeft, 3, 8, 12, 8)
	expectPixel(t, tm, g, 12, 8, black)

	tm.Press("O")
	tm.WaitFor("Scale: how many image pixels per drawing pixel")
	tm.Press("enter")
	tm.WaitFor("Exported Icon.png")
	if w, h := pngSize(t, filepath.Join(tm.Dir(), "Icon.png")); w != 128 || h != 128 {
		t.Fatalf("Icon.png is %dx%d, want 128x128", w, h)
	}

	tm.Press("esc")
	tm.WaitFor("```pixels  16×16")
	tm.Press("ctrl+end")
	tm.Type("\n![Icon](Icon.png)\n\n---\n\n## Slide with the icon\n\n![Icon](Icon.png)\n")
	tm.Press("ctrl+s")
	tm.WaitFor("Saved Icon.md")
	note := harness.ReadFile(t, filepath.Join(tm.Dir(), "Icon.md"))
	for _, want := range []string{".k..k......k..k.\n.k.kkkkkkkkkk.k.\n", "\n.kkkkkkkkkkkkkk.\n", "![Icon](Icon.png)"} {
		if !strings.Contains(note, want) {
			t.Fatalf("Icon.md lacks %q:\n%s", want, note)
		}
	}
	palette(tm, "export to html", "Deck: Export to HTML")
	tm.WaitFor("Exported 2 slides to exports/Icon.html")
	tm.WaitFor("Open or Copy Path")
	embedded := `<img src="data:image/png;base64,` + base64.StdEncoding.EncodeToString([]byte(harness.ReadFile(t, filepath.Join(tm.Dir(), "Icon.png")))) + `" alt="Icon">`
	if html := harness.ReadFile(t, filepath.Join(tm.Dir(), "exports", "Icon.html")); !strings.Contains(html, embedded) {
		t.Fatalf("the slide does not carry the exported icon inside the HTML")
	}
	harness.Quit(t, tm)
}

func TestQA3SpriteOnALargerCanvasKeepsStrokesAndUndoesThemOneAtATime(t *testing.T) {
	t.Parallel()
	tm := start(t, day{files: map[string]string{"Sprite.md": "# Sprite\n\n"}, open: "Sprite.md", rows: 48})
	tm.WaitFor("# Sprite")
	tm.Press("ctrl+end")
	g := newDrawing(t, tm, "32x32")
	black := rig.Hex("#000000")
	tm.Press("l")
	dragPixels(tm, g, rig.MouseLeft, 0, 0, 31, 31)
	expectPixel(t, tm, g, 31, 31, black)
	tm.Press("p")
	dragPixels(tm, g, rig.MouseLeft, 0, 31, 10, 31)
	expectPixel(t, tm, g, 10, 31, black)
	tm.Press("ctrl+z")
	tm.MouseMove(g.viewX+40, g.viewY)
	tm.WaitForFunc("only the pencil stroke to be undone", func(s *rig.Screen) bool {
		x, y := g.probe(10, 31)
		return s.Cell(x, y).Bg != black
	})
	expectPixel(t, tm, g, 31, 31, black)
	tm.Press("ctrl+y")
	expectPixel(t, tm, g, 10, 31, black)
	tm.Press("ctrl+s")
	tm.WaitFor("Saved Sprite.md")
	sprite := harness.ReadFile(t, filepath.Join(tm.Dir(), "Sprite.md"))
	if !strings.Contains(sprite, "\nkkkkkkkkkkk....................k\n```") {
		t.Fatalf("the sprite's last row is wrong:\n%s", sprite)
	}
	harness.Quit(t, tm)
}
