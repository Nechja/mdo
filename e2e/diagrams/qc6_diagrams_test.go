package diagrams

import (
	"strings"
	"testing"

	"mdoffice/e2e/harness"
)

func TestQC6ANewlyNamedNodeStaysSelectedForTheNextAction(t *testing.T) {
	tm := openEditor(t, note(small), harness.Launch{Cols: 140, Rows: 40})
	tm.WaitFor("Edit   Start")
	tm.Press("a")
	tm.WaitFor("Type the label")
	tm.Type("絵文字 ok")
	tm.Press("enter")
	tm.WaitFor("Added 絵文字 ok")
	harness.WaitStatus(tm, "Edit   絵文字 ok")
	tm.Press("f2")
	tm.WaitFor("Type the label")
	tm.Press("ctrl+u")
	tm.Type("Renamed")
	tm.Press("enter")
	tm.WaitFor("Renamed to Renamed")
	tm.Press("esc")
	saved := save(t, tm)
	if !strings.Contains(saved, "n1[Renamed]") || !strings.Contains(saved, "a[Start]") {
		t.Fatalf("the rename did not reach the new node:\n%s", saved)
	}
	harness.Quit(t, tm)
}
