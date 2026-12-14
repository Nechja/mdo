package diagrams

import (
	"fmt"
	"strings"
	"testing"

	"mdoffice/e2e/harness"
	"mdoffice/e2e/rig"
	"mdoffice/internal/core/theme"
)

const tall = "```mermaid\n" +
	"flowchart LR\n" +
	"    a[Write] --> b[Review]\n" +
	"    b --> c[Ship]\n" +
	"```\n"

func TestWriteDrawsThePreviewUnderTheBlockAndRedrawsAsYouType(t *testing.T) {
	t.Parallel()
	tm := open(t, note(tall), harness.Launch{Cols: 160, Rows: 30})
	s := tm.WaitFor("flowchart · 3 nodes LR · Alt+Shift+M to edit")
	_, fy := find(t, s, "b --> c[Ship]")
	_, ry := find(t, s, "│ Review ")
	_, ay := find(t, s, "After the diagram.")
	if ry <= fy+1 || ry >= ay {
		t.Fatalf("the preview is not between the closing fence and the next paragraph (source row %d, preview row %d, after row %d):\n%s", fy, ry, ay, s.Text())
	}
	th := builtinTheme("rainbow-dark")
	kx, ky := find(t, s, "flowchart LR")
	if got, want := s.Cell(kx, ky).Fg, rigColor(th.On(theme.CodeKeyword, theme.EditorBG).FG); got != want {
		t.Fatalf("the mermaid keyword is %s, want the keyword colour %s", got, want)
	}
	ax, ay2 := find(t, s, "a[Write] -->")
	if got, want := s.Cell(ax+9, ay2).Fg, rigColor(th.On(theme.CodeOperator, theme.EditorBG).FG); got != want {
		t.Fatalf("the arrow is %s, want the operator colour %s", got, want)
	}
	tm.Press("ctrl+g")
	tm.WaitFor("Go to Line")
	tm.Type("9")
	tm.Press("enter")
	tm.WaitFor("Ln 9, Col 1")
	tm.Press("down")
	tm.WaitFor("Ln 10, Col 1")
	if cy := tm.Screen().Cursor.Y; cy <= ry {
		t.Fatalf("the cursor stopped inside the preview at row %d:\n%s", cy, tm.Screen().Text())
	}
	tm.Press("up", "up")
	tm.WaitFor("Ln 8, Col 1")
	tm.Press("end")
	tm.Type("\nc --> d[Celebrate]")
	tm.WaitFor("│ Celebrate ")
	tm.WaitFor("4 nodes LR")
	tm.SnapshotPNG("write-preview")
	tm.Press("ctrl+z")
	tm.WaitGone("│ Celebrate ")
	harness.Quit(t, tm)
}

func TestWriteFlagsProblemsInTheGutterWithTheirMessage(t *testing.T) {
	t.Parallel()
	broken := "```mermaid\nflowchart TD\n    A --> \n    C --> D\n```\n"
	tm := open(t, note(broken), harness.Launch{})
	s := tm.WaitFor("1 problem · Alt+Shift+M to edit")
	x, y := find(t, s, "expected a node after the arrow")
	_, ay := find(t, s, "A -->")
	if y != ay {
		t.Fatalf("the message is on row %d, the broken line on row %d:\n%s", y, ay, s.Text())
	}
	th := builtinTheme("rainbow-dark")
	if got, want := s.Cell(x, y).Fg, rigColor(th.Style(theme.GutterError).FG); got != want {
		t.Fatalf("the message is %s, want the error colour %s", got, want)
	}
	if s.Contains("│ D │") {
		t.Fatalf("a broken diagram is previewed as if it were fine:\n%s", s.Text())
	}
	tm.Press("ctrl+g")
	tm.WaitFor("Go to Line")
	tm.Type("7")
	tm.Press("enter")
	tm.Press("end")
	tm.Type("B")
	tm.WaitGone("expected a node after the arrow")
	tm.WaitFor("4 nodes TD")
	harness.Quit(t, tm)
}

func TestATallPreviewIsCappedWithAFooterAndDoubleClickOpensTheEditor(t *testing.T) {
	t.Parallel()
	var b strings.Builder
	b.WriteString("```mermaid\nflowchart TD\n")
	for i := range 16 {
		fmt.Fprintf(&b, "    s%d[Stage %d] --> s%d[Stage %d]\n", i, i, i+1, i+1)
	}
	b.WriteString("```\n")
	tm := open(t, note(b.String()), harness.Launch{Cols: 120, Rows: 36})
	tm.WaitFor("17 nodes TD")
	tm.Press("ctrl+end")
	s := tm.WaitFor(" rows · Alt+Shift+M shows it all")
	if s.Contains("│ Stage 16 │") {
		t.Fatalf("the capped preview still shows the last stage:\n%s", s.Text())
	}
	tm.SnapshotPNG("capped")
	x, y := find(t, s, "│ Stage 3 │")
	tm.Wheel(x, y, -3)
	tm.WaitForFunc("the wheel over the preview scrolls the note", func(sc *rig.Screen) bool {
		_, ny, ok := sc.Find("│ Stage 3 │")
		return ok && ny > y
	})
	x, y = find(t, tm.Screen(), "│ Stage 3 │")
	tm.DoubleClick(x+3, y)
	tm.WaitFor("Arrows select")
	tm.WaitFor("Edit   Stage 0")
	harness.Quit(t, tm)
}

func TestPreviewsCanBeTurnedOffFromThePalette(t *testing.T) {
	t.Parallel()
	tm := open(t, note(tall), harness.Launch{Cols: 160, Rows: 30})
	tm.WaitFor("│ Review ")
	runFromPalette(tm, "Diagram Previews in Write")
	tm.WaitGone("│ Review ")
	tm.WaitFor("3 nodes LR")
	runFromPalette(tm, "Diagram Previews in Write")
	tm.WaitFor("│ Review ")
	harness.Quit(t, tm)
}

func TestAsciiIconsDrawDiagramsWithPlainCharacters(t *testing.T) {
	t.Parallel()
	tm := open(t, note(tall), harness.Launch{Cols: 160, Rows: 30, Config: asciiConfig})
	s := tm.WaitFor("| Review |")
	_, y := find(t, s, "| Review |")
	for _, row := range []int{y - 1, y, y + 1} {
		line := s.Line(row)
		for _, r := range line[strings.LastIndex(line, "│")+len("│"):] {
			if r > 126 {
				t.Fatalf("row %d of the ascii preview has %q:\n%s", row, r, s.Text())
			}
		}
	}
	tm.Press(editKey)
	s = tm.WaitFor("Arrows select")
	for _, line := range s.Lines()[1 : len(s.Lines())-2] {
		for _, r := range line {
			if r > 126 && r != '│' {
				t.Fatalf("the ascii editor draws %q:\n%s", r, s.Text())
			}
		}
	}
	harness.Quit(t, tm)
}

func TestALargeDiagramIsDrawnOffTheTypingPathAndCatchesUp(t *testing.T) {
	t.Parallel()
	var b strings.Builder
	b.WriteString("```mermaid\nflowchart TD\n")
	for i := range 90 {
		fmt.Fprintf(&b, "    n%d[Step %d] --> n%d[Step %d]\n", i, i, (i*7+3)%90, (i*7+3)%90)
	}
	b.WriteString("```\n")
	tm := open(t, note(b.String()), harness.Launch{Cols: 200, Rows: 60})
	tm.WaitFor("flowchart · 90 nodes TD")
	tm.Press("ctrl+g")
	tm.WaitFor("Go to Line")
	tm.Type("96")
	tm.Press("enter")
	tm.WaitFor("Ln 96, Col 1")
	tm.Press("end")
	tm.Type("\nn0 --> extra[Brand new]")
	tm.Press("ctrl+home")
	tm.WaitFor("flowchart · 91 nodes TD")
	tm.WaitGone("drawing")
	harness.Quit(t, tm)
}

func TestAnAmpersandBombIsRefusedAndTypingStaysLive(t *testing.T) {
	t.Parallel()
	fan := func(prefix string, n int) string {
		parts := make([]string, n)
		for i := range parts {
			parts[i] = fmt.Sprintf("%s%d", prefix, i)
		}
		return strings.Join(parts, " & ")
	}
	bomb := "```mermaid\nflowchart TD\n    " + fan("a", 40) + " --> " + fan("b", 40) + " --> " + fan("a", 20) + "\n```\n"
	tm := open(t, note(bomb), harness.Launch{Cols: 160, Rows: 30})
	tm.WaitFor("Too large to draw")
	tm.Press("ctrl+end")
	tm.Type("still typing")
	tm.WaitFor("still typing")
	tm.Press(editKey)
	tm.WaitFor("Diagrams · ")
	tm.Press("n")
	tm.WaitFor("too large to edit here")
	harness.Quit(t, tm)
}

func TestQC5PinPieEditorHasNoEmptyOverlay(t *testing.T) {
	t.Parallel()
	pie := "```mermaid\npie title Pets\n    \"Dogs\" : 386\n    \"Cats\" : 85\n    \"Rats\" : 15\n```\n"
	tm := open(t, note(pie), harness.Launch{Cols: 120, Rows: 30})
	tm.WaitFor("pie · 3 slices")
	tm.Press(editKey)
	tm.WaitFor("Diagrams · pie · 3 slices")
	s := tm.WaitFor("Rats")
	if s.Contains("Nothing to draw yet") {
		t.Fatalf("pie overlaid with empty message:\n%s", s.Text())
	}
	harness.Quit(t, tm)
}

func TestABlockTooLongToPreviewSaysSoAndStillOpensInTheEditor(t *testing.T) {
	t.Parallel()
	var b strings.Builder
	b.WriteString("```mermaid\nflowchart TD\n")
	for i := range 1250 {
		fmt.Fprintf(&b, "    n%d --> n%d\n", i, i+1)
	}
	b.WriteString("```\n")
	tm := open(t, note(b.String()), harness.Launch{Cols: 140, Rows: 30})
	tm.WaitFor("Too long to preview here · Alt+Shift+M to edit")
	tm.Press("ctrl+g")
	tm.WaitFor("Go to Line")
	tm.Type("7")
	tm.Press("enter")
	tm.WaitFor("Ln 7, Col 1")
	tm.Press(editKey)
	tm.WaitFor("Diagrams · flowchart")
	tm.WaitFor("Too large to draw")
	harness.Quit(t, tm)
}
