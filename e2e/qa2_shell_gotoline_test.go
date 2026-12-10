package e2e

import (
	"testing"
)

func TestQA2GoToLineFromTheOutlineReturnsToTheEditor(t *testing.T) {
	t.Parallel()
	tm := start(t, launch{args: []string{"Long.md"}, config: autosaveOff})
	tm.WaitFor("# Long file")
	tm.ClickText("≡ Outline")
	tm.WaitFor("Section 1")
	tm.Press("ctrl+g")
	tm.WaitFor("Go to Line")
	tm.Type("5")
	tm.Press("enter")
	tm.WaitGone("Go to Line")
	chromeStatusHas(tm, "Ln 5, Col 1")
	tm.Type("Z")
	tm.WaitFor("ZLine 3: the quick")
	quit2(t, tm, dontSave)
}
