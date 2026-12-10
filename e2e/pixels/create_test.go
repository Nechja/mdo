package pixels

import (
	"strings"
	"testing"

	"mdoffice/e2e/harness"
	"mdoffice/e2e/rig"
)

const plainNote = "# Plain\n\nFirst paragraph.\n\nSecond paragraph.\n"

const transBlock = "```pixels\nsize: 8x10\npalette:\n  .: transparent\n  c: #5BCEFA cyan\n  p: #F5A9B8 pink\n  w: #FFFFFF white\n---\n" +
	"........\n........\n........\n........\n........\n........\n........\n........\n........\n........\n```\n"

func TestNewDrawingPromptsForSizeAndPaletteThenOpensTheCanvas(t *testing.T) {
	t.Parallel()
	tm := openPlain(t, harness.Launch{})
	tm.Press("down", "down")
	tm.WaitFor("Ln 3, Col 1")
	runFromPalette(tm, "Insert Drawing")
	tm.WaitFor("Canvas size in pixels, 8 to 128 a side")
	tm.Type("4")
	tm.WaitFor("A size such as 16x16, from 8 to 128 a side")
	tm.Press("enter")
	tm.WaitFor("A size such as 16x16, from 8 to 128 a side")
	tm.Press("ctrl+a")
	tm.Type("200x8")
	tm.WaitFor("A size such as 16x16, from 8 to 128 a side")
	tm.Press("esc")
	tm.WaitGone("Canvas size in pixels")
	if s := tm.Screen(); s.Contains("Plain.md ●") || s.Contains("```pixels") {
		t.Fatalf("a cancelled size prompt changed the document:\n%s", s.Text())
	}

	clickMenu(t, tm, "Insert")
	tm.ClickText("Insert Drawing…")
	tm.WaitFor("Canvas size in pixels")
	tm.Type("8x10")
	tm.Press("enter")
	s := tm.WaitFor("Palette for the 8×10 drawing")
	for _, name := range []string{"Rainbow Dark stripes", "Classic 16 colours", "Progress", "Trans", "Nonbinary"} {
		if !s.Contains(name) {
			t.Fatalf("the palette choice %q is missing:\n%s", name, s.Text())
		}
	}
	if stripes, classic := strings.Index(s.Text(), "Rainbow Dark stripes"), strings.Index(s.Text(), "Classic 16 colours"); stripes > classic {
		t.Fatalf("the theme stripes are not the first suggestion:\n%s", s.Text())
	}
	tm.SnapshotPNG("palette-choice")
	tm.Press("esc")
	tm.WaitGone("Palette for the 8×10 drawing")
	if s := tm.WaitFor("Canvas size in pixels"); !s.Contains("8x10") {
		t.Fatalf("Esc on the palette did not step back to the size:\n%s", s.Text())
	}
	tm.Press("esc")
	tm.WaitGone("Canvas size in pixels")
	if s := tm.Screen(); s.Contains("Plain.md ●") {
		t.Fatalf("a cancelled palette choice changed the document:\n%s", s.Text())
	}

	runFromPalette(tm, "Insert Drawing")
	tm.WaitFor("Canvas size in pixels")
	tm.Type("8x10")
	tm.Press("enter")
	tm.WaitFor("Palette for the 8×10 drawing")
	tm.Type("Trans")
	tm.Press("enter")
	tm.WaitFor("8×10 px")
	tm.WaitFor("[c]")
	inserted := "# Plain\n\nFirst paragraph.\n\n" + transBlock + "\nSecond paragraph.\n"
	if got := savePlain(t, tm); got != inserted {
		t.Fatalf("Plain.md after the insert:\n%s\nwant:\n%s", got, inserted)
	}
	tm.Press("esc")
	tm.WaitFor("Ln 5, Col 1")
	tm.WaitFor("8×10 · 3 colours · Alt+U to paint")
	tm.Press("ctrl+z")
	tm.WaitGone("```pixels")
	if got := savePlain(t, tm); got != plainNote {
		t.Fatalf("one undo did not remove the new drawing exactly:\n%s", got)
	}
	harness.Quit(t, tm)
}

func openPlain(t testing.TB, l harness.Launch) *rig.Term {
	t.Helper()
	l.Dir = vaultWith(t, map[string]string{"Plain.md": plainNote})
	l.Args = []string{"Plain.md"}
	tm := start(t, l)
	tm.WaitFor("First paragraph.")
	return tm
}

func savePlain(t testing.TB, tm *rig.Term) string {
	t.Helper()
	tm.WaitFor("Plain.md ●")
	tm.Press("ctrl+s")
	tm.WaitFor("Plain.md ×")
	return harness.ReadFile(t, tm.Dir()+"/Plain.md")
}

func TestEditDrawingWithoutADrawingOffersANewOne(t *testing.T) {
	t.Parallel()
	tm := openPlain(t, harness.Launch{})
	tm.Press("alt+u")
	tm.WaitFor("No drawing here yet")
	tm.WaitFor("Canvas size in pixels")
	tm.Press("enter")
	tm.WaitFor("Palette for the 16×16 drawing")
	tm.Press("enter")
	tm.WaitFor("16×16 px")
	tm.Press("esc")
	s := tm.WaitFor("16×16 · 6 colours · Alt+U to paint")
	if !strings.Contains(s.Text(), "# Plain") || !s.Contains("r: #E40303 red") {
		t.Fatalf("the drawing with the theme stripes is not in the document:\n%s", s.Text())
	}
	finish(t, tm)
}

func TestWelcomeOffersANewDrawingInANamedDocument(t *testing.T) {
	t.Parallel()
	tm := start(t, harness.Launch{Empty: true})
	s := tm.WaitFor("Pixel art stored as plain text")
	x, y := find(t, s, "Pixel art stored as plain text")
	if !strings.Contains(s.Line(y), "New Picture…") {
		t.Fatalf("the welcome row does not offer a new drawing: %q", s.Line(y))
	}
	tm.SnapshotPNG("welcome")
	tm.Click(x, y)
	tm.WaitFor("Picture name")
	tm.Press("ctrl+a")
	tm.Type("Logo")
	tm.Press("enter")
	tm.WaitFor("Canvas size in pixels")
	tm.Press("ctrl+a")
	tm.Type("12")
	tm.Press("enter")
	tm.WaitFor("Palette for the 12×12 drawing")
	tm.Type("Classic")
	tm.Press("enter")
	tm.WaitFor("12×12 px")
	tm.WaitFor("Logo.md")
	tm.Press("space", "esc")
	s = tm.WaitFor("12×12 · 15 colours · Alt+U to paint")
	if !s.Contains("# Logo") || !s.Contains("k: #000000 black") || !s.Contains("k...........") {
		t.Fatalf("the new picture does not hold the painted drawing:\n%s", s.Text())
	}
}
