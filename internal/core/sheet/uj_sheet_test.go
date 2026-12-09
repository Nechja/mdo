package sheet

import (
	"strings"
	"testing"
)

const quotedDocument = `<!-- sheet: costs -->
| Item | Cost |
|------|-----:|
| Rent |  900 |

<!-- sheet: summary -->
| What | Value          |
|------|----------------|
| Rent | ='costs'!B2*2  |
`

func TestUJQuotedSheetNamesResolveAndFollowRenames(t *testing.T) {
	w := ParseDocument(strings.Split(quotedDocument, "\n"))
	summary := w.Sheet(1)
	if got := summary.Display(Ref{Col: 1, Row: 1}); got != "1800" {
		t.Fatalf("'costs'!B2*2 = %q", got)
	}
	if err := w.RenameSheet(0, "rent"); err != nil {
		t.Fatal(err)
	}
	if got := summary.Text(Ref{Col: 1, Row: 1}); got != "=rent!B2*2" {
		t.Fatalf("renamed reference = %q", got)
	}
}

func TestUJQuotedTextWithoutABangIsAClearError(t *testing.T) {
	sh := FromRows([][]string{{"a"}, {"='costs'"}})
	failure, failed := sh.FormulaError(Ref{Row: 1})
	if !failed || !strings.Contains(failure.Message, "quoted sheet name") {
		t.Fatalf("failure = %+v", failure)
	}
}

func TestUJInsertRowAboveATotalExtendsItAndCopiesFormulas(t *testing.T) {
	sh := FromRows([][]string{
		{"Item", "Qty", "Price", "Total"},
		{"Pear", "3", "2", "=B2*C2"},
		{"Fig", "2", "4", "=B3*C3"},
		{"Sum", "", "", "=SUM(D2:D3)"},
	})
	if err := sh.InsertRowAbove(3); err != nil {
		t.Fatal(err)
	}
	sh.FillFormulasFromAbove(3)
	if got := sh.Text(Ref{Col: 3, Row: 3}); got != "=B4*C4" {
		t.Fatalf("new row formula = %q", got)
	}
	if got := sh.Text(Ref{Col: 3, Row: 4}); got != "=SUM(D2:D4)" {
		t.Fatalf("total = %q", got)
	}
	sh.FillFormulasFromAbove(5)
	if err := sh.InsertRowAbove(5); err != nil {
		t.Fatal(err)
	}
	sh.FillFormulasFromAbove(5)
	if got := sh.Text(Ref{Col: 3, Row: 5}); got != "" {
		t.Fatalf("a row below the total copies nothing, got %q", got)
	}
}
