package mathlines_test

import (
	"strings"
	"testing"

	"mdoffice/e2e/harness"
)

func TestUJFirstTimeUserBuildsBudgetWithModernFormulasAndEsc(t *testing.T) {
	t.Parallel()
	tm := start(t, setup{
		files:  map[string]string{"Monthly.md": "# Monthly Budget\n\nPlanning notes.\n"},
		args:   []string{"Monthly.md"},
		cols:   140,
		rows:   36,
		config: autosaveOff,
	})
	tm.WaitFor("# Monthly Budget")

	clickMenu(t, tm, "View")
	tm.ClickText("Open As")
	tm.WaitFor("Mathlines")
	tm.ClickText("Mathlines")
	tm.WaitFor("Columns × rows")
	tm.ExpectNoText("view is not available")
	tm.Press("ctrl+a")
	tm.Type("4x4")
	tm.Press("enter")
	tm.WaitFor("Cell A1")
	tm.WaitFor("4 rows × 4 columns")

	typeRows(tm, [][]string{
		{"Category", "Qty", "Price", "Subtotal"},
		{"Coffee", "3", "5", "=B2*C2"},
		{"Lunch", "2", "12", "=B3*C3"},
	})

	jump(tm, "A4")
	tm.Type("SumCheck")
	tm.Press("tab")
	tm.Type("=su")
	tm.WaitFor("SUM(value1, [value2], ...)")
	tm.Press("enter")
	tm.WaitFor("fx =SUM(")
	tm.Type("D2:D3)")
	tm.Press("enter")
	tm.WaitFor("39")

	jump(tm, "C4")
	tm.Type("=SUMPRODUCT(B2:B3,C2:C3)")
	tm.Press("enter")
	tm.WaitFor("39")

	jump(tm, "D4")
	tm.Type("=IF(B2 != 0, IFNA(D2, 0), 0)")
	tm.Press("enter")
	tm.WaitFor("15")

	tm.Press("alt+r")
	tm.WaitFor("5 rows × 4 columns")
	jump(tm, "A5")
	tm.Type("Tax")
	tm.Press("tab")
	tm.Type("=15%")
	tm.Press("enter")
	tm.WaitFor("15%")

	jump(tm, "C5")
	tm.Type("=SUMIF(B2:B3)")
	tm.Press("enter")
	jump(tm, "C5")
	tm.WaitFor("SUMIF needs 2 to 3 arguments, got 1")
	tm.Type("=ROUND(C4*B5, 2)")
	tm.Press("enter")
	tm.WaitFor("5.85")

	jump(tm, "A5")
	menuPick(t, tm, "Insert", "Insert Total Row")
	tm.WaitFor("6 rows × 4 columns")
	tm.WaitFor("Total")

	jump(tm, "A2")
	tm.Press("shift+right", "shift+down")
	tm.WaitFor("Range A2:B3")
	tm.Press("esc")
	tm.WaitFor("Selection cleared, Esc again returns to Write")
	tm.WaitFor("Cell B3")
	tm.Press("esc")
	tm.WaitFor("# Monthly Budget")
	tm.WaitFor("→ 39")
	tm.WaitFor("→ 15%")
	tm.WaitFor("→ 5.85")

	got := save(t, tm, "Monthly.md")
	for _, want := range []string{"=SUM(D2:D3)", "=SUMPRODUCT(B2:B3,C2:C3)", "=IF(B2 != 0, IFNA(D2, 0), 0)", "=15%"} {
		if !strings.Contains(got, want) {
			t.Fatalf("saved budget missing %q:\n%s", want, got)
		}
	}
	harness.Quit(t, tm)
}

func TestUJMathlinesGridRespectsTheProKeymapPreset(t *testing.T) {
	t.Parallel()
	tm := openGrid(t, setup{
		config: "keymap = \"the-pro\"\n[ui]\nreduced_motion = true\n" + autosaveOff,
		cols:   120,
		rows:   32,
	})
	tm.WaitFor("Cell A2")
	tm.Press("alt+j")
	tm.WaitFor("Cell A3")
	tm.Press("alt+l")
	tm.WaitFor("Cell B3")
	tm.Press("alt+k")
	tm.WaitFor("Cell B2")
	tm.Press("alt+h")
	tm.WaitFor("Cell A2")
	tm.ExpectNoText("Budget.md ●")
	harness.Quit(t, tm)
}
