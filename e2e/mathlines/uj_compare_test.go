package mathlines_test

import (
	"testing"
)

func TestUJCompareASheetWithItsSavedVersion(t *testing.T) {
	t.Parallel()
	tm := openGrid(t, setup{cols: 140, rows: 36, config: autosaveOff})
	tm.Press("right")
	tm.WaitFor("Cell B2")
	tm.Type("999")
	tm.Press("enter")
	tm.WaitFor("Cell B3")
	tm.Press("f1")
	tm.WaitFor("Type a command")
	tm.Type("Compare with Saved")
	tm.WaitFor("Compare with Saved Version")
	tm.Press("enter")
	s := tm.WaitFor("Budget.md · Saved → Now")
	for _, want := range []string{"| Jan   |   1200 |", "999", "change 1 of 1"} {
		if !s.Contains(want) {
			t.Fatalf("sheet compare lacks %q:\n%s", want, s.Text())
		}
	}
	tm.Press("esc")
	tm.WaitGone("Saved → Now")
	quitDiscarding(t, tm)
}
