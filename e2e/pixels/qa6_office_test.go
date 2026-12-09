package pixels

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"mdoffice/e2e/harness"
	"mdoffice/e2e/rig"
)

func exportArt(t *testing.T, tm *rig.Term) []byte {
	t.Helper()
	tm.Press("O")
	tm.WaitFor("Scale: how many image pixels per drawing pixel")
	tm.Press("enter")
	s := tm.WaitForFunc("the export to finish or ask", func(s *rig.Screen) bool {
		return s.Contains("Exported Art.png") || s.Contains("Replace File?")
	})
	if s.Contains("Replace File?") {
		x, y := find(t, s, "Replace   ")
		tm.Click(x+1, y)
		tm.WaitFor("Exported Art.png")
	}
	data, err := os.ReadFile(filepath.Join(tm.Dir(), "Art.png"))
	if err != nil {
		t.Fatal(err)
	}
	tm.WaitGone("Exported Art.png")
	return data
}

func TestQA6ImportingAnExportedPNGGivesBackTheSameDrawingAndTheSameFile(t *testing.T) {
	t.Parallel()
	tm := openCanvas(t, artNote, harness.Launch{Cols: 120, Rows: 36, Config: "[autosave]\nmode = \"off\"\n"})
	first := exportArt(t, tm)
	tm.Press("I")
	tm.WaitFor("Path of a PNG, relative to the notes folder")
	tm.Type("Art.png")
	tm.Press("enter")
	s := tm.WaitFor("Target size in pixels")
	if !s.Contains("8x6") {
		t.Fatalf("an image exported at ×8 is offered back at its own pixel size:\n%s", s.Text())
	}
	tm.Press("enter")
	tm.WaitFor("The most colours the palette may get")
	tm.Press("enter")
	tm.WaitFor("Imported Art.png as 8×6")
	s = tm.WaitFor("r red")
	second := exportArt(t, tm)
	if !bytes.Equal(first, second) {
		t.Fatalf("export, import, export changed the PNG: %d bytes, then %d bytes", len(first), len(second))
	}
	tm.Press("esc")
	tm.WaitGone("Zoom ")
	tm.Press("ctrl+home")
	tm.Type("x")
	tm.WaitFor("x# Art")
	tm.Press("ctrl+s")
	tm.WaitGone("Art.md ●")
	if got := harness.ReadFile(t, artPath(tm)); got != "x"+artNote {
		t.Fatalf("the round trip renamed or reordered the colours:\n%s", got)
	}
	harness.Quit(t, tm)
}

func TestQA6InsertDrawingNeverSplitsACodeBlockTableListOrParagraph(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name, doc, line, before string
	}{
		{"code", "# Code\n\n```go\nfunc x() {\n}\n```\n\nAfter.\n", "4", "# Code\n\n```go\nfunc x() {\n}\n```\n\n"},
		{"table", "# T\n\n| a | b |\n|---|---|\n| 1 | 2 |\n| 3 | 4 |\n\nAfter.\n", "5", "# T\n\n| a | b |\n|---|---|\n| 1 | 2 |\n| 3 | 4 |\n\n"},
		{"list", "# L\n\n- one\n- two\n- three\n\nAfter.\n", "4", "# L\n\n- one\n- two\n- three\n\n"},
		{"paragraph", "# P\n\nfirst line\nsecond line\n\nAfter.\n", "3", "# P\n\nfirst line\nsecond line\n\n"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			dir := vaultWith(t, map[string]string{"Art.md": c.doc})
			tm := start(t, harness.Launch{Dir: dir, Args: []string{"Art.md"}, Cols: 120, Rows: 36, Config: "[autosave]\nmode = \"off\"\n"})
			tm.WaitFor("After.")
			tm.Press("ctrl+g")
			tm.WaitFor("Go to Line")
			tm.Type(c.line)
			tm.Press("enter")
			tm.WaitGone("Go to Line")
			runFromPalette(tm, "Insert Drawing")
			tm.WaitFor("Canvas size in pixels")
			tm.Press("ctrl+a")
			tm.Type("8")
			tm.Press("enter")
			tm.WaitFor("Palette for the")
			tm.Press("enter")
			tm.WaitFor("8×8 px")
			tm.Press("esc")
			tm.WaitGone("Zoom ")
			tm.Press("ctrl+s")
			tm.WaitGone("Art.md ●")
			got := harness.ReadFile(t, artPath(tm))
			if !strings.HasPrefix(got, c.before+"```pixels\n") || !strings.HasSuffix(got, "```\n\nAfter.\n") {
				t.Fatalf("the drawing went inside the %s instead of after it:\n%s", c.name, got)
			}
			harness.Quit(t, tm)
		})
	}
}

func TestQA6ANarrowCanvasStillNamesTheCurrentColourAndItsCode(t *testing.T) {
	t.Parallel()
	for _, size := range [][2]int{{80, 24}, {60, 16}} {
		t.Run(strings.Repeat("x", size[0]/20), func(t *testing.T) {
			t.Parallel()
			tm := openCanvas(t, artNote, harness.Launch{Cols: size[0], Rows: size[1], Config: "theme = \"trans-light\"\n[ui]\n"})
			s := tm.WaitFor("r red #E40303")
			if _, y := find(t, s, "r red #E40303"); y != size[1]-2 {
				t.Fatalf("the current colour is not on the palette row:\n%s", s.Text())
			}
			tm.Type("3")
			tm.WaitFor("g green #008026")
			harness.Quit(t, tm)
		})
	}
}

func TestQA6ANewPictureNamesTheThemeColoursAndOutlinesWhite(t *testing.T) {
	t.Parallel()
	tm := start(t, harness.Launch{Cols: 120, Rows: 36, Config: "theme = \"trans-light\"\n[ui]\n[autosave]\nmode = \"off\"\n", Empty: true})
	tm.WaitFor("New Picture")
	runFromPalette(tm, "New Picture")
	tm.WaitFor("Picture name")
	tm.Press("enter")
	tm.WaitFor("Canvas size")
	tm.Press("enter")
	tm.WaitFor("Trans Light stripes")
	tm.Press("enter")
	s := tm.WaitFor("c cyan")
	if _, _, ok := s.Find("▕ w ▏"); !ok {
		t.Fatalf("the white swatch has no outline on the light palette strip:\n%s", s.Text())
	}
	tm.Press("esc")
	s = tm.WaitFor("```pixels")
	for _, name := range []string{": #5BCEFA cyan", ": #F5A9B8 pink", ": #FFFFFF white"} {
		if !s.Contains(name) {
			t.Fatalf("the new picture's palette lacks %q:\n%s", name, s.Text())
		}
	}
}

func TestQA6AtZoomOneTheHalfPixelChipSaysWhatItDoes(t *testing.T) {
	t.Parallel()
	tm := openCanvas(t, artNote, harness.Launch{Cols: 120, Rows: 36})
	tm.Type("-----")
	s := tm.WaitFor("Top pixel ▀")
	x, y := find(t, s, "Top pixel")
	tm.MouseMove(x+2, y)
	tm.WaitFor("every screen cell shows two pixels")
	x, y = find(t, s, "Flag colours")
	tm.MouseMove(x+2, y)
	tm.WaitFor("colours of a pride flag")
	tm.Press("tab")
	tm.WaitFor("Bottom pixel ▄")
	harness.Quit(t, tm)
}
