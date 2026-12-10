package sheet

import (
	"math/rand/v2"
	"reflect"
	"strconv"
	"testing"
)

func blankSheet(columns, rows int) *Sheet {
	return New(columns, rows)
}

type rewriteCase struct{ before, after string }

func checkRewrites(t *testing.T, label string, home Ref, edit func(*Sheet) error, cases []rewriteCase) {
	t.Helper()
	for _, c := range cases {
		s := blankSheet(5, 8)
		s.SetCell(home, c.before)
		if err := edit(s); err != nil {
			t.Fatalf("%s: %v", label, err)
		}
		if got := s.Text(home); got != c.after {
			t.Errorf("%s: %s became %s, want %s", label, c.before, got, c.after)
		}
	}
}

func TestInsertRowRewritesReferences(t *testing.T) {
	checkRewrites(t, "insert above row 4", at(t, "E1"), func(s *Sheet) error { return s.InsertRow(3) }, []rewriteCase{
		{"=A2", "=A2"},
		{"=A4", "=A5"},
		{"=$A$4", "=$A$5"},
		{"=A$4+$A4", "=A$5+$A5"},
		{"=SUM(A2:A6)", "=SUM(A2:A7)"},
		{"=SUM(A4:A6)", "=SUM(A5:A7)"},
		{"=SUM(A1:A3)", "=SUM(A1:A3)"},
		{"=SUM(A6:A2)", "=SUM(A7:A2)"},
		{"=SUM(A:A)", "=SUM(A:A)"},
		{"=SUM(4:4)", "=SUM(5:5)"},
		{"=SUM(2:6)", "=SUM(2:7)"},
		{"= a2 + a4 ", "= a2 + A5"},
		{"=sum(a4:b5)*2", "=sum(A5:B6)*2"},
		{`="A4"&A4`, `="A4"&A5`},
		{"**=A4**", "**=A5**"},
		{"=A4+", "=A4+"},
		{"A4", "A4"},
	})
}

func TestExtendRowsGrowsRangesEndingRightAboveTheNewRow(t *testing.T) {
	checkRewrites(t, "extend at row 4", at(t, "E1"), func(s *Sheet) error { return s.ExtendRows(3) }, []rewriteCase{
		{"=SUM(A2:A3)", "=SUM(A2:A4)"},
		{"=SUM(A3:A2)", "=SUM(A4:A2)"},
		{"=SUM(A3:A3)", "=SUM(A3:A4)"},
		{"=SUM($B$2:$B$3)", "=SUM($B$2:$B$4)"},
		{"=SUM(2:3)", "=SUM(2:4)"},
		{"=A3", "=A3"},
		{"=A3+A4", "=A3+A5"},
		{"=SUM(A1:A2)", "=SUM(A1:A2)"},
		{"=SUM(A2:A6)", "=SUM(A2:A7)"},
		{"=SUM(A4:A6)", "=SUM(A5:A7)"},
		{"=SUM(A:A)", "=SUM(A:A)"},
	})
}

func TestDeleteRowRewritesReferences(t *testing.T) {
	checkRewrites(t, "delete row 4", at(t, "E1"), func(s *Sheet) error { return s.DeleteRow(3) }, []rewriteCase{
		{"=A3", "=A3"},
		{"=A4", "=#REF!"},
		{"=A5", "=A4"},
		{"=$A$4+A5", "=#REF!+A4"},
		{"=SUM(A2:A6)", "=SUM(A2:A5)"},
		{"=SUM(A4:A6)", "=SUM(A4:A5)"},
		{"=SUM(A2:A4)", "=SUM(A2:A3)"},
		{"=SUM(A4:A4)", "=SUM(#REF!)"},
		{"=SUM(A4:C4)", "=SUM(#REF!)"},
		{"=SUM(4:4)", "=SUM(#REF!)"},
		{"=SUM(3:5)", "=SUM(3:4)"},
		{"=SUM(B:B)", "=SUM(B:B)"},
	})
}

func TestDeletedReferenceEvaluatesToRefError(t *testing.T) {
	s := FromRows([][]string{{"h", ""}, {"1", "=A2+A3"}, {"2", ""}, {"", "=SUM(A2:A3)"}})
	s.DeleteRow(2)
	if got, want := s.Text(at(t, "B2")), "=A2+#REF!"; got != want {
		t.Errorf("formula %q, want %q", got, want)
	}
	if got := s.Display(at(t, "B2")); got != "#REF!" {
		t.Errorf("value %q", got)
	}
	if got := s.Display(at(t, "B3")); got != "1" {
		t.Errorf("shrunk sum shows %q (%s)", got, s.Text(at(t, "B3")))
	}
}

func TestMoveRowRewritesReferences(t *testing.T) {
	checkRewrites(t, "move row 3 to row 6", at(t, "E1"), func(s *Sheet) error { return s.MoveRow(2, 5) }, []rewriteCase{
		{"=A3", "=A6"},
		{"=$A$3", "=$A$6"},
		{"=A4", "=A3"},
		{"=A6", "=A5"},
		{"=A7", "=A7"},
		{"=A2", "=A2"},
		{"=SUM(A2:A4)", "=SUM(A2:A3)"},
		{"=SUM(A2:A7)", "=SUM(A2:A7)"},
		{"=SUM(A5:A8)", "=SUM(A4:A8)"},
		{"=SUM(A3:A3)", "=SUM(A6:A6)"},
		{"=SUM(A3:A4)", "=SUM(A3:A3)"},
	})
	checkRewrites(t, "move row 6 to row 3", at(t, "E1"), func(s *Sheet) error { return s.MoveRow(5, 2) }, []rewriteCase{
		{"=A6", "=A3"},
		{"=A3", "=A4"},
		{"=A5", "=A6"},
		{"=A7", "=A7"},
		{"=SUM(A2:A4)", "=SUM(A2:A5)"},
		{"=SUM(A3:A5)", "=SUM(A4:A6)"},
	})
}

func TestMovedRowKeepsItsOwnFormulasPointingAtItself(t *testing.T) {
	s := mustParse(t, `
| Item | Qty | Price | Total |
|------|-----|-------|-------|
| a    | 1   | 10    | =B2*C2 |
| b    | 2   | 20    | =B3*C3 |
| c    | 3   | 30    | =B4*C4 |
| all  |     |       | =SUM(D2:D4) |
`)
	if err := s.MoveRow(1, 3); err != nil {
		t.Fatal(err)
	}
	want := [][2]string{{"b", "=B2*C2"}, {"c", "=B3*C3"}, {"a", "=B4*C4"}, {"all", "=SUM(D2:D4)"}}
	for i, w := range want {
		row := i + 1
		if s.Text(Ref{Col: 0, Row: row}) != w[0] || s.Text(Ref{Col: 3, Row: row}) != w[1] {
			t.Errorf("row %d: %q %q, want %v", row+1, s.Text(Ref{Col: 0, Row: row}), s.Text(Ref{Col: 3, Row: row}), w)
		}
	}
	if got := s.Display(at(t, "D5")); got != "140" {
		t.Errorf("total %q", got)
	}
}

func TestColumnEditsRewriteReferences(t *testing.T) {
	home := at(t, "A8")
	checkRewrites(t, "insert before column C", home, func(s *Sheet) error { return s.InsertColumn(2) }, []rewriteCase{
		{"=B2", "=B2"},
		{"=C2", "=D2"},
		{"=$C2+C$2", "=$D2+D$2"},
		{"=SUM(B2:D2)", "=SUM(B2:E2)"},
		{"=SUM(C:C)", "=SUM(D:D)"},
		{"=SUM(B:D)", "=SUM(B:E)"},
		{"=SUM(2:2)", "=SUM(2:2)"},
	})
	checkRewrites(t, "delete column C", home, func(s *Sheet) error { return s.DeleteColumn(2) }, []rewriteCase{
		{"=C2", "=#REF!"},
		{"=D2", "=C2"},
		{"=B2", "=B2"},
		{"=SUM(B2:D2)", "=SUM(B2:C2)"},
		{"=SUM(C2:E2)", "=SUM(C2:D2)"},
		{"=SUM(C:C)", "=SUM(#REF!)"},
		{"=SUM(C2:C7)", "=SUM(#REF!)"},
		{"=SUM(B:D)", "=SUM(B:C)"},
	})
	checkRewrites(t, "move column B to D", home, func(s *Sheet) error { return s.MoveColumn(1, 3) }, []rewriteCase{
		{"=B2", "=D2"},
		{"=C2", "=B2"},
		{"=D2", "=C2"},
		{"=E2", "=E2"},
		{"=SUM(B2:C2)", "=SUM(B2:B2)"},
		{"=SUM(B:E)", "=SUM(B:E)"},
	})
}

func TestColumnEditsCarryAlignmentAndHeader(t *testing.T) {
	s := mustParse(t, `
| a | b | c |
|:--|:-:|--:|
| 1 | 2 | 3 |
`)
	s.MoveColumn(0, 2)
	s.InsertColumn(1)
	s.DeleteColumn(0)
	want := []string{
		"|   | c | a |",
		"|---|--:|:--|",
		"|   | 3 | 1 |",
	}
	if got := s.Lines(); !reflect.DeepEqual(got, want) {
		t.Errorf("got %q", got)
	}
}

func TestStructuralEditsRejectInvalidPositions(t *testing.T) {
	s := blankSheet(2, 3)
	failures := map[string]error{
		"insert row above header":  s.InsertRow(0),
		"insert row past end":      s.InsertRow(4),
		"delete header":            s.DeleteRow(0),
		"delete missing row":       s.DeleteRow(3),
		"move header":              s.MoveRow(0, 1),
		"move onto header":         s.MoveRow(1, 0),
		"insert column past end":   s.InsertColumn(3),
		"delete missing column":    s.DeleteColumn(2),
		"move missing column":      s.MoveColumn(0, 2),
		"sort by missing column":   s.SortRows(5, false),
		"sort range with header":   s.SortRowRange(0, false, 0, 2),
		"sort range past last row": s.SortRowRange(0, false, 1, 3),
	}
	for label, err := range failures {
		if err != ErrOutOfRange {
			t.Errorf("%s: got %v", label, err)
		}
	}
	single := blankSheet(1, 2)
	if err := single.DeleteColumn(0); err != ErrOutOfRange {
		t.Errorf("deleting the only column: %v", err)
	}
}

func TestInsertingRowsAndColumnsNeverChangesComputedValues(t *testing.T) {
	for seed := uint64(1); seed <= 40; seed++ {
		g := cellGenerator{random: rand.New(rand.NewPCG(seed, 5)), columns: 5, rows: 7}
		s := g.sheet()
		for step := 0; step < 6; step++ {
			before := map[string]Value{}
			for row := 0; row < s.Rows(); row++ {
				for col := 0; col < s.Columns(); col++ {
					before[strconv.Itoa(col)+","+strconv.Itoa(row)] = s.Value(Ref{Col: col, Row: row})
				}
			}
			byRow := g.random.IntN(2) == 0
			position := 1 + g.random.IntN(s.Rows())
			if !byRow {
				position = g.random.IntN(s.Columns() + 1)
			}
			layout := s.Markdown()
			if byRow {
				s.InsertRow(position)
			} else {
				s.InsertColumn(position)
			}
			for row := 0; row < s.Rows(); row++ {
				for col := 0; col < s.Columns(); col++ {
					oldCol, oldRow := col, row
					if byRow && row == position || !byRow && col == position {
						continue
					}
					if byRow && row > position {
						oldRow--
					}
					if !byRow && col > position {
						oldCol--
					}
					want := before[strconv.Itoa(oldCol)+","+strconv.Itoa(oldRow)]
					got := s.Value(Ref{Col: col, Row: row})
					if got != want {
						t.Fatalf("seed %d: inserting (row=%v) at %d changed %v from %+v to %+v\nbefore:\n%s\nafter:\n%s",
							seed, byRow, position, Ref{Col: col, Row: row}, want, got, layout, s.Markdown())
					}
				}
			}
		}
	}
}

func TestSortOrdersNumbersBeforeTextAndKeepsEmptyLast(t *testing.T) {
	build := func() *Sheet {
		return FromRows([][]string{
			{"key", "tag"}, {"10", "a"}, {"9", "b"}, {"apple", "c"}, {"Banana", "d"},
			{"", "e"}, {"true", "f"}, {"2", "g"}, {"9", "h"}, {"=1/0", "i"}, {"", "j"},
		})
	}
	tags := func(s *Sheet) string {
		out := ""
		for row := 1; row < s.Rows(); row++ {
			out += s.Text(Ref{Col: 1, Row: row})
		}
		return out
	}
	ascending := build()
	ascending.SortRows(0, false)
	if got := tags(ascending); got != "gbhacdfiej" {
		t.Errorf("ascending: %s", got)
	}
	descending := build()
	descending.SortRows(0, true)
	if got := tags(descending); got != "ifdcabhgej" {
		t.Errorf("descending: %s", got)
	}
}

func TestSortUsesComputedValuesNotFormulaText(t *testing.T) {
	s := FromRows([][]string{{"n", "v"}, {"a", "=10*10"}, {"b", "=9"}, {"c", "20"}})
	s.SortRows(1, false)
	if got := s.Text(at(t, "A2")) + s.Text(at(t, "A3")) + s.Text(at(t, "A4")); got != "bca" {
		t.Errorf("order %s", got)
	}
}

func TestSortMovesReferencesWithTheRowsTheyPointTo(t *testing.T) {
	s := mustParse(t, `
| Name | Qty | Total   | Running | Fixed  |
|------|-----|---------|---------|--------|
| b    | 2   | =B2*10  | =C2     | =$B$2  |
| a    | 3   | =B3*10  | =D2+C3  | =B$2   |
| c    | 1   | =B4*10  | =D3+C4  | =SUM(C$2:C4) |
`)
	values := map[string]string{}
	for _, row := range []int{1, 2, 3} {
		values[s.Text(Ref{Row: row})] = s.Display(Ref{Col: 3, Row: row}) + "/" + s.Display(Ref{Col: 4, Row: row})
	}
	if err := s.SortRows(1, false); err != nil {
		t.Fatal(err)
	}
	want := [][]string{
		{"c", "1", "=B2*10", "=D4+C2", "=SUM(C$2:C4)"},
		{"b", "2", "=B3*10", "=C3", "=$B$3"},
		{"a", "3", "=B4*10", "=D3+C4", "=B$3"},
	}
	for i, row := range want {
		for col, text := range row {
			if got := s.Text(Ref{Col: col, Row: i + 1}); got != text {
				t.Errorf("%v: got %q, want %q", Ref{Col: col, Row: i + 1}, got, text)
			}
		}
		name := row[0]
		if got := s.Display(Ref{Col: 3, Row: i + 1}) + "/" + s.Display(Ref{Col: 4, Row: i + 1}); got != values[name] {
			t.Errorf("row %s now shows %s, had %s", name, got, values[name])
		}
	}
}

func TestSortRangeLeavesRowsOutsideTheRangeAlone(t *testing.T) {
	s := FromRows([][]string{{"v"}, {"3"}, {"1"}, {"2"}, {"=SUM(A2:A4)"}})
	if err := s.SortRowRange(0, true, 1, 3); err != nil {
		t.Fatal(err)
	}
	got := ""
	for row := 1; row < 5; row++ {
		got += s.Display(Ref{Row: row}) + " "
	}
	if got != "3 2 1 6 " {
		t.Errorf("got %q", got)
	}
}

func TestFillAdjustsRelativeReferencesOnly(t *testing.T) {
	s := blankSheet(6, 6)
	source := at(t, "D2")
	s.SetCell(source, "=A2*$B$1+B$1+$C2+SUM(A2:B2)")
	if _, err := s.Fill(source, at(t, "D2"), at(t, "D4")); err != nil {
		t.Fatal(err)
	}
	if got, want := s.Text(at(t, "D4")), "=A4*$B$1+B$1+$C4+SUM(A4:B4)"; got != want {
		t.Errorf("fill down: %q, want %q", got, want)
	}
	if got, want := s.Text(source), "=A2*$B$1+B$1+$C2+SUM(A2:B2)"; got != want {
		t.Errorf("source changed to %q", got)
	}
	s.Fill(source, at(t, "E2"), at(t, "F2"))
	if got, want := s.Text(at(t, "F2")), "=C2*$B$1+D$1+$C2+SUM(C2:D2)"; got != want {
		t.Errorf("fill right: %q, want %q", got, want)
	}
}

func TestCopyFormulaOffTheSheetEdgeBecomesRefError(t *testing.T) {
	s := blankSheet(3, 3)
	s.SetCell(at(t, "B2"), "=A1+$A$1+SUM(A1:B2)")
	changed, err := s.CopyFormula(at(t, "B2"), at(t, "A1"))
	if err != nil || len(changed) == 0 {
		t.Fatalf("copy: %v %v", changed, err)
	}
	if got, want := s.Text(at(t, "A1")), "=#REF!+$A$1+SUM(#REF!)"; got != want {
		t.Errorf("got %q, want %q", got, want)
	}
	s.SetCell(at(t, "C3"), "plain 12")
	s.CopyFormula(at(t, "C3"), at(t, "C1"))
	if got := s.Text(at(t, "C1")); got != "plain 12" {
		t.Errorf("literal copy: %q", got)
	}
}

func TestShiftFormulaKeepsUserSpellingOutsideReferences(t *testing.T) {
	cases := []struct {
		text     string
		col, row int
		want     string
	}{
		{"=sum( a1:b2 ) + c$3", 1, 1, "=sum( B2:C3 ) + D$3"},
		{"=A1", 0, 0, "=A1"},
		{"=a1", 0, 0, "=a1"},
		{"=SUM(A:A)+SUM(1:1)", 2, 3, "=SUM(C:C)+SUM(4:4)"},
		{"=SUM($A:A)", 1, 5, "=SUM($A:B)"},
		{"=budget!A1+A1", 1, 1, "=budget!A1+B2"},
		{"=AA10", 26, 0, "=BA10"},
		{"not a formula A1", 1, 1, "not a formula A1"},
	}
	for _, c := range cases {
		if got := ShiftFormula(c.text, c.col, c.row); got != c.want {
			t.Errorf("%q shifted by (%d,%d): got %q, want %q", c.text, c.col, c.row, got, c.want)
		}
	}
}
