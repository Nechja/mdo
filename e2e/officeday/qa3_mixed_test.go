package officeday_test

import (
	"path/filepath"
	"strings"
	"testing"

	"mdoffice/e2e/harness"
)

const mixed = "# Plan\n\nSome prose about the plan.\n\n| Item | Cost |\n|------|-----:|\n| Desk | $120 |\n| Lamp | $30 |\n| Total | =SUM(B2:B3) |\n\n---\n\n## Art\n\n```pixels\nsize: 8x8\npalette:\n  .: transparent\n  r: #E40303 red\n---\n........\n........\n........\n........\n........\n........\n........\n........\n```\n\n---\n\n## End\n\nBye.\n"

func TestQA3MixedNoteSwitchesBetweenWriteGridCanvasAndPresentWithOneUndoStory(t *testing.T) {
	t.Parallel()
	tm := start(t, day{files: map[string]string{"Mixed.md": mixed}, open: "Mixed.md"})
	tm.WaitFor("# Plan")
	x, y := find(t, tm.Screen(), "$30")
	tm.Click(x+1, y)
	tm.WaitFor("Ln 8, Col 11")
	tm.Press("alt+a")
	tm.WaitFor("Cell B3")
	tm.Type("$45")
	tm.Press("enter")
	tm.WaitFor("$165.00")
	tm.WaitFor("Cell B4")
	tm.Press("esc")
	tm.WaitFor("=SUM(B2:B3) → $165.00")
	tm.WaitFor("Ln 9, Col 11")
	tm.Press("alt+a")
	tm.WaitFor("Cell B4")
	tm.Press("ctrl+e")
	tm.WaitFor("Ln 9, Col 11")

	tm.Press("ctrl+g")
	tm.Type("23")
	tm.Press("enter")
	tm.WaitFor("Ln 23, Col 1")
	tm.Press("alt+u")
	tm.WaitFor("8×8 px")
	g := locate(t, tm)
	tm.Press("2")
	clickPixel(tm, g, 2, 2)
	tm.WaitFor("Mixed.md ●")
	tm.Press("esc")
	tm.WaitFor("..r.....")
	s := tm.WaitFor("Ln 15, Col 1")
	if !s.Contains("Slide 2/3") {
		t.Fatalf("leaving the canvas lost the slide position:\n%s", s.Text())
	}

	tm.Press("shift+f5")
	tm.WaitFor("2 / 3")
	tm.Press("right")
	tm.WaitFor("3 / 3")
	tm.Press("esc")
	tm.WaitFor("Slide 3/3")
	tm.WaitFor("Ln 33, Col 1")

	tm.Press("ctrl+z")
	tm.WaitGone("..r.....")
	tm.WaitFor("=SUM(B2:B3) → $165.00")
	tm.Press("ctrl+z")
	tm.WaitFor("=SUM(B2:B3) → $150.00")
	tm.WaitFor("Ln 8, Col 11")
	tm.WaitFor("Mixed.md ×")
	tm.Press("ctrl+y", "ctrl+y")
	tm.WaitFor("..r.....")
	tm.Press("ctrl+s")
	tm.WaitFor("Saved Mixed.md")
	got := harness.ReadFile(t, filepath.Join(tm.Dir(), "Mixed.md"))
	if !strings.Contains(got, "\n| Lamp | $45 |\n| Total | =SUM(B2:B3) |\n") || !strings.Contains(got, "\n..r.....\n") {
		t.Fatalf("redo did not bring back both edits:\n%s", got)
	}
	harness.Quit(t, tm)
}
