package mathlines

import "testing"

const savedBudget = `# Team

| Item     | Budget | Actual |
|----------|-------:|-------:|
| Travel   |    500 |    420 |
| Training |    300 |    300 |
| Total    | =SUM(B2:B3) | =SUM(C2:C3) |
`

const editedBudget = `# Team

| Item     | Budget | Actual |
|----------|-------:|-------:|
| Software |    200 |    150 |
| Travel   |    500 |    420 |
| Training |    300 |   1100 |
| Total    | =SUM(B2:B4) | =SUM(C2:C4) |
`

func TestUJCompareNotesNameChangedCellsByRowAndColumn(t *testing.T) {
	got := cellChanges(savedBudget, editedBudget, 2, "→")
	want := "Software added · Training Actual 300 → 1100 · 2 more"
	if got != want {
		t.Fatalf("got  %q\nwant %q", got, want)
	}
	if got := cellChanges(savedBudget, savedBudget, 2, "→"); got != "" {
		t.Fatalf("no changes, no note: %q", got)
	}
}
