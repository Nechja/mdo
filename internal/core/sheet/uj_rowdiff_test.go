package sheet

import (
	"strings"
	"testing"
)

const teamBudget = `
| Item     | Budget | Actual |
|----------|-------:|-------:|
| Travel   |   500  |   420  |
| Training |   300  |   300  |
| Total    | =SUM(B2:B3) | =SUM(C2:C3) |
`

func changedLines(before, after string) []string {
	old := map[string]int{}
	for _, line := range strings.Split(before, "\n") {
		old[line]++
	}
	var out []string
	for _, line := range strings.Split(after, "\n") {
		if old[line] > 0 {
			old[line]--
			continue
		}
		out = append(out, line)
	}
	return out
}

func TestUJRowOperationsKeepTheBytesOfUntouchedRows(t *testing.T) {
	cases := []struct {
		name string
		edit func(s *Sheet)
		want []string
	}{
		{"insert above the total", func(s *Sheet) {
			_ = s.InsertRowAbove(3)
			_, _ = s.SetCell(Ref{Col: 0, Row: 3}, "Software")
		}, []string{"| Software |        |        |", "| Total    | =SUM(B2:B4) | =SUM(C2:C4) |"}},
		{"append at the end", func(s *Sheet) {
			_ = s.InsertRow(4)
			_, _ = s.SetCell(Ref{Col: 0, Row: 4}, "Note")
		}, []string{"| Note     |        |        |"}},
		{"delete a row", func(s *Sheet) { _ = s.DeleteRow(1) }, []string{"| Total    | =SUM(B2:B2) | =SUM(C2:C2) |"}},
		{"move a row", func(s *Sheet) { _ = s.MoveRow(2, 1) }, nil},
		{"sort rows", func(s *Sheet) { _ = s.SortRowRange(0, true, 1, 2) }, nil},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := edited(t, teamBudget, c.edit)
			changed := changedLines(teamBudget, got)
			if strings.Join(changed, "\n") != strings.Join(c.want, "\n") {
				t.Fatalf("changed lines %q, want %q in:\n%s", changed, c.want, got)
			}
		})
	}
}
