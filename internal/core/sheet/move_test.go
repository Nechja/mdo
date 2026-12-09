package sheet

import (
	"strings"
	"testing"
)

func TestMoveRangeRedirectsReferencesToTheMovedCells(t *testing.T) {
	s := FromRows([][]string{
		{"a", "b", "c", "d"},
		{"1", "2", "=A2+B2", "=SUM(A2:B2)"},
		{"3", "4", "=$A$2*2", "=A2:A3"},
		{"", "", "=SUM(A2:A3)", "=C2"},
	}, WithClock(fixedClock))
	if err := s.MoveRange(at(t, "A2"), at(t, "B2"), at(t, "A4")); err != nil {
		t.Fatal(err)
	}
	cases := map[string]string{
		"A2": "", "B2": "", "A4": "1", "B4": "2",
		"C2": "=A4+B4", "D2": "=SUM(A4:B4)", "C3": "=$A$4*2",
		"D3": "=A2:A3", "C4": "=SUM(A2:A3)", "D4": "=C2",
	}
	for name, want := range cases {
		if got := s.Text(at(t, name)); got != want {
			t.Errorf("%s = %q, want %q", name, got, want)
		}
	}
	if got := s.Display(at(t, "C2")); got != "3" {
		t.Errorf("C2 shows %q after the move, want 3", got)
	}
}

func TestMoveRangeKeepsTheMovedFormulasPointingAtTheSameCells(t *testing.T) {
	s := FromRows([][]string{
		{"h", "h", "h"},
		{"5", "=A2*2", "=B2+1"},
		{"", "", ""},
	}, WithClock(fixedClock))
	if err := s.MoveRange(at(t, "B2"), at(t, "C2"), at(t, "B3")); err != nil {
		t.Fatal(err)
	}
	if got := s.Text(at(t, "B3")); got != "=A2*2" {
		t.Errorf("moved B2 = %q, want =A2*2 (outside refs stay)", got)
	}
	if got := s.Text(at(t, "C3")); got != "=B3+1" {
		t.Errorf("moved C2 = %q, want =B3+1 (refs inside the block follow it)", got)
	}
	if got := s.Display(at(t, "C3")); got != "11" {
		t.Errorf("C3 shows %q, want 11", got)
	}
}

func TestMoveRangeOverlappingAndOverwritten(t *testing.T) {
	s := FromRows([][]string{
		{"h", "h"},
		{"1", "=A3"},
		{"2", "=A2+A3"},
		{"3", "=A4"},
	}, WithClock(fixedClock))
	if err := s.MoveRange(at(t, "A2"), at(t, "A3"), at(t, "A3")); err != nil {
		t.Fatal(err)
	}
	got := []string{s.Text(at(t, "A2")), s.Text(at(t, "A3")), s.Text(at(t, "A4")), s.Text(at(t, "B2")), s.Text(at(t, "B3")), s.Text(at(t, "B4"))}
	want := []string{"", "1", "2", "=A4", "=A3+A4", "=#REF!"}
	if strings.Join(got, "|") != strings.Join(want, "|") {
		t.Errorf("got %q, want %q", got, want)
	}
	if err := s.MoveRange(at(t, "A3"), at(t, "A4"), at(t, "A4")); err != ErrOutOfRange {
		t.Errorf("moving past the last row: %v, want ErrOutOfRange", err)
	}
}

func TestWorkbookMoveRangeRewritesOtherSheets(t *testing.T) {
	w := ParseDocument(strings.Split(twoTableDocument, "\n"), WithClock(fixedClock))
	if err := w.MoveRange(0, at(t, "B2"), at(t, "B2"), at(t, "A3")); err != nil {
		t.Fatal(err)
	}
	summary := w.Sheet(1)
	if got := summary.Text(at(t, "B3")); got != "=Budget!A3" {
		t.Errorf("summary B3 = %q, want =Budget!A3", got)
	}
	if got := summary.Text(at(t, "B2")); got != "=SUM(budget!B2:B3)" {
		t.Errorf("a range only partly moved must stay: %q", got)
	}
	if got := summary.Display(at(t, "B3")); got != "1000" {
		t.Errorf("summary B3 shows %q, want 1000", got)
	}
}

func TestSortingRowsAlreadyInOrderKeepsTheHandLayout(t *testing.T) {
	lines := []string{"| a | n      |", "|---|-------:|", "| x |  1 |", "| y |      2|"}
	s, err := ParseTable(lines)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.SortRowRange(1, false, 1, 2); err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(s.Lines(), "\n"); got != strings.Join(lines, "\n") {
		t.Errorf("a sort that changes nothing rewrote the table:\n%s", got)
	}
	if err := s.SortRowRange(1, true, 1, 2); err != nil {
		t.Fatal(err)
	}
	if got := s.Text(Ref{Col: 0, Row: 1}); got != "y" {
		t.Errorf("descending sort put %q first, want y", got)
	}
}
