package diagrams

import (
	"strings"
	"testing"

	"mdoffice/e2e/harness"
)

func TestQC5PinMermaidInAListItemIsPreviewed(t *testing.T) {
	t.Parallel()
	doc := "# Notes\n\nBefore the diagram.\n\n1. Step one\n\n    ```mermaid\n    flowchart LR\n      a[Alpha] --> b[Beta]\n    ```\n\nAfter the diagram.\n"
	tm := open(t, doc, harness.Launch{Cols: 120, Rows: 30})
	tm.WaitFor("flowchart · 2 nodes LR")
}

func renameKeepsPrefix(t *testing.T, doc, prefix string) {
	t.Helper()
	tm := openEditor(t, doc, harness.Launch{Cols: 140, Rows: 40})
	tm.WaitFor("Edit   Alpha")
	tm.Press("f2")
	tm.WaitFor("Type the label")
	tm.Press("ctrl+u")
	tm.Type("Gamma")
	tm.Press("enter")
	tm.WaitFor("Renamed to Gamma")
	tm.Press("esc")
	got := save(t, tm)
	lines := strings.Split(got, "\n")
	start, end := -1, -1
	for i, line := range lines {
		switch {
		case strings.HasSuffix(line, "```mermaid"):
			start = i
		case start >= 0 && end < 0 && i > start && strings.TrimLeft(line, "> ") == "```":
			end = i
		}
	}
	if start < 0 || end < 0 {
		t.Fatalf("the diagram lost its fences:\n%s", got)
	}
	blank := strings.TrimRight(prefix, " ")
	for _, line := range lines[start : end+1] {
		if !strings.HasPrefix(line, blank) || (line != blank && !strings.HasPrefix(line, prefix)) {
			t.Fatalf("line %q lost the container prefix %q:\n%s", line, prefix, got)
		}
	}
	if !strings.Contains(got, "Gamma") || strings.Contains(got, "Alpha") {
		t.Fatalf("the rename was not written:\n%s", got)
	}
}

func TestRenamingANodeInAQuotedDiagramKeepsTheQuote(t *testing.T) {
	t.Parallel()
	doc := "# Notes\n\nBefore the diagram.\n\n> ```mermaid\n> flowchart LR\n>\n>   a[Alpha] --> b[Beta]\n> ```\n\nAfter the diagram.\n"
	renameKeepsPrefix(t, doc, "> ")
}

func TestRenamingANodeInAListItemDiagramKeepsTheIndent(t *testing.T) {
	t.Parallel()
	doc := "# Notes\n\nBefore the diagram.\n\n1. Step one\n\n    ```mermaid\n    flowchart LR\n\n      a[Alpha] --> b[Beta]\n    ```\n\nAfter the diagram.\n"
	renameKeepsPrefix(t, doc, "    ")
}

func TestAnUnclosedFenceInsideACommentDoesNotHideTheDiagramAfterIt(t *testing.T) {
	t.Parallel()
	doc := "# Notes\n\nBefore the diagram.\n\n<!-- draft\n```\n-->\n\n```mermaid\nflowchart LR\n  a[Alpha] --> b[Beta]\n```\n\nAfter the diagram.\n"
	tm := open(t, doc, harness.Launch{Cols: 120, Rows: 30})
	tm.WaitFor("flowchart · 2 nodes LR")
	tm.Press("alt+shift+m")
	tm.WaitFor("Arrows select")
}
