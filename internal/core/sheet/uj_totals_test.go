package sheet

import (
	"strings"
	"testing"
)

func parsed(t *testing.T, source string) *Sheet {
	t.Helper()
	s, err := ParseTable(strings.Split(strings.Trim(source, "\n"), "\n"))
	if err != nil {
		t.Fatal(err)
	}
	return s
}

const formulaColumnBudget = `
| Item     | Budget | Actual | Difference |
|----------|-------:|-------:|-----------:|
| Travel   |    500 |    420 | =B2-C2 |
| Software |    300 |    250 | =B3-C3 |
| Printing |    150 |     90 | =B4-C4 |
| Total    | =SUM(B2:B3) | =SUM(C2:C3) | =SUM(D2:D3) |
`

func TestUJATotalOfAFormulaColumnThatLeavesOutARowIsFound(t *testing.T) {
	s := parsed(t, formulaColumnBudget)
	short := s.ShortTotals()
	if len(short) != 3 {
		t.Fatalf("B5, C5 and D5 all leave out row 4: %+v", short)
	}
	if short[2].Cell != (Ref{Col: 3, Row: 4}) || short[2].Range != "D2:D3" || short[2].From != 3 || short[2].Through != 3 {
		t.Fatalf("D5 adds up the formula column and leaves out row 4: %+v", short[2])
	}
}

const meanAboveTotal = `
| Item   | Cost |
|--------|-----:|
| Rent   | 1000 |
| Food   |  700 |
| Fun    |  350 |
| Mean   | =AVERAGE(B2:B4) |
| Total  | =SUM(B2:B4) |
`

func TestUJAMeanRowBetweenTheNumbersAndTheTotalIsNotLeftOut(t *testing.T) {
	s := parsed(t, meanAboveTotal)
	if short := s.ShortTotals(); len(short) != 0 {
		t.Fatalf("a total that stops above a mean row is whole: %+v", short)
	}
}

const grownOverMean = `
| Item   | Cost |
|--------|-----:|
| Rent   | 1000 |
| Food   |  700 |
| Fun    |  350 |
| Mean   | |
| Total  | =SUM(B2:B5) |
`

func TestUJATotalThatGrewOverARowNowHoldingAnAverageStopsAboveIt(t *testing.T) {
	s := parsed(t, grownOverMean)
	mean := Ref{Col: 1, Row: 4}
	if _, err := s.SetCell(mean, "=AVERAGE(B2:B4)"); err != nil {
		t.Fatal(err)
	}
	kept := s.KeepOutOfTotalsBelow(mean)
	if len(kept) != 1 || kept[0] != (Ref{Col: 1, Row: 5}) {
		t.Fatalf("B6 is pulled back above the mean: %+v", kept)
	}
	if got := s.Text(Ref{Col: 1, Row: 5}); got != "=SUM(B2:B4)" {
		t.Fatalf("the total stops above the mean row: %q", got)
	}
	if v := s.Value(Ref{Col: 1, Row: 5}); v.Num != 2050 {
		t.Fatalf("the total adds up the costs only: %+v", v)
	}
	if again := s.KeepOutOfTotalsBelow(mean); len(again) != 0 {
		t.Fatalf("nothing more to pull back: %+v", again)
	}
}

func TestUJANumberTypedAboveTheTotalStaysInIt(t *testing.T) {
	s := parsed(t, grownOverMean)
	row := Ref{Col: 1, Row: 4}
	if _, err := s.SetCell(row, "80"); err != nil {
		t.Fatal(err)
	}
	if kept := s.KeepOutOfTotalsBelow(row); len(kept) != 0 {
		t.Fatalf("a plain number belongs in the total: %+v", kept)
	}
	if got := s.Text(Ref{Col: 1, Row: 5}); got != "=SUM(B2:B5)" {
		t.Fatalf("the total keeps the new row: %q", got)
	}
}
