package pixels

import (
	"strings"
	"testing"

	"mdoffice/e2e/harness"
	"mdoffice/e2e/rig"
)

func TestQA5ACanvasThatFitsOpensWhollyOnScreen(t *testing.T) {
	t.Parallel()
	tm := openCanvas(t, emptyNote(32, 32), harness.Launch{Cols: 120, Rows: 36})
	tm.WaitFor("32×32 px")
	tm.WaitFor("Zoom ×1")
	g := locate(t, tm)
	tm.MouseMove(g.x0+31, g.y0+15)
	tm.WaitFor("X 31, Y 30")
	harness.Quit(t, tm)

	tm = openCanvas(t, emptyNote(128, 128), harness.Launch{Cols: 120, Rows: 36})
	tm.WaitFor("128×128 px")
	tm.WaitFor("Zoom ×2")
	harness.Quit(t, tm)
}

func TestQA5ColourNamesAndCodesShowInFullWhenThereIsRoom(t *testing.T) {
	t.Parallel()
	note := "```pixels\nsize: 8x4\npalette:\n  .: transparent\n  r: #E40303 cadmium red deep\n  q: #6B8E23\n---\nrrrr....\nqqqq....\n........\n........\n```\n"
	tm := openCanvas(t, note, harness.Launch{Cols: 120, Rows: 36})
	s := tm.WaitFor("r cadmium red deep")
	tm.Type("3")
	s = tm.WaitFor("q #6B8E23")
	if !s.Contains("q #6B8E23") {
		t.Fatalf("the hex code is cut short:\n%s", s.Text())
	}
	tm.Resize(60, 20)
	s = tm.WaitForFunc("the narrow layout", func(s *rig.Screen) bool { return !s.Contains("q #6B8E23") })
	harness.Quit(t, tm)
}

func TestQA5TabWalksToolsOptionsColoursAndBackToTheCanvas(t *testing.T) {
	t.Parallel()
	tm := openCanvas(t, artNote, harness.Launch{Cols: 120, Rows: 36})
	waitTool(tm, "Pencil")
	tm.Press("tab")
	tm.WaitFor("Tools: arrows choose")
	tm.Press("down")
	tm.Press("enter")
	waitTool(tm, "Eraser")
	tm.Press("tab")
	tm.WaitFor("Tool options: arrows choose")
	tm.Press("tab")
	tm.WaitFor("Colours: arrows choose")
	s := tm.Screen()
	if !strings.Contains(s.Text(), "r red") {
		t.Fatalf("the primary colour starts as red:\n%s", s.Text())
	}
	tm.Press("right", "right", "right", "enter")
	tm.WaitFor("g green")
	tm.Press("shift+tab")
	tm.WaitFor("Tool options: arrows choose")
	tm.Press("esc")
	tm.WaitGone("Tool options: arrows choose")
	s = tm.Screen()
	if !s.Contains("Zoom ") {
		t.Fatalf("Esc from the tool zones returns to the canvas, not to Write:\n%s", s.Text())
	}
	tm.Press("tab", "tab", "tab", "tab", "tab")
	tm.WaitFor("Canvas: arrows move")
	tm.Press("esc")
	tm.WaitGone("Zoom ")
	harness.Quit(t, tm)
}

func TestQA5PicturesInWriteCanBeTurnedOff(t *testing.T) {
	t.Parallel()
	tm := openArt(t, artNote, harness.Launch{Cols: 120, Rows: 36, Config: "[plugins.pixels]\nwrite_previews = false\n"})
	tm.WaitFor("Before the drawing.")
	s := tm.WaitFor("```pixels")
	if s.Contains("Alt+U to paint") {
		t.Fatalf("pictures in Write are off:\n%s", s.Text())
	}
	harness.Quit(t, tm)

	tm = openArt(t, artNote, harness.Launch{Cols: 120, Rows: 36})
	tm.WaitFor("Alt+U to paint")
	harness.Quit(t, tm)
}

func TestQA5FileNewPictureStartsADocumentWithACanvas(t *testing.T) {
	t.Parallel()
	tm := openArt(t, artNote, harness.Launch{Cols: 120, Rows: 36})
	clickMenu(t, tm, "File")
	tm.WaitFor("New Picture…")
	tm.ClickText("New Picture…")
	tm.WaitFor("Picture name")
	tm.Press("enter")
	tm.WaitFor("Canvas size in pixels")
	tm.Press("enter")
	tm.WaitFor("Palette for the")
	tm.Press("enter")
	tm.WaitFor("Untitled-1")
	tm.WaitFor("16×16 px")
	tm.Press("esc")
	tm.WaitFor("size: 16x16")
	s := tm.Screen()
	if s.Contains("Before the drawing.") {
		t.Fatalf("the picture belongs in a new document, not in Art.md:\n%s", s.Text())
	}
	tm.Press("ctrl+q")
	tm.WaitFor("Don't Save")
	tm.ClickText("Don't Save")
	tm.WaitExit()
}
