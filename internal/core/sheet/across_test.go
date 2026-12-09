package sheet

import (
	"errors"
	"strings"
	"testing"
)

const crossBook = `<!-- sheet: costs -->
| item | amount | double |
|------|--------|--------|
| rent | 900    | =B2*2  |
| food | 300    | =B3+C2 |
| sum  | =SUM(B2:B3) | =C3 |

<!-- sheet: summary -->
| what | value |
|------|-------|
| rent | =costs!B2 |
| twice | =costs!C2 |
|       |       |
|       |       |

<!-- sheet: other -->
| ref |
|-----|
| =costs!C2+summary!B4 |
`

func TestMoveAcrossSheetsRewritesEveryReference(t *testing.T) {
	w := ParseDocument(strings.Split(crossBook, "\n"))
	if err := w.MoveRangeAcross(0, at(t, "B2"), at(t, "C2"), 1, at(t, "A4")); err != nil {
		t.Fatal(err)
	}
	costs, summary, other := w.Sheet(0), w.Sheet(1), w.Sheet(2)
	cases := []struct {
		s    *Sheet
		cell string
		want string
	}{
		{costs, "B2", ""}, {costs, "C2", ""},
		{costs, "C3", "=B3+summary!B4"},
		{costs, "B4", "=SUM(B2:B3)"},
		{summary, "A4", "900"},
		{summary, "B4", "=A4*2"},
		{summary, "B2", "=A4"},
		{summary, "B3", "=B4"},
		{other, "A2", "=summary!B4+#REF!"},
	}
	for _, c := range cases {
		if got := c.s.Text(at(t, c.cell)); got != c.want {
			t.Errorf("%s!%s = %q, want %q", c.s.Name(), c.cell, got, c.want)
		}
	}
	if got := summary.Display(at(t, "B4")); got != "1800" {
		t.Errorf("the moved formula shows %q, want 1800", got)
	}
	if got := costs.Display(at(t, "C3")); got != "2100" {
		t.Errorf("the formula left behind follows the moved cell, shows %q", got)
	}
}

func TestMoveAcrossSheetsQualifiesReferencesLeftBehind(t *testing.T) {
	w := ParseDocument(strings.Split(crossBook, "\n"))
	if err := w.MoveRangeAcross(0, at(t, "C3"), at(t, "C3"), 1, at(t, "B5")); err != nil {
		t.Fatal(err)
	}
	if got := w.Sheet(1).Text(at(t, "B5")); got != "=costs!B3+costs!C2" {
		t.Errorf("moved formula = %q", got)
	}
	if got := w.Sheet(0).Text(at(t, "C4")); got != "=summary!B5" {
		t.Errorf("reference to the moved cell = %q", got)
	}
	if got := w.Sheet(1).Display(at(t, "B5")); got != "2100" {
		t.Errorf("moved value = %q", got)
	}
}

func TestMoveAcrossUnnamedSheetsRefusesWhenAReferenceWouldBreak(t *testing.T) {
	book := "| a | b |\n|---|---|\n| 1 | =A2 |\n\n| c |\n|---|\n|   |\n"
	w := ParseDocument(strings.Split(book, "\n"))
	before := w.Sheet(0).Text(at(t, "B2"))
	if err := w.MoveRangeAcross(0, at(t, "B2"), at(t, "B2"), 1, at(t, "A2")); !errors.Is(err, ErrUnnamedSheet) {
		t.Fatalf("err = %v, want ErrUnnamedSheet", err)
	}
	if got := w.Sheet(0).Text(at(t, "B2")); got != before {
		t.Errorf("a refused move changed the source: %q", got)
	}
	if err := w.MoveRangeAcross(0, at(t, "A2"), at(t, "A2"), 1, at(t, "A2")); err == nil {
		t.Fatal("moving a referenced cell to an unnamed sheet must be refused")
	}
	if err := w.MoveRangeAcross(1, at(t, "A1"), at(t, "A1"), 0, at(t, "A3")); err != ErrOutOfRange {
		t.Fatalf("err = %v, want ErrOutOfRange", err)
	}
}
