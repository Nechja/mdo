package diagrams

import (
	"fmt"
	"strings"
	"testing"

	"mdoffice/e2e/harness"
	"mdoffice/internal/core/theme"
)

const tall = "```mermaid\n" +
	"flowchart LR\n" +
	"    a[Write] --> b[Review]\n" +
	"    b --> c[Ship]\n" +
	"```\n"

func TestWriteDrawsThePreviewBesideTheSourceAndRedrawsAsYouType(t *testing.T) {
	t.Parallel()
	tm := open(t, note(tall), harness.Launch{Cols: 160, Rows: 30})
	s := tm.WaitFor("flowchart · 3 nodes LR · Alt+Shift+M to edit")
	_, fy := find(t, s, "flowchart LR")
	rx, ry := find(t, s, "│ Review ")
	if ry < fy || ry > fy+3 {
		t.Fatalf("the preview is not beside the block (fence row %d, preview row %d):\n%s", fy, ry, s.Text())
	}
	sx, _ := find(t, s, "b --> c[Ship]")
	if rx <= sx+len("b --> c[Ship]") {
		t.Fatalf("the preview overlaps the source:\n%s", s.Text())
	}
	th := builtinTheme("rainbow-dark")
	kx, ky := find(t, s, "flowchart LR")
	if got, want := s.Cell(kx, ky).Fg, rigColor(th.On(theme.CodeKeyword, theme.EditorBG).FG); got != want {
		t.Fatalf("the mermaid keyword is %s, want the keyword colour %s", got, want)
	}
	ax, ay := find(t, s, "a[Write] -->")
	if got, want := s.Cell(ax+9, ay).Fg, rigColor(th.On(theme.CodeOperator, theme.EditorBG).FG); got != want {
		t.Fatalf("the arrow is %s, want the operator colour %s", got, want)
	}
	tm.Press("ctrl+g")
	tm.WaitFor("Go to Line")
	tm.Type("8")
	tm.Press("enter")
	tm.WaitFor("Ln 8, Col 1")
	tm.Press("end")
	tm.Type("\nc --> d[Celebrate]")
	tm.WaitFor("│ Celebrate ")
	tm.WaitFor("4 nodes LR")
	tm.Press("ctrl+z")
	tm.WaitGone("│ Celebrate ")
	tm.SnapshotPNG("write-preview")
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

func TestHoverShowsMoreOfTheDiagramWhenThePreviewIsCropped(t *testing.T) {
	t.Parallel()
	tm := open(t, note(pipeline), harness.Launch{Cols: 120, Rows: 50})
	tm.WaitFor("to edit")
	s := tm.WaitFor(" rows · Alt+Shift")
	if s.Contains("│ Unit tests │") {
		t.Fatalf("the cropped preview already shows the bottom of the diagram:\n%s", s.Text())
	}
	tm.Press("ctrl+g")
	tm.WaitFor("Go to Line")
	tm.Type("8")
	tm.Press("enter")
	tm.WaitFor("Ln 8, Col 1")
	tm.Press("alt+k")
	tm.WaitFor("│ Unit tests │")
	tm.Press("esc")
	tm.WaitGone("│ Unit tests │")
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
		for _, r := range line[strings.Index(line, "b --> c")+1:] {
			if r > 126 {
				t.Fatalf("row %d of the ascii preview has %q:\n%s", row, r, s.Text())
			}
		}
	}
	tm.Press(editKey)
	s = tm.WaitFor("Auto-layout")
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
