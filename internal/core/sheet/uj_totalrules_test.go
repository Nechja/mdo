package sheet

import "testing"

func ledger(rows ...[]string) *Sheet {
	return FromRows(append([][]string{{"Item", "Cost", "Note"}}, rows...))
}

func TestUJOnlyASummaryTypedRightAboveATotalIsOfferedOutOfIt(t *testing.T) {
	cases := []struct {
		name   string
		sheet  *Sheet
		edited string
		offer  []string
	}{
		{"shipping on the items", ledger(
			[]string{"Widget", "10"}, []string{"Gadget", "20"},
			[]string{"Shipping", "=ROUND((B2+B3)*0.1,2)"}, []string{"Total", "=SUM(B2:B4)"}), "B4", nil},
		{"tax line", ledger(
			[]string{"Widget", "10"}, []string{"Gadget", "20"},
			[]string{"Tax", "=SUM(B2:B3)*0.2"}, []string{"Total", "=SUM(B2:B4)"}), "B4", nil},
		{"discount line", ledger(
			[]string{"Widget", "10"}, []string{"Gadget", "20"},
			[]string{"Discount", "=-(B2+B3)/10"}, []string{"Total", "=SUM(B2:B4)"}), "B4", nil},
		{"a plain number", ledger(
			[]string{"Widget", "10"}, []string{"Gadget", "20"},
			[]string{"Extra", "5"}, []string{"Total", "=SUM(B2:B4)"}), "B4", nil},
		{"a mean above the total", ledger(
			[]string{"Rent", "1000"}, []string{"Food", "700"}, []string{"Fun", "350"},
			[]string{"Mean", "=AVERAGE(B2:B4)"}, []string{"Total", "=SUM(B2:B5)"}), "B5", []string{"B6"}},
		{"a mean that does not end right above itself", ledger(
			[]string{"Rent", "1000"}, []string{"Food", "700"}, []string{"Fun", "350"},
			[]string{"Mean", "=AVERAGE(B2:B3)"}, []string{"Total", "=SUM(B2:B5)"}), "B5", nil},
		{"a quarter sum inside the year", ledger(
			[]string{"Jan", "1"}, []string{"Feb", "2"}, []string{"Mar", "3"},
			[]string{"Q1", "=SUM(B2:B4)"}, []string{"Year", "=SUM(B2:B5)"}), "B5", []string{"B6"}},
		{"subtotal blocks under a grand total of subtotals", ledger(
			[]string{"A1", "1"}, []string{"A2", "2"}, []string{"Sub A", "=SUM(B2:B3)"},
			[]string{"B1", "4"}, []string{"B2", "8"}, []string{"Sub B", "=SUM(B5:B6)"},
			[]string{"Grand", "=B4+B7"}), "B7", nil},
		{"a total that stops above the summary already", ledger(
			[]string{"Rent", "1000"}, []string{"Food", "700"}, []string{"Fun", "350"},
			[]string{"Mean", "=AVERAGE(B2:B4)"}, []string{"Total", "=SUM(B2:B4)"}), "B5", nil},
	}
	for _, c := range cases {
		before := c.sheet.Lines()
		var got []string
		for _, ref := range c.sheet.TotalsCounting(at(t, c.edited)) {
			got = append(got, ref.String())
		}
		if len(got) != len(c.offer) || (len(got) > 0 && got[0] != c.offer[0]) {
			t.Errorf("%s: offered %v, want %v", c.name, got, c.offer)
		}
		if after := c.sheet.Lines(); len(after) != len(before) || after[len(after)-1] != before[len(before)-1] {
			t.Errorf("%s: asking rewrote the sheet", c.name)
		}
	}
}

func TestUJLeavingASummaryOutOfATotalRewritesOnlyWhenStillTrue(t *testing.T) {
	s := ledger(
		[]string{"Rent", "1000"}, []string{"Food", "700"}, []string{"Fun", "350"},
		[]string{"Mean", "=AVERAGE(B2:B4)"}, []string{"Total", "=SUM(B2:B5)"})
	total, mean := at(t, "B6"), at(t, "B5")
	if v := s.Value(total); v.Num == 2050 {
		t.Fatalf("nothing changes before the user asks: %+v", v)
	}
	if err := s.LeaveOutOfTotal(total, mean.Row); err != nil {
		t.Fatal(err)
	}
	if got, v := s.Text(total), s.Value(total); got != "=SUM(B2:B4)" || v.Num != 2050 {
		t.Fatalf("the total stops above the mean: %q %+v", got, v)
	}
	if err := s.LeaveOutOfTotal(total, mean.Row); err == nil {
		t.Fatal("a second run finds nothing to change")
	}
	if _, err := s.SetCell(total, "=SUM(B2:B5)*2"); err != nil {
		t.Fatal(err)
	}
	if err := s.LeaveOutOfTotal(total, mean.Row); err == nil || s.Text(total) != "=SUM(B2:B5)*2" {
		t.Fatalf("a total the user changed since is left alone: %q", s.Text(total))
	}
}

func TestUJOnlyAPureColumnTotalCanBeShortOrExtended(t *testing.T) {
	cases := []struct {
		name  string
		sheet *Sheet
		short []string
	}{
		{"balance after a deduction", ledger(
			[]string{"In", "10"}, []string{"In", "20"}, []string{"Out", "5"},
			[]string{"Balance", "=SUM(B2:B3)-B4"}), nil},
		{"tax on a subtotal", ledger(
			[]string{"Widget", "10"}, []string{"Gadget", "20"}, []string{"Extra", "5"},
			[]string{"Tax", "=SUM(B2:B3)*0.2"}), nil},
		{"share of the total", ledger(
			[]string{"Rent", "1000", "=B2/SUM($B$2:$B$4)"}, []string{"Food", "700", "=B3/SUM($B$2:$B$4)"},
			[]string{"Fun", "350", "=B4/SUM($B$2:$B$4)"}), nil},
		{"running balance", ledger(
			[]string{"Mon", "10", "=B2"}, []string{"Tue", "20", "=C2+B3"}, []string{"Wed", "5", "=C3+B4"}), nil},
		{"a totals column on the right", ledger(
			[]string{"Rent", "1000", "=SUM(B2:B2)"}, []string{"Food", "700", "=SUM(B3:B3)"}), nil},
		{"a shipping line between the items and the total", ledger(
			[]string{"Widget", "10"}, []string{"Gadget", "20"},
			[]string{"Shipping", "=ROUND((B2+B3)*0.1,2)"}, []string{"Total", "=SUM(B2:B3)"}), nil},
		{"a plain total that stops short", ledger(
			[]string{"Travel", "500"}, []string{"Training", "300"}, []string{"Software", "200"},
			[]string{"Total", "=SUM(B2:B3)"}), []string{"B5"}},
		{"a plain average that stops short", ledger(
			[]string{"Travel", "500"}, []string{"Training", "300"}, []string{"Software", "200"},
			[]string{"Mean", "=average(b2:b3)"}), []string{"B5"}},
	}
	for _, c := range cases {
		var got []string
		for _, short := range c.sheet.ShortTotals() {
			got = append(got, short.Cell.String())
			before := c.sheet.Value(short.Cell).Num
			if err := c.sheet.ExtendTotal(short); err != nil {
				t.Errorf("%s: %v", c.name, err)
			}
			if c.sheet.Value(short.Cell).Num == before {
				t.Errorf("%s: extending did not add the left-out row", c.name)
			}
		}
		if len(got) != len(c.short) || (len(got) > 0 && got[0] != c.short[0]) {
			t.Errorf("%s: short %v, want %v", c.name, got, c.short)
		}
	}
}

func TestUJSortKeepsDerivedFooterLinesButSortsDerivedDataRows(t *testing.T) {
	cases := []struct {
		name string
		rows [][]string
		last int
	}{
		{"tax then total", [][]string{{"Pear", "3"}, {"Kiwi", "2"}, {"Tax", "=(B2+B3)*0.2"}, {"Total", "=SUM(B2:B4)"}}, 3},
		{"discount then total", [][]string{{"Pear", "3"}, {"Kiwi", "2"}, {"Discount", "=-SUM(B2:B3)/10"}, {"Total", "=SUM(B2:B4)"}}, 3},
		{"running balance", [][]string{{"Pear", "3", "=B2"}, {"Kiwi", "2", "=C2+B3"}, {"Fig", "4", "=C3+B4"}}, 4},
		{"share of total", [][]string{{"Pear", "3", "=B2/SUM($B$2:$B$4)"}, {"Kiwi", "2", "=B3/SUM($B$2:$B$4)"}, {"Fig", "4", "=B4/SUM($B$2:$B$4)"}}, 4},
	}
	for _, c := range cases {
		if _, last := ledger(c.rows...).SortableRows(); last+1 != c.last {
			t.Errorf("%s: sortable rows end at row %d, want %d", c.name, last+1, c.last)
		}
	}
}
