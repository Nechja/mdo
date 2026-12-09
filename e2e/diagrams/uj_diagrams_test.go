package diagrams

import (
	"strings"
	"testing"

	"mdoffice/e2e/harness"
)

func TestUJInsertFlowchartStartsSmallAndKeepsTheExample(t *testing.T) {
	t.Parallel()
	tm := open(t, "# Notes\n\nBefore the diagram.\n", harness.Launch{})
	tm.Press("ctrl+end")
	runFromPalette(tm, "Insert Diagram…")
	s := tm.WaitFor("What kind of diagram?")
	if !s.Contains("Flowchart Example") {
		t.Fatalf("the worked flowchart is gone:\n%s", s.Text())
	}
	tm.Type("flow")
	tm.WaitFor("starts with two steps")
	tm.Press("enter")
	tm.WaitFor("Arrows select")
	s = tm.WaitFor("First step")
	if s.Contains("Have an idea") {
		t.Fatalf("Flowchart inserted the demo:\n%s", s.Text())
	}
	tm.Press("esc")
	saved := save(t, tm)
	if !strings.Contains(saved, "```mermaid\nflowchart LR\n    first[First step] --> next[Next step]\n```") {
		t.Fatalf("the starter is not a two-step flowchart:\n%s", saved)
	}
	harness.Quit(t, tm)
}

func TestUJEditingALabelReplacesItAndCtrlASelectsAll(t *testing.T) {
	t.Parallel()
	tm := openEditor(t, note("```mermaid\nflowchart LR\n    a[Alpha] --> b[Beta]\n```\n"), harness.Launch{})
	tm.Press("enter")
	tm.WaitFor("Type the label")
	tm.Type("Start")
	tm.Press("enter")
	tm.WaitFor("Renamed to Start")
	tm.Press("tab")
	tm.Press("enter")
	tm.WaitFor("Type the label")
	tm.Press("end")
	tm.Type("X")
	tm.Press("ctrl+a")
	tm.Type("Finish")
	tm.Press("enter")
	tm.WaitFor("Renamed to Finish")
	tm.Press("esc")
	saved := save(t, tm)
	if !strings.Contains(saved, "a[Start] --> b[Finish]") {
		t.Fatalf("typing did not replace the labels:\n%s", saved)
	}
	harness.Quit(t, tm)
}

func TestUJDiagramCanvasHintsThatKeysAreCommandsAndQuestionMarkHelps(t *testing.T) {
	t.Parallel()
	tm := open(t, note(pipeline), harness.Launch{Cols: 140, Rows: 40})
	tm.Press(editKey)
	tm.WaitFor("Arrows select")
	tm.WaitFor("Keys are commands here · ? help · Esc back to Write")
	tm.Press("?")
	s := tm.WaitFor("Diagram Keys")
	for _, want := range []string{"Add Node", "Undo", "Esc"} {
		if !s.Contains(want) {
			t.Fatalf("the key list lacks %q:\n%s", want, s.Text())
		}
	}
	tm.Press("esc")
	tm.WaitGone("Diagram Keys")
	tm.Press("esc")
	tm.WaitFor("```mermaid")
	tm.Press(editKey)
	tm.WaitFor("Arrows select")
	if tm.Screen().Contains("Keys are commands here") {
		t.Fatalf("the first-time hint came back:\n%s", tm.Screen().Text())
	}
	harness.Quit(t, tm)
}
