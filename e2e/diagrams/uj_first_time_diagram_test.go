package diagrams

import (
	"strings"
	"testing"

	"mdoffice/e2e/harness"
)

func TestUJFirstTimeUserBuildsFlowchartFromBlankNote(t *testing.T) {
	t.Parallel()
	tm := open(t, "# Release Plan\n\nBefore the diagram.\n", harness.Launch{Cols: 120, Rows: 36})

	harness.ClickMenu(t, tm, "View")
	tm.ClickText("Open As")
	tm.WaitFor("Diagrams")
	tm.ClickText("Diagrams")
	tm.WaitFor("What kind of diagram?")
	tm.ExpectNoText("view is not available")
	tm.Type("flow")
	tm.WaitFor("starts with two steps")
	tm.Press("enter")
	tm.WaitFor("Arrows select")
	tm.WaitFor("First step")

	tm.Press("n")
	tm.WaitFor("Type the label")
	tm.Type("Process (v2)")
	tm.Press("enter")
	tm.WaitFor("Process (v2)")

	harness.ClickMenu(t, tm, "Diagram")
	s := tm.WaitFor("Arrange")
	for _, entry := range []string{"Add Node", "Edit", "Node", "Connection", "Arrange", "View"} {
		if !s.Contains(entry) {
			t.Fatalf("compact Diagram menu missing %q:\n%s", entry, s.Text())
		}
	}
	tm.Press("esc")
	tm.WaitGone("Arrange")

	harness.ClickMenu(t, tm, "Edit")
	tm.WaitFor("Select All")
	tm.ClickText("Select All")
	tm.WaitFor("3 items selected")

	tm.Press("esc")
	tm.WaitGone("3 items selected")
	tm.Press("esc")
	tm.WaitFor("```mermaid")
	saved := save(t, tm)
	if !strings.Contains(saved, "Process (v2)") {
		t.Fatalf("saved flowchart missing Process (v2):\n%s", saved)
	}
	harness.Quit(t, tm)
}

func TestUJDiagramsNestedParensInlineCommentsTheProAndSyntaxErrors(t *testing.T) {
	t.Parallel()
	src := "```mermaid\nflowchart LR\n    a(Process (v2)) --> b[Deploy] %% inline note\n```\n"
	tm := open(t, note(src), harness.Launch{
		Cols:   120,
		Rows:   36,
		Config: "keymap = \"the-pro\"\n[ui]\nreduced_motion = true\n",
	})
	s := tm.WaitFor("Process (v2)")
	if !s.Contains("Deploy") || strings.Contains(s.Text(), "%% inline note") && !strings.Contains(s.Text(), "a(Process (v2))") {
		t.Fatalf("diagram preview did not render cleanly:\n%s", s.Text())
	}

	tm.Press(editKey)
	tm.WaitFor("Arrows select")
	tm.WaitFor("Edit   Process (v2)")
	tm.Press("alt+l")
	tm.WaitFor("Edit   Deploy")
	tm.Press("alt+h")
	tm.WaitFor("Edit   Process (v2)")
	harness.Quit(t, tm)

	broken := "```mermaid\nflowchart TD\n    a[Start] -->\n    b[Broken\n```\n"
	tm2 := open(t, note(broken), harness.Launch{Cols: 120, Rows: 36})
	tm2.WaitFor("flowchart TD")
	tm2.Press(editKey)
	tm2.WaitFor("Esc back to Write")
	s2 := tm2.WaitFor("Line ")
	if s2.Contains("Nothing to draw yet") {
		t.Fatalf("broken diagram still shows empty placeholder:\n%s", s2.Text())
	}
	harness.Quit(t, tm2)
}
