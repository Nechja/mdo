package mathlines

import (
	"testing"

	"mdoffice/internal/core/locale"
)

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
	got := cellChanges(savedBudget, editedBudget, 2, "→", locale.Locale{})
	want := "Software added · Training Actual 300 → 1100 · 2 more"
	if got != want {
		t.Fatalf("got  %q\nwant %q", got, want)
	}
	if got := cellChanges(savedBudget, savedBudget, 2, "→", locale.Locale{}); got != "" {
		t.Fatalf("no changes, no note: %q", got)
	}
}

const wk49 = `# Team Budget wk49

| Item      | Budget | Actual |
|-----------|-------:|-------:|
| Travel    |    500 |    420 |
| Software  |    300 |    250 |
| Catering  |    200 |    180 |
| Total     | =SUM(B2:B4) | =SUM(C2:C4) |
`

const teamNow = `# Team Budget

| Category  | Budget | Actual | Difference |
| --------- | -----: | -----: | ---------: |
| Travel    |    500 |    420 | =B2-C2 |
| Software  |    300 |    250 | =B3-C3 |
| Printing  |    150 |     90 | =B4-C4 |
| Total     | =SUM(B2:B3) | =SUM(C2:C3) | =SUM(D2:D3) |
`

func TestUJCompareWithAnotherNoteNamesTheChangedValues(t *testing.T) {
	got := cellChanges(wk49, teamNow, 2, "→", locale.Locale{})
	want := "Printing added · Total Budget 1000 → 800 · 2 more"
	if got != want {
		t.Fatalf("got  %q\nwant %q", got, want)
	}
}
