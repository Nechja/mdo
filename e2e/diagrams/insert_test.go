package diagrams

import (
	"strings"
	"testing"

	"mdoffice/e2e/harness"
)

func TestInsertDiagramOffersEveryKindAndInsertsAFlowchartInTheEditor(t *testing.T) {
	t.Parallel()
	tm := open(t, "# Notes\n\nBefore the diagram.\n\nAfter the diagram.\n", harness.Launch{})
	tm.Press("ctrl+end")
	runFromPalette(tm, "Insert Diagram…")
	s := tm.WaitFor("What kind of diagram?")
	for _, kind := range []string{"Flowchart", "Sequence Diagram", "Class Diagram", "State Diagram", "ER Diagram", "Mind Map"} {
		if !s.Contains(kind) {
			t.Fatalf("Insert Diagram does not offer %q:\n%s", kind, s.Text())
		}
	}
	tm.Type("flowchart example")
	tm.WaitFor("worked example")
	tm.Press("enter")
	tm.WaitFor("Arrows select")
	tm.WaitFor("Have an idea")
	tm.Press("esc")
	tm.WaitFor("```mermaid")
	saved := save(t, tm)
	if !strings.Contains(saved, "After the diagram.\n\n```mermaid\nflowchart TD\n") || !strings.Contains(saved, "check -->|Yes| build[Build it]") {
		t.Fatalf("the flowchart starter is not after the last paragraph:\n%s", saved)
	}
	harness.Quit(t, tm)
}

func TestInsertSequenceStaysInWriteWithTheCursorAtTheEndOfTheBlock(t *testing.T) {
	t.Parallel()
	tm := open(t, "# Notes\n\nBefore the diagram.\n", harness.Launch{})
	tm.Press("ctrl+end")
	runFromPalette(tm, "Insert Diagram…")
	tm.WaitFor("What kind of diagram?")
	tm.Type("sequence")
	tm.WaitFor("Sequence Diagram")
	tm.Press("enter")
	tm.WaitFor("sequence · 2 participants")
	tm.Press("enter")
	tm.Type("A->>U: Bye")
	saved := save(t, tm)
	if !strings.Contains(saved, "    A-->>U: Welcome back\n    A->>U: Bye\n```") {
		t.Fatalf("typing after the insert does not continue the sequence:\n%s", saved)
	}
	harness.Quit(t, tm)
}

func TestNewDiagramOpensAnUntitledDocumentInTheEditor(t *testing.T) {
	t.Parallel()
	tm := open(t, note(pipeline), harness.Launch{})
	runFromPalette(tm, "New Diagram…")
	tm.WaitFor("What kind of diagram?")
	tm.Type("state")
	tm.WaitFor("events that move")
	tm.Press("enter")
	s := tm.WaitFor("Arrows select")
	if !s.Contains("Working") || !s.Contains("Idle") {
		t.Fatalf("the new state diagram is not drawn:\n%s", s.Text())
	}
	tm.Press("esc")
	tm.WaitFor("stateDiagram-v2")
	tm.WaitFor("# State Diagram")
}

func TestThePaletteOffersOnlyTheFourDiagramCommandsEvenInsideTheEditor(t *testing.T) {
	t.Parallel()
	tm := openEditor(t, note(small), harness.Launch{Cols: 140, Rows: 40})
	tm.Press("f1")
	tm.WaitFor("Type a command")
	tm.Type("Diagrams:")
	tm.WaitFor("⌕ Diagrams:")
	s := tm.WaitGone("Deck: ")
	for _, want := range []string{"Insert Diagram…", "New Diagram…", "Diagram Previews in Write"} {
		if !s.Contains(want) {
			t.Fatalf("the palette is missing %q:\n%s", want, s.Text())
		}
	}
	for _, unwanted := range []string{"Zoom In", "Shape: Decision", "Auto-Layout", "Insert Flowchart"} {
		if s.Contains(unwanted) {
			t.Fatalf("the palette lists the editor action %q:\n%s", unwanted, s.Text())
		}
	}
	tm.Press("esc")
	tm.WaitGone("Command Palette")
	tm.Press("-")
	tm.WaitFor("Zoom 50%")
	tm.Press("+")
	tm.WaitFor("Zoom 100%")
	harness.Quit(t, tm)
}
