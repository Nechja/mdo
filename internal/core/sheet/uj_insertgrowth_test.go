package sheet

import "testing"

func texts(s *Sheet, refs ...string) map[string]string {
	out := map[string]string{}
	for _, name := range refs {
		ref, _ := ParseRef(name)
		out[name] = s.Text(ref)
	}
	return out
}

func expectTexts(t *testing.T, label string, s *Sheet, want map[string]string) {
	t.Helper()
	for name, text := range want {
		ref, _ := ParseRef(name)
		if got := s.Text(ref); got != text {
			t.Errorf("%s: %s = %q, want %q", label, name, got, text)
		}
	}
}

func TestUJInsertingARowAboveATotalLeavesRowTotalsOnTheirOwnRow(t *testing.T) {
	cases := []struct {
		name  string
		rows  [][]string
		at    int
		want  map[string]string
		value map[string]string
	}{
		{
			"timesheet with a total column and a total row",
			[][]string{
				{"Task", "Mon", "Tue", "Wed", "Thu", "Fri", "Hours"},
				{"Design", "1", "2", "0.5", "", "", "=SUM(B2:F2)"},
				{"Build", "", "", "3", "4", "2.25", "=SUM(B3:F3)"},
				{"Total", "", "", "", "", "", "=SUM(G2:G3)"},
			},
			3,
			map[string]string{"G2": "=SUM(B2:F2)", "G3": "=SUM(B3:F3)", "G4": "=SUM(B4:F4)", "G5": "=SUM(G2:G4)"},
			map[string]string{"G5": "12.75", "G4": "0"},
		},
		{
			"german labels, total directly under the data",
			[][]string{
				{"Posten", "Jan", "Feb", "Summe"},
				{"Miete", "900", "900", "=SUM(B2:C2)"},
				{"Gesamt", "=SUM(B2:B2)", "=SUM(C2:C2)", "=SUM(D2:D2)"},
			},
			2,
			map[string]string{"D2": "=SUM(B2:C2)", "D3": "=SUM(B3:C3)", "B4": "=SUM(B2:B3)", "D4": "=SUM(D2:D3)"},
			map[string]string{"D4": "1800"},
		},
		{
			"a corrected row with a single reference above the total",
			[][]string{
				{"Item", "Cost", "Corrected"},
				{"Paper", "10", "=B2*1.1"},
				{"Ink", "20", "=B3*1.1"},
				{"合計", "=SUM(B2:B3)", "=SUM(C2:C3)"},
			},
			3,
			map[string]string{"C3": "=B3*1.1", "C4": "=B4*1.1", "B5": "=SUM(B2:B4)", "C5": "=SUM(C2:C4)"},
			map[string]string{"B5": "30"},
		},
	}
	for _, c := range cases {
		s := FromRows(c.rows)
		if err := s.InsertRowAbove(c.at); err != nil {
			t.Fatalf("%s: %v", c.name, err)
		}
		s.FillFormulasFromAbove(c.at)
		expectTexts(t, c.name, s, c.want)
		for name, value := range c.value {
			ref, _ := ParseRef(name)
			if got := s.Display(ref); got != value {
				t.Errorf("%s: %s shows %q, want %q", c.name, name, got, value)
			}
		}
	}
}

func TestUJInsertingInsideSubtotalBlocksGrowsOnlyThatBlock(t *testing.T) {
	s := FromRows([][]string{
		{"Line", "Amount"},
		{"A1", "1"},
		{"A2", "2"},
		{"Subtotal A", "=SUM(B2:B3)"},
		{"B1", "10"},
		{"B2", "20"},
		{"Subtotal B", "=SUM(B5:B6)"},
		{"Grand", "=B4+B7"},
	})
	if err := s.InsertRowAbove(3); err != nil {
		t.Fatal(err)
	}
	expectTexts(t, "after a row at the end of block A", s, map[string]string{
		"B5": "=SUM(B2:B4)", "B8": "=SUM(B6:B7)", "B9": "=B5+B8",
	})
	if got := s.Display(Ref{Col: 1, Row: 8}); got != "33" {
		t.Errorf("grand total %q", got)
	}
}

func TestUJAddingAColumnBeforeARowTotalExtendsIt(t *testing.T) {
	s := FromRows([][]string{
		{"Task", "Mon", "Tue", "Wed", "Hours", "Rate", "Amount"},
		{"Design", "1", "2", "3", "=SUM(B2:D2)", "50", "=E2*F2"},
		{"Build", "4", "", "1", "=SUM(B3:D3)", "40", "=E3*F3"},
		{"Total", "=SUM(B2:B3)", "=SUM(C2:C3)", "=SUM(D2:D3)", "=SUM(E2:E3)", "", "=SUM(G2:G3)"},
	})
	if err := s.InsertColumnLeftOf(4); err != nil {
		t.Fatal(err)
	}
	expectTexts(t, "a Thursday column", s, map[string]string{
		"F2": "=SUM(B2:E2)", "F3": "=SUM(B3:E3)",
		"D4": "=SUM(D2:D3)", "E4": "", "F4": "=SUM(F2:F3)",
		"H2": "=F2*G2", "H4": "=SUM(H2:H3)",
	})
	s.SetCell(at(t, "E2"), "2")
	if got := s.Display(at(t, "H2")); got != "400" {
		t.Errorf("amount after a Thursday hour = %q", got)
	}
}

func TestUJAColumnBeforeAPlainProductColumnGrowsNothing(t *testing.T) {
	s := FromRows([][]string{
		{"Item", "Qty", "Price", "Amount"},
		{"Pen", "2", "3", "=B2*C2"},
		{"Total", "=SUM(B2:B2)", "", "=SUM(D2:D2)"},
	})
	if err := s.InsertColumnLeftOf(3); err != nil {
		t.Fatal(err)
	}
	expectTexts(t, "a column before amount", s, map[string]string{
		"E2": "=B2*C2", "B3": "=SUM(B2:B2)", "E3": "=SUM(E2:E2)",
	})
}

func TestUJExtendingGrowsOnlyRangesAlongTheInsert(t *testing.T) {
	checkRewrites(t, "extend rows at row 4 from E1", at(t, "E1"), func(s *Sheet) error { return s.ExtendRows(3) }, []rewriteCase{
		{"=SUM(A3:D3)", "=SUM(A3:D3)"},
		{"=SUM(3:3)", "=SUM(3:3)"},
		{"=SUM(A2:D3)", "=SUM(A2:D4)"},
	})
	checkRewrites(t, "row total beside its single day", at(t, "C3"), func(s *Sheet) error { return s.ExtendRows(3) }, []rewriteCase{
		{"=SUM(B3:B3)", "=SUM(B3:B3)"},
	})
	checkRewrites(t, "extend columns at D from A2", at(t, "A2"), func(s *Sheet) error { return s.ExtendColumns(3) }, []rewriteCase{
		{"=SUM(B2:C2)", "=SUM(B2:D2)"},
		{"=SUM(C1:C4)", "=SUM(C1:C4)"},
		{"=SUM(C2:C2)", "=SUM(C2:D2)"},
		{"=SUM(C:C)", "=SUM(C:C)"},
		{"=SUM(B:C)", "=SUM(B:D)"},
		{"=C2+D2", "=C2+E2"},
	})
	checkRewrites(t, "column total below a single cell", at(t, "A5"), func(s *Sheet) error { return s.ExtendColumns(3) }, []rewriteCase{
		{"=SUM(C2:C2)", "=SUM(C2:C2)"},
		{"=SUM(D2:D2)", "=SUM(E2:E2)"},
	})
}

func TestUJARowTotalThatLeavesOutAColumnIsFound(t *testing.T) {
	cases := []struct {
		name  string
		rows  [][]string
		short []ShortTotal
	}{
		{"an added Friday", [][]string{{"Task", "Mon", "Tue", "Fri", "Hours"}, {"Design", "1", "2", "4", "=SUM(B2:C2)"}},
			[]ShortTotal{{Cell: Ref{Col: 4, Row: 1}, Range: "B2:C2", From: 3, Through: 3, Across: true}}},
		{"a text gap", [][]string{{"Task", "Mon", "Tue", "Note", "Hours"}, {"Design", "1", "2", "late", "=SUM(B2:C2)"}}, nil},
		{"a product between", [][]string{{"Task", "Mon", "Tue", "Both", "Hours"}, {"Design", "1", "2", "=B2*C2", "=SUM(B2:C2)"}}, nil},
		{"a balance is not a pure total", [][]string{{"Task", "Mon", "Tue", "Fri", "Hours"}, {"Design", "1", "2", "4", "=SUM(B2:C2)-D2"}}, nil},
	}
	for _, c := range cases {
		s := FromRows(c.rows)
		got := s.ShortTotals()
		if len(got) != len(c.short) || len(got) > 0 && got[0] != c.short[0] {
			t.Errorf("%s: short %+v, want %+v", c.name, got, c.short)
			continue
		}
		if len(got) == 0 {
			continue
		}
		if err := s.ExtendTotal(got[0]); err != nil {
			t.Fatalf("%s: %v", c.name, err)
		}
		if text := s.Text(got[0].Cell); text != "="+"SUM("+got[0].Extended()+")" {
			t.Errorf("%s: extended to %q", c.name, text)
		}
		if got := s.Display(Ref{Col: 4, Row: 1}); got != "7" {
			t.Errorf("%s: hours now %q", c.name, got)
		}
	}
}
