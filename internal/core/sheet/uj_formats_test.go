package sheet

import (
	"strings"
	"testing"
)

func shownColumn(s *Sheet, col int) string {
	var out []string
	for row := 1; row < s.Rows(); row++ {
		out = append(out, s.Shown(Ref{Col: col, Row: row}))
	}
	return strings.Join(out, " ")
}

func TestUJWrappingFunctionsKeepTheFormatOfTheirCells(t *testing.T) {
	s := FromRows([][]string{
		{"Item", "Price", "Result"},
		{"Pen", "$2.50", "=ROUND(B2*1.07,2)"},
		{"Ink", "-€1.25", "=ABS(B3)"},
		{"Box", "1,250", "=ROUND(B4/3,0)"},
		{"Fee", "$3.10", "=MAX(B2,B5)"},
		{"Cap", "$9.99", "=FLOOR(B6,1)"},
		{"Raw", "3.333", "=ROUND(B7,1)"},
	})
	want := "$2.68 €1.25 417 $3.10 $9.00 3.3"
	if got := shownColumn(s, 2); got != want {
		t.Errorf("results %q, want %q", got, want)
	}
}

func TestUJCountsAreWholeNumbersBesideDecimals(t *testing.T) {
	s := FromRows([][]string{
		{"Stat", "Value"},
		{"a", "1"}, {"b", "2"}, {"c", "4"},
		{"Mean", "=AVERAGE(B2:B4)"},
		{"n", "=COUNT(B2:B4)"},
		{"filled", "=COUNTA(A2:A4)"},
		{"big", "=COUNTIF(B2:B4,\">1\")"},
	})
	if got := shownColumn(s, 1); got != "1 2 4 2.33 3 3 2" {
		t.Errorf("column shows %q", got)
	}
}

func TestUJTotalsShowTheDecimalsOfTheirInputs(t *testing.T) {
	cases := []struct {
		name  string
		rows  [][]string
		col   int
		want  string
		comma bool
	}{
		{"whole hours stay whole", [][]string{{"Day", "Hours"}, {"Mon", "3"}, {"Tue", "4"}, {"Total", "=SUM(B2:B3)"}}, 1, "3 4 7", false},
		{"half hours", [][]string{{"Day", "Hours"}, {"Mon", "3"}, {"Tue", "2.5"}, {"Total", "=SUM(B2:B3)"}}, 1, "3 2.5 5.5", false},
		{"prices with cents", [][]string{{"Item", "Qty", "Price", "Line"}, {"a", "2", "0.20", "=B2*C2"}, {"b", "5", "1.00", "=B3*C3"}, {"Summe", "", "", "=SUM(D2:D3)"}}, 3, "0.40 5.00 5.40", false},
		{"decimal comma", [][]string{{"Posten", "Wert"}, {"a", "0,20"}, {"b", "0,30"}, {"Summe", "=SUM(B2:B3)"}}, 1, "0,20 0,30 0,50", true},
	}
	for _, c := range cases {
		s := FromRows(c.rows, WithDecimalComma(c.comma))
		if got := shownColumn(s, c.col); got != c.want {
			t.Errorf("%s: %q, want %q", c.name, got, c.want)
		}
		records := s.Records(ExportValues)
		var exported []string
		for _, record := range records[1:] {
			exported = append(exported, record[c.col])
		}
		if got := strings.Join(exported, " "); got != c.want {
			t.Errorf("%s: exported %q, want %q", c.name, got, c.want)
		}
	}
}
