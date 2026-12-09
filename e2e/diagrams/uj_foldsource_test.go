package diagrams

import (
	"testing"

	"mdoffice/e2e/harness"
)

func TestUJWriteShowsTheDiagramWithItsTextFolded(t *testing.T) {
	t.Parallel()
	tm := open(t, note(tall), harness.Launch{Cols: 160, Rows: 30, Config: "[plugins.diagrams]\nfold_source = true\n"})
	tm.WaitFor("flowchart · 3 nodes LR · Alt+Shift+M to edit")
	tm.WaitFor("│ Review ")
	tm.WaitFor("After the diagram.")
	tm.ExpectNoText("b --> c[Ship]")
	tm.Press("ctrl+g")
	tm.WaitFor("Go to Line")
	tm.Type("5")
	tm.Press("enter")
	tm.WaitFor("Ln 5, Col 1")
	tm.Press("alt+}")
	tm.WaitFor("b --> c[Ship]")
	tm.Press("alt+{")
	tm.WaitGone("b --> c[Ship]")
	tm.WaitFor("│ Review ")
	harness.Quit(t, tm)
}
