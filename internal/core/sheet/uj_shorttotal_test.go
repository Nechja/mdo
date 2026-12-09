package sheet

import (
	"strings"
	"testing"
)

const mergedBudget = `
| Item     | Budget | Actual |
|----------|-------:|-------:|
| Travel   |    500 |    420 |
| Training |    300 |   1100 |
| Software |    200 |    150 |
| Total    | =SUM(B2:B3) | =sum(c2:c4) |
`

func TestUJATotalThatStopsShortOfTheNumbersAboveIsFound(t *testing.T) {
	s, err := ParseTable(strings.Split(strings.Trim(mergedBudget, "\n"), "\n"))
	if err != nil {
		t.Fatal(err)
	}
	short := s.ShortTotals()
	if len(short) != 1 || short[0].Cell != (Ref{Col: 1, Row: 4}) || short[0].Range != "B2:B3" || short[0].From != 3 || short[0].Through != 3 {
		t.Fatalf("only B5 leaves out row 4: %+v", short)
	}
	if err := s.ExtendTotal(short[0]); err != nil {
		t.Fatal(err)
	}
	if got := s.Text(Ref{Col: 1, Row: 4}); got != "=SUM(B2:B4)" {
		t.Fatalf("the total now reaches the last row: %q", got)
	}
	if v := s.Value(Ref{Col: 1, Row: 4}); v.Num != 1000 {
		t.Fatalf("the extended total adds every row: %+v", v)
	}
	if len(s.ShortTotals()) != 0 {
		t.Fatalf("nothing is short any more: %+v", s.ShortTotals())
	}
}

func TestUJATotalWithATextGapAboveIsLeftAlone(t *testing.T) {
	source := strings.Replace(mergedBudget, "| Software |    200 |", "| Software |    n/a |", 1)
	s, _ := ParseTable(strings.Split(strings.Trim(source, "\n"), "\n"))
	if short := s.ShortTotals(); len(short) != 0 {
		t.Fatalf("a non-number row ends the block: %+v", short)
	}
}
