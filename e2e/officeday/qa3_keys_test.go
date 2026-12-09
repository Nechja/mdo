package officeday_test

import (
	"testing"

	"mdoffice/e2e/rig"
)

func TestQA3SpreadsheetHabitsFromExcelWorkInTheGrid(t *testing.T) {
	t.Parallel()
	tm := openLedger(t, day{})
	tm.Press("ctrl+shift+down")
	tm.WaitFor("Range A2:A6")
	tm.Press("esc")
	tm.WaitFor("Cell A6")
	tm.ExpectText("¶ Write")

	goToCell(tm, "B2")
	tm.Type("$99")
	tm.Press("tab")
	tm.WaitFor("Cell C2")
	tm.Press("f2")
	tm.Type("s")
	tm.Press("enter")
	tm.WaitFor("Foods")
	tm.WaitFor("$1,333.99")

	goToCell(tm, "C3")
	tm.Press("shift+down", "shift+down")
	tm.Press("ctrl+d")
	tm.WaitFor("Range C3:C5")
	tm.WaitForFunc("Ctrl+D to fill the category down", func(s *rig.Screen) bool { return len(s.FindAll("│ Fuel ")) == 3 })
	tm.Press("delete")
	tm.WaitGone("Fuel")
	tm.Press("ctrl+z")
	tm.WaitFor("Fuel")
	tm.Press("esc")
	tm.WaitFor("Cell C3")
	tm.Press("esc")
	tm.WaitGone("¶ Write")
	tm.WaitFor("| 2026-11-02 | $30.00    | Fuel     |")
}
