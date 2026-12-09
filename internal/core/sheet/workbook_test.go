package sheet

import (
	"reflect"
	"slices"
	"strings"
	"testing"
)

const twoTableDocument = `# Plan

<!-- sheet: budget -->
| Item | Cost |
|------|-----:|
| Rent | 1000 |
| Food |  400 |

Some prose with a | pipe.

` + "```" + `
| not | a table |
|-----|---------|
` + "```" + `

<!-- sheet: summary -->

| What  | Value                |
|-------|----------------------|
| Total | =SUM(budget!B2:B3)   |
| Rent  | =Budget!B2           |
| Half  | =B2/2                |
| Lost  | =nowhere!A1          |

| unnamed |
|---------|
| =summary!B2 |
`

func TestFindTablesSkipsFencesAndReadsNames(t *testing.T) {
	spans := FindTables(strings.Split(twoTableDocument, "\n"))
	want := []TableSpan{
		{Name: "budget", First: 3, End: 7},
		{Name: "summary", First: 17, End: 23},
		{Name: "", First: 24, End: 27},
	}
	if !reflect.DeepEqual(spans, want) {
		t.Errorf("got %+v", spans)
	}
}

func TestCrossTableReferences(t *testing.T) {
	w := ParseDocument(strings.Split(twoTableDocument, "\n"))
	summary, ok := w.SheetNamed("SUMMARY")
	if !ok || w.Tables() != 3 {
		t.Fatalf("tables %d, summary found %v", w.Tables(), ok)
	}
	for name, want := range map[string]string{"B2": "1400", "B3": "1000", "B4": "700", "B5": "#REF!"} {
		if got := summary.Display(at(t, name)); got != want {
			t.Errorf("summary %s: got %q, want %q", name, got, want)
		}
	}
	if got := w.Sheet(2).Display(at(t, "A2")); got != "1400" {
		t.Errorf("chained reference: %q", got)
	}
	changed, err := w.SetCell(0, at(t, "B3"), "600")
	if err != nil {
		t.Fatal(err)
	}
	want := []QualifiedRef{
		{Table: 0, Ref: at(t, "B3")},
		{Table: 1, Ref: at(t, "B2")},
		{Table: 1, Ref: at(t, "B4")},
		{Table: 2, Ref: at(t, "A2")},
	}
	if !reflect.DeepEqual(changed, want) {
		t.Errorf("changed %+v", changed)
	}
	if got := w.Sheet(2).Display(at(t, "A2")); got != "1600" {
		t.Errorf("after edit: %q", got)
	}
}

func TestCyclesAcrossTablesAreErrorsNotLoops(t *testing.T) {
	document := `<!-- sheet: a -->
| x |
|---|
| =b!A2+1 |
| 5 |

<!-- sheet: b -->
| y |
|---|
| =a!A2 |
`
	w := ParseDocument(strings.Split(document, "\n"))
	if got := w.Sheet(0).Display(at(t, "A2")); got != "#CYCLE!" {
		t.Errorf("a!A2: %q", got)
	}
	if got := w.Sheet(1).Display(at(t, "A2")); got != "#CYCLE!" {
		t.Errorf("b!A2: %q", got)
	}
	if _, err := w.SetCell(0, at(t, "A2"), "1"); err != nil {
		t.Fatal(err)
	}
	if got := w.Sheet(1).Display(at(t, "A2")); got != "1" {
		t.Errorf("after breaking the cycle b!A2: %q", got)
	}
}

func TestSheetsThatReferToEachOtherWithoutACellCycleAgree(t *testing.T) {
	document := `<!-- sheet: a -->
| x |
|---|
| =b!A2+1 |
| 5 |
| =b!A3*2 |

<!-- sheet: b -->
| y |
|---|
| =a!A3 |
| =a!A2+b!A2 |
`
	w := ParseDocument(strings.Split(document, "\n"))
	want := map[string]string{"a!A2": "6", "b!A2": "5", "b!A3": "11", "a!A4": "22"}
	for name, value := range want {
		sheet, cell, _ := strings.Cut(name, "!")
		s, _ := w.SheetNamed(sheet)
		if got := s.Display(at(t, cell)); got != value {
			t.Errorf("%s = %q, want %s", name, got, value)
		}
	}
	if _, err := w.SetCell(0, at(t, "A3"), "7"); err != nil {
		t.Fatal(err)
	}
	if got := w.Sheet(0).Display(at(t, "A4")); got != "30" {
		t.Errorf("after an edit a!A4 = %q, want 30", got)
	}
}

func TestACycleThatSwallowsItsErrorAcrossSheetsStillEndsAsACycle(t *testing.T) {
	document := `<!-- sheet: a -->
| x |
|---|
| =IFERROR(b!A2,0)+1 |
| 4 |

<!-- sheet: b -->
| y |
|---|
| =a!A2 |
| =a!A3 |
`
	w := ParseDocument(strings.Split(document, "\n"))
	if got := w.Sheet(0).Display(at(t, "A2")); got != "#CYCLE!" {
		t.Errorf("a!A2 = %q, want #CYCLE!", got)
	}
	if got := w.Sheet(1).Display(at(t, "A3")); got != "4" {
		t.Errorf("b!A3 = %q, a cell outside the cycle keeps its value", got)
	}
}

func TestReferenceToOwnSheetNameIsLocalAndRewritten(t *testing.T) {
	document := "<!-- sheet: t -->\n| a | b |\n|---|---|\n| 1 | =t!A2+A2 |\n"
	w := ParseDocument(strings.Split(document, "\n"))
	s := w.Sheet(0)
	if got := s.Display(at(t, "B2")); got != "2" {
		t.Errorf("value %q", got)
	}
	s.InsertRow(1)
	if got := s.Text(at(t, "B3")); got != "=t!A3+A3" {
		t.Errorf("rewritten to %q", got)
	}
}

const linkedDocument = `<!-- sheet: data -->
| k | v |
|---|---|
| a | 1 |
| b | 2 |
| c | 3 |

<!-- sheet: report -->
| what | value |
|------|-------|
| last | =data!B4 |
| sum  | =SUM(Data!B2:B4)+B2 |
| gone | =data!B3 |
`

func TestStructuralEditsRewriteReferencesFromOtherSheets(t *testing.T) {
	w := ParseDocument(strings.Split(linkedDocument, "\n"))
	report := w.Sheet(1)
	texts := func() []string {
		return []string{report.Text(at(t, "B2")), report.Text(at(t, "B3")), report.Text(at(t, "B4"))}
	}
	if err := w.InsertRow(0, 1); err != nil {
		t.Fatal(err)
	}
	if got, want := texts(), []string{"=data!B5", "=SUM(Data!B3:B5)+B2", "=data!B4"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("after inserting a row in data: %q", got)
	}
	if got := report.Display(at(t, "B3")); got != "9" {
		t.Errorf("sum after the insert: %q", got)
	}
	if err := w.MoveColumn(0, 1, 0); err != nil {
		t.Fatal(err)
	}
	if got, want := texts(), []string{"=data!A5", "=SUM(Data!A3:A5)+B2", "=data!A4"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("after moving the column in data: %q", got)
	}
	if err := w.DeleteRow(0, 3); err != nil {
		t.Fatal(err)
	}
	if got, want := texts(), []string{"=data!A4", "=SUM(Data!A3:A4)+B2", "=#REF!"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("after deleting the referenced row: %q", got)
	}
	if got := report.Display(at(t, "B4")); got != "#REF!" {
		t.Errorf("a reference to a deleted row shows %q", got)
	}
	if got := report.Display(at(t, "B3")); got != "7" {
		t.Errorf("sum after the delete: %q", got)
	}
}

func TestRenamingASheetRewritesItsNameEverywhere(t *testing.T) {
	document := linkedDocument + "\n| own |\n|---|\n| =data!B2&\"data!B2\" |\n"
	w := ParseDocument(strings.Split(document, "\n"))
	if err := w.RenameSheet(0, "facts"); err != nil {
		t.Fatal(err)
	}
	report := w.Sheet(1)
	if got := report.Text(at(t, "B3")); got != "=SUM(facts!B2:B4)+B2" {
		t.Errorf("range reference: %q", got)
	}
	if got := report.Display(at(t, "B2")); got != "3" {
		t.Errorf("value through the new name: %q", got)
	}
	if got := w.Sheet(2).Text(at(t, "A2")); got != `=facts!B2&"data!B2"` {
		t.Errorf("text inside a string must not be renamed: %q", got)
	}
	if _, ok := w.SheetNamed("data"); ok {
		t.Error("the old name still resolves")
	}
	if got := strings.Join(report.Lines(), "\n"); !strings.Contains(got, "| last | =facts!B4 |") || !strings.Contains(got, "| what | value |") {
		t.Errorf("renaming re-padded the referring table:\n%s", got)
	}
}

func TestFindTablesFollowsCommonMarkFences(t *testing.T) {
	table := []string{"| a |", "|---|", "| 1 |"}
	doc := slices.Concat(
		[]string{"    ```"}, table,
		[]string{"", "````", "```"}, table,
		[]string{"\t````", "````", ""}, table,
	)
	got := FindTables(doc)
	want := []TableSpan{{First: 1, End: 4}, {First: 13, End: 16}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %+v, want %+v", got, want)
	}
}
