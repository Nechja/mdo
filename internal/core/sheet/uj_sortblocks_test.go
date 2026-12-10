package sheet

import (
	"errors"
	"slices"
	"testing"
)

func column(s *Sheet, col int) []string {
	var out []string
	for row := 1; row < s.Rows(); row++ {
		out = append(out, s.Display(Ref{Col: col, Row: row}))
	}
	return out
}

func TestUJSortRunsOnlyWithinBlocksBetweenSummaryRows(t *testing.T) {
	cases := []struct {
		name   string
		rows   [][]string
		blocks []RowBlock
		labels []string
		values []string
	}{
		{
			"plates with a mean under each block",
			[][]string{
				{"Well", "OD"},
				{"A1", "0.52"}, {"A2", "0.61"}, {"A3", "0.48"},
				{"Mean", "=AVERAGE(B2:B4)"},
				{"B1", "0.30"}, {"B2", "0.90"},
				{"Moyenne", "=AVERAGE(B6:B7)"},
				{"Grand", "=AVERAGE(B2:B4,B6:B7)"},
			},
			[]RowBlock{{1, 3}, {5, 6}},
			[]string{"A2", "A1", "A3", "Mean", "B2", "B1", "Moyenne", "Grand"},
			[]string{"0.61", "0.52", "0.48", "0.54", "0.90", "0.30", "0.6", "0.56"},
		},
		{
			"a corrected row pointing at one reading",
			[][]string{
				{"Sample", "Reading", "Note"},
				{"s1", "4", ""}, {"s2", "9", ""}, {"s3", "1", ""},
				{"Corrected", "=B4*2", "drift"},
				{"合計", "=SUM(B2:B5)", ""},
			},
			[]RowBlock{{1, 3}},
			[]string{"s2", "s1", "s3", "Corrected", "合計"},
			[]string{"9", "4", "1", "2", "16"},
		},
		{
			"a total directly under the data with a share column",
			[][]string{
				{"Item", "Hours", "Share"},
				{"Mail", "2", "=B2/B$5"}, {"Code", "5", "=B3/B$5"}, {"Calls", "3", "=B4/B$5"},
				{"Total", "=SUM(B2:B4)", "=SUM(C2:C4)"},
			},
			[]RowBlock{{1, 3}},
			[]string{"Code", "Calls", "Mail", "Total"},
			[]string{"5", "3", "2", "10"},
		},
	}
	for _, c := range cases {
		s := FromRows(c.rows)
		if got := s.SortBlocks(); !slices.Equal(got, c.blocks) {
			t.Errorf("%s: blocks %v, want %v", c.name, got, c.blocks)
			continue
		}
		before := map[string][]string{}
		for row := 1; row < s.Rows(); row++ {
			var shown []string
			for col := 1; col < s.Columns(); col++ {
				shown = append(shown, s.Display(Ref{Col: col, Row: row}))
			}
			before[s.Text(Ref{Row: row})] = shown
		}
		if _, err := s.SortWithin(1, true, s.SortBlocks()); err != nil {
			t.Fatalf("%s: %v", c.name, err)
		}
		if got := column(s, 0); !slices.Equal(got, c.labels) {
			t.Errorf("%s: order %v, want %v", c.name, got, c.labels)
		}
		if got := column(s, 1); !slices.Equal(got, c.values) {
			t.Errorf("%s: values %v, want %v", c.name, got, c.values)
		}
		for row := 1; row < s.Rows(); row++ {
			var shown []string
			for col := 1; col < s.Columns(); col++ {
				shown = append(shown, s.Display(Ref{Col: col, Row: row}))
			}
			if label := s.Text(Ref{Row: row}); !slices.Equal(shown, before[label]) {
				t.Errorf("%s: row %s shows %v after sorting, had %v", c.name, label, shown, before[label])
			}
		}
	}
}

func TestUJSortRefusesWhenItWouldCreateAnError(t *testing.T) {
	s := FromRows([][]string{
		{"k", "v", "inverse"},
		{"a", "2", ""},
		{"b", "-2", ""},
		{"c", "5", "=1/SUM(B3:B4)"},
	})
	lines := s.Lines()
	_, err := s.SortWithin(1, true, s.SortBlocks())
	var breaks SortBreaks
	if !errors.As(err, &breaks) || breaks.Cell != (Ref{Col: 2, Row: 1}) {
		t.Fatalf("err = %v", err)
	}
	if got := s.Lines(); !slices.Equal(got, lines) {
		t.Fatalf("a refused sort changed the sheet:\n%v", got)
	}
	if got := s.Display(Ref{Col: 2, Row: 3}); got != "0.33" {
		t.Errorf("inverse shows %q", got)
	}
}

func TestUJSortedRowsKeepTheirReferencesAcrossSheets(t *testing.T) {
	book := ParseDocument([]string{
		"<!-- sheet: Data -->",
		"| k | v |",
		"| - | - |",
		"| a | 1 |",
		"| b | 3 |",
		"| c | 2 |",
		"",
		"| ref | b's value |",
		"| - | - |",
		"| x | =Data!B3 |",
	})
	if _, err := book.SortWithin(0, 1, true, book.Sheet(0).SortBlocks()); err != nil {
		t.Fatal(err)
	}
	other := book.Sheet(1)
	if got := other.Text(Ref{Col: 1, Row: 1}); got != "=Data!B2" {
		t.Errorf("foreign ref %q", got)
	}
	if got := other.Display(Ref{Col: 1, Row: 1}); got != "3" {
		t.Errorf("foreign value %q", got)
	}
}

func TestUJSortWithinASelectionSortsOnlyThoseRows(t *testing.T) {
	s := FromRows([][]string{{"k", "v"}, {"a", "3"}, {"b", "1"}, {"c", "2"}, {"d", "0"}})
	if _, err := s.SortWithin(1, false, []RowBlock{{1, 3}}); err != nil {
		t.Fatal(err)
	}
	if got := column(s, 0); !slices.Equal(got, []string{"b", "c", "a", "d"}) {
		t.Errorf("order %v", got)
	}
}

func TestUJRowsWhoseFormulasStayOnTheirOwnRowAreData(t *testing.T) {
	cases := []struct {
		name   string
		rows   [][]string
		blocks []RowBlock
	}{
		{"an empty budget", [][]string{
			{"Category", "Planned", "Actual", "Difference"},
			{"Rent", "", "", "=B2-C2"}, {"Food", "", "", "=B3-C3"}, {"Fun", "", "", "=B4-C4"},
			{"Total", "=SUM(B2:B4)", "=SUM(C2:C4)", "=SUM(D2:D4)"},
		}, []RowBlock{{1, 3}}},
		{"a roster", [][]string{
			{"Name", "Shout"},
			{"zoë", "=UPPER(A2)"}, {"Ana", "=UPPER(A3)"}, {"Émile", "=UPPER(A4)"},
		}, []RowBlock{{1, 3}}},
		{"a fresh row with only filled-in formulas", [][]string{
			{"Item", "Qty", "Price", "Line"},
			{"Pen", "2", "3", "=B2*C2"}, {"", "", "", "=B3*C3"},
			{"Total", "", "", "=SUM(D2:D3)"},
		}, []RowBlock{{1, 2}}},
	}
	for _, c := range cases {
		if got := FromRows(c.rows).SortBlocks(); !slices.Equal(got, c.blocks) {
			t.Errorf("%s: blocks %v, want %v", c.name, got, c.blocks)
		}
	}
	s := FromRows([][]string{{"Name", "Shout"}, {"zoë", "=UPPER(A2)"}, {"Ana", "=UPPER(A3)"}})
	if _, err := s.SortWithin(0, false, s.SortBlocks()); err != nil {
		t.Fatal(err)
	}
	if got := column(s, 1); !slices.Equal(got, []string{"ANA", "ZOË"}) {
		t.Errorf("shouts %v", got)
	}
}
