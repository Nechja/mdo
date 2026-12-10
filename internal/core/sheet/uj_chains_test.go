package sheet

import (
	"slices"
	"testing"
)

func ledgerRows() [][]string {
	return [][]string{
		{"Date", "In", "Out", "Balance"},
		{"Mon", "100", "", "=B2-C2"},
		{"Tue", "", "30", "=D2+B3-C3"},
		{"Wed", "50", "", "=D3+B4-C4"},
		{"Thu", "", "20", "=D4+B5-C5"},
	}
}

func TestUJARunningBalanceStaysLinkedAfterInsertingARow(t *testing.T) {
	s := FromRows(ledgerRows())
	if err := s.InsertRow(3); err != nil {
		t.Fatal(err)
	}
	expectTexts(t, "insert in the middle", s, map[string]string{
		"D3": "=D2+B3-C3", "D4": "=D3+B4-C4", "D5": "=D4+B5-C5", "D6": "=D5+B6-C6",
	})
	s.SetCell(at(t, "C4"), "5")
	if got := column(s, 3); !slices.Equal(got, []string{"100", "70", "65", "115", "95"}) {
		t.Errorf("balances %v", got)
	}
}

func TestUJARunningBalanceStaysLinkedAfterDeletingARow(t *testing.T) {
	for _, row := range []int{2, 3, 4} {
		s := FromRows(ledgerRows())
		if err := s.DeleteRow(row); err != nil {
			t.Fatal(err)
		}
		for r := 1; r < s.Rows(); r++ {
			if v := s.Value(Ref{Col: 3, Row: r}); v.Kind == KindError {
				t.Errorf("deleting row %d: D%d is %s (%s)", row+1, r+1, s.Display(Ref{Col: 3, Row: r}), s.Text(Ref{Col: 3, Row: r}))
			}
		}
		want := map[int]string{2: "130", 3: "50", 4: "120"}[row]
		if got := s.Display(Ref{Col: 3, Row: s.Rows() - 1}); got != want {
			t.Errorf("deleting row %d: closing balance %s, want %s", row+1, got, want)
		}
	}
}

func TestUJAChangeColumnInAnotherLanguageStaysLinked(t *testing.T) {
	s := FromRows([][]string{
		{"Messung", "Wert", "Änderung"},
		{"t0", "1.0", ""},
		{"t1", "1.5", "=B3-B2"},
		{"t2", "2.5", "=B4-B3"},
		{"t3", "2.0", "=B5-B4"},
	})
	if err := s.InsertRow(3); err != nil {
		t.Fatal(err)
	}
	s.SetCell(at(t, "B4"), "2.0")
	expectTexts(t, "change column", s, map[string]string{"C4": "=B4-B3", "C5": "=B5-B4"})
	if got := column(s, 2); !slices.Equal(got, []string{"", "0.5", "0.5", "0.5", "-0.5"}) {
		t.Errorf("changes %v", got)
	}
}

func TestUJFormulasWithoutACommonPatternAreNotRelinked(t *testing.T) {
	s := FromRows([][]string{
		{"k", "v", "note"},
		{"a", "1", "=B2"},
		{"b", "2", "=B2*2"},
		{"c", "3", "=B2+B4"},
	})
	if err := s.InsertRow(3); err != nil {
		t.Fatal(err)
	}
	expectTexts(t, "no pattern", s, map[string]string{"C2": "=B2", "C3": "=B2*2", "C4": "", "C5": "=B2+B5"})
}

func TestUJACumulativeSumKeepsCountingThroughAnInsertedRow(t *testing.T) {
	s := FromRows([][]string{
		{"Day", "Hours", "So far"},
		{"1", "2", "=SUM(B$2:B2)"},
		{"2", "3", "=SUM(B$2:B3)"},
		{"3", "4", "=SUM(B$2:B4)"},
	})
	if err := s.InsertRow(2); err != nil {
		t.Fatal(err)
	}
	s.SetCell(at(t, "B3"), "10")
	if got := column(s, 2); !slices.Equal(got, []string{"2", "12", "15", "19"}) {
		t.Errorf("so far %v (%v)", got, texts(s, "C3", "C4"))
	}
}
