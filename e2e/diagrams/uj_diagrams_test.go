package diagrams

import (
	"strings"
	"testing"

	"mdoffice/e2e/harness"
	"mdoffice/e2e/rig"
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
	tm.WaitFor("edits the diagram visually")
	s = tm.WaitFor("First step")
	if s.Contains("Have an idea") {
		t.Fatalf("Flowchart inserted the demo:\n%s", s.Text())
	}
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

func footerWith(t *testing.T, tm *rig.Term, anchor string) string {
	t.Helper()
	s := tm.WaitFor(anchor)
	_, y, _ := s.Find(anchor)
	return s.Line(y)
}

func TestUJInsertDiagramStaysInWriteBelowTheFence(t *testing.T) {
	t.Parallel()
	tm := open(t, "# Notes\n\nBefore the diagram.\n", harness.Launch{})
	tm.Press("ctrl+end")
	runFromPalette(tm, "Insert Diagram…")
	tm.WaitFor("What kind of diagram?")
	tm.Type("flow")
	tm.WaitFor("starts with two steps")
	tm.Press("enter")
	s := tm.WaitFor("Alt+Shift+M edits the diagram visually")
	if s.Contains("Arrows select") {
		t.Fatalf("Insert Diagram opened the editor:\n%s", s.Text())
	}
	tm.Press("enter")
	tm.Type("Figure 1")
	saved := save(t, tm)
	if !strings.Contains(saved, "first[First step] --> next[Next step]\n```\n\nFigure 1") {
		t.Fatalf("the caption did not land below the diagram:\n%s", saved)
	}
	harness.Quit(t, tm)
}

func TestUJInsertCommandsWorkFromTheDiagramEditor(t *testing.T) {
	t.Parallel()
	tm := openEditor(t, note(small), harness.Launch{Cols: 140, Rows: 40})
	tm.Press("f1")
	tm.WaitFor("Type a command")
	tm.Type("Insert Image")
	s := tm.WaitFor("Insert Image…")
	if s.Contains("No matching commands") {
		t.Fatalf("the palette hides Insert commands in the editor:\n%s", s.Text())
	}
	tm.Press("enter")
	tm.WaitFor("Image path or URL")
	tm.Type("pic.png")
	tm.Press("enter")
	tm.WaitGone("Arrows select")
	saved := save(t, tm)
	if !strings.Contains(saved, "b --> c[Finish]\n```\n![pic](pic.png)") {
		t.Fatalf("the image did not land after the diagram:\n%s", saved)
	}
	harness.Quit(t, tm)
}

func TestUJTextKindsHideNodeToolsAndSayEscGoesBack(t *testing.T) {
	t.Parallel()
	tm := open(t, note(login), harness.Launch{Cols: 140, Rows: 40})
	tm.Press(editKey)
	s := tm.WaitFor("This kind is edited as text · Esc back to Write")
	for _, unwanted := range []string{"+ Node", "Connect", "Shape", "Auto-layout"} {
		if s.Contains(unwanted) {
			t.Fatalf("the sequence editor shows %q:\n%s", unwanted, s.Text())
		}
	}
	tm.Press("?")
	s = tm.WaitFor("Diagram Keys")
	if s.Contains("Add Node") || s.Contains("Connect…") {
		t.Fatalf("the key list offers node tools for a sequence:\n%s", s.Text())
	}
	tm.Press("esc")
	tm.WaitGone("Diagram Keys")
	tm.Press("esc")
	tm.WaitGone("edited as text")
	harness.Quit(t, tm)
}

func TestUJEscLeavesInOnePressAfterAddingANode(t *testing.T) {
	t.Parallel()
	tm := openEditor(t, note(small), harness.Launch{Cols: 140, Rows: 40})
	tm.Press("n")
	tm.WaitFor("Type the label")
	tm.Type("Extra")
	tm.Press("enter")
	tm.WaitFor("Esc back to Write")
	tm.Press("esc")
	tm.WaitGone("Arrows select")
	tm.WaitFor("```mermaid")
	harness.Quit(t, tm)
}

func TestUJEscClearsAMultiSelectionFirstAndSaysSo(t *testing.T) {
	t.Parallel()
	tm := openEditor(t, note(small), harness.Launch{Cols: 140, Rows: 40})
	tm.Press("space")
	tm.Press("down")
	tm.Press("space")
	tm.WaitFor("2 items selected")
	tm.WaitFor("Esc clears selection · Esc again back to Write")
	tm.Press("esc")
	tm.WaitFor("Esc back to Write")
	if !tm.Screen().Contains("Arrows select") {
		t.Fatalf("one Esc left with a selection:\n%s", tm.Screen().Text())
	}
	tm.Press("esc")
	tm.WaitGone("Arrows select")
	harness.Quit(t, tm)
}

func TestUJDiagramHintsFitAt80Columns(t *testing.T) {
	t.Parallel()
	tm := openEditor(t, note(small), harness.Launch{Cols: 80, Rows: 30})
	if line := footerWith(t, tm, "Arrows select"); !strings.Contains(line, "? help · Esc back to Write") {
		t.Fatalf("the flowchart hint is cut at 80 columns: %q", line)
	}
	for range 6 {
		if !tm.Screen().Contains("Arrows select") {
			break
		}
		tm.Press("tab")
		tm.WaitStable(quiet)
	}
	if line := footerWith(t, tm, "Enter label"); !strings.Contains(line, "Esc back to Write") {
		t.Fatalf("the connection hint is cut at 80 columns: %q", line)
	}
	harness.Quit(t, tm)
	tm = open(t, note(login), harness.Launch{Cols: 80, Rows: 30})
	tm.Press(editKey)
	if line := footerWith(t, tm, "This kind is edited as text"); !strings.Contains(line, "Esc back to Write") {
		t.Fatalf("the sequence hint is cut at 80 columns: %q", line)
	}
	harness.Quit(t, tm)
}
