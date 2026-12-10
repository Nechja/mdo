package mathlines_test

import (
	"testing"

	"mdoffice/e2e/harness"
)

const wk49Budget = `# Team Budget wk49

| Item      | Budget | Actual |
|-----------|-------:|-------:|
| Travel    |    500 |    420 |
| Software  |    300 |    250 |
| Catering  |    200 |    180 |
| Total     | =SUM(B2:B4) | =SUM(C2:C4) |
`

const teamBudgetNow = `# Team Budget

| Category  | Budget | Actual | Difference |
| --------- | -----: | -----: | ---------: |
| Travel    |    500 |    420 | =B2-C2 |
| Software  |    300 |    250 | =B3-C3 |
| Printing  |    150 |     90 | =B4-C4 |
| Total     | =SUM(B2:B4) | =SUM(C2:C4) | =SUM(D2:D4) |
`

func TestUJCompareASheetWithAnotherNoteNamesTheChangedValues(t *testing.T) {
	t.Parallel()
	tm := start(t, setup{files: map[string]string{"Team Budget.md": teamBudgetNow, "Budgets/Team Budget wk49.md": wk49Budget}, args: []string{"Team Budget.md"}, config: autosaveOff, cols: 120})
	tm.WaitFor("# Team Budget")
	harness.RunPalette(tm, "compare another note", "Compare with Another Note…")
	tm.WaitFor("Compare Team Budget.md with")
	tm.Type("wk49")
	tm.WaitFor("⌕ wk49")
	tm.Press("enter")
	tm.WaitFor("Budgets/Team Budget wk49.md → Team Budget.md")
	tm.WaitFor("Printing added · Total Budget 1000 → 950")
	tm.Press("esc")
	harness.Quit(t, tm)
}
