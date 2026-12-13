package sheet

import (
	"strings"
	"testing"
)

func TestNotEqualAlias(t *testing.T) {
	s := FromRows([][]string{
		{"Item", "Qty", "Note", "Check"},
		{"Apple", "3", "ok", `=IF(B2 != 0, "yes", "no")`},
		{"Empty", "0", "", `=IF(C3 != "", "has", "blank")`},
		{"Cmp", "1", "2", "=B4 != C4"},
		{"Same", "5", "5", "=B5 != C5"},
	})
	want := []string{"yes", "blank", "TRUE", "FALSE"}
	for i, w := range want {
		if got := s.Display(Ref{Col: 3, Row: i + 1}); got != w {
			t.Errorf("row %d: got %q, want %q", i+1, got, w)
		}
	}
	w := ParseDocument([]string{
		"<!-- sheet: prices -->",
		"| Item | Price |",
		"| --- | --- |",
		"| Pen | 10 |",
		"",
		"<!-- sheet: summary -->",
		"| Check |",
		"| --- |",
		"| =IF(prices!B2 != 0, prices!B2, 0) |",
	})
	summary, ok := w.SheetNamed("summary")
	if !ok {
		t.Fatalf("summary sheet not found")
	}
	if got := summary.Display(Ref{Col: 0, Row: 1}); got != "10" {
		t.Errorf("cross-sheet with !=: got %q, want 10", got)
	}
}

func TestEverydayNewFunctions(t *testing.T) {
	s := FromRows([][]string{
		{"Cat", "Sub", "Qty", "Price", "Note"},
		{"Food", "A", "2", "$10.00", "apple pie"},
		{"Food", "B", "3", "$5.00", "BANANA"},
		{"Tech", "A", "1", "$20.00", "usb-c"},
		{"Tech", "B", "4", "$2.50", ""},
	})
	cases := map[string]string{
		`=SUMPRODUCT(C2:C5, D2:D5)`:                          "$65.00",
		`=SUMPRODUCT(C2:C5)`:                                 "10",
		`=SUMPRODUCT(C2:C4, D2:D5)`:                          "#VALUE!",
		`=SUMPRODUCT(C2:C5, A2:A5)`:                          "0",
		`=IFNA(VLOOKUP("Missing", A2:D5, 3, FALSE), "none")`: "none",
		`=IFNA(VLOOKUP("Food", A2:D5, 3, FALSE), "none")`:    "2",
		`=IFNA(1/0, "fallback")`:                             "#DIV/0!",
		`=AVERAGEIFS(D2:D5, A2:A5, "Food")`:                  "$7.50",
		`=AVERAGEIFS(C2:C5, A2:A5, "Tech", B2:B5, "B")`:      "4",
		`=AVERAGEIFS(C2:C5, A2:A5, "None")`:                  "#DIV/0!",
		`=MAXIFS(D2:D5, A2:A5, "Food")`:                      "$10.00",
		`=MAXIFS(C2:C5, A2:A5, "Tech", B2:B5, "A")`:          "1",
		`=MAXIFS(C2:C5, A2:A5, "None")`:                      "0",
		`=MINIFS(D2:D5, A2:A5, "Tech")`:                      "$2.50",
		`=MINIFS(C2:C5, A2:A5, "Food", B2:B5, "B")`:          "3",
		`=MINIFS(C2:C5, A2:A5, "None")`:                      "0",
		`=ISBLANK(E5)`:                                       "TRUE",
		`=ISBLANK(E2)`:                                       "FALSE",
		`=ISBLANK("")`:                                       "FALSE",
		`=ISBLANK(1/0)`:                                      "FALSE",
		`=ISNUMBER(C2)`:                                      "TRUE",
		`=ISNUMBER(D2)`:                                      "TRUE",
		`=ISNUMBER(A2)`:                                      "FALSE",
		`=ISNUMBER(1/0)`:                                     "FALSE",
		`=ISTEXT(A2)`:                                        "TRUE",
		`=ISTEXT(C2)`:                                        "FALSE",
		`=ISTEXT(E5)`:                                        "FALSE",
		`=ISTEXT(1/0)`:                                       "FALSE",
		`=ISERROR(1/0)`:                                      "TRUE",
		`=ISERROR(VLOOKUP("Missing", A2:D5, 2, FALSE))`:      "TRUE",
		`=ISERROR(C2)`:                                       "FALSE",
		`=SUBSTITUTE("a-b-c", "-", "/")`:                     "a/b/c",
		`=SUBSTITUTE("a-b-c", "-", "/", 2)`:                  "a-b/c",
		`=SUBSTITUTE("a-b-c", "-", "/", 5)`:                  "a-b-c",
		`=SUBSTITUTE("a-b-c", "", "x")`:                      "a-b-c",
		`=SUBSTITUTE("a-b-c", "-", "/", 0)`:                  "#VALUE!",
		`=FIND("Pie", "apple pie")`:                          "#VALUE!",
		`=FIND("pie", "apple pie")`:                          "7",
		`=FIND("p", "apple pie", 3)`:                         "3",
		`=FIND("é", "café")`:                                 "4",
		`=FIND("", "abc", 2)`:                                "2",
		`=FIND("a", "abc", 0)`:                               "#VALUE!",
		`=SEARCH("PIE", "apple pie")`:                        "7",
		`=SEARCH("p*e", "apple pie")`:                        "2",
		`=SEARCH("a?p", "apple")`:                            "1",
		`=SEARCH("a~*b", "xa*by")`:                           "2",
		`=SEARCH("a~*b", "xaxby")`:                           "#VALUE!",
		`=SEARCH("z", "apple")`:                              "#VALUE!",
		`=PROPER("hello world")`:                             "Hello World",
		`=PROPER("jOHN'S 2nd-hand CAR")`:                     "John'S 2Nd-Hand Car",
		`=PROPER("café crème")`:                              "Café Crème",
	}
	if err := s.InsertColumn(s.Columns()); err != nil {
		t.Fatalf("InsertColumn: %v", err)
	}
	target := Ref{Col: s.Columns() - 1, Row: 1}
	for formula, want := range cases {
		if _, err := s.SetCell(target, formula); err != nil {
			t.Fatalf("SetCell(%q): %v", formula, err)
		}
		if got := s.Display(target); got != want {
			t.Errorf("%s = %q, want %q", formula, got, want)
		}
	}
}

func TestExplainErrorAndExplainCell(t *testing.T) {
	for _, code := range errorCodes {
		if msg := ExplainError(code); msg == "" {
			t.Errorf("ExplainError(%q) is empty", code)
		}
	}
	if msg := ExplainError("unknown"); msg != "" {
		t.Errorf("ExplainError(unknown) = %q, want empty", msg)
	}

	s := FromRows([][]string{
		{"Formula"},
		{"=1/0"},
		{"=SUMIF(A1)"},
		{"=ABS(1, 2)"},
		{"=TODAY(1)"},
		{"=SUM()"},
		{"=SUMM(A1:A2)"},
		{"=XYZUNKNOWN(1)"},
		{"=SUM(A1:"},
		{"=A10"},
		{"42"},
	})
	checks := []struct {
		row      int
		contains string
	}{
		{1, "Division by zero"},
		{2, "SUMIF needs 2 to 3 arguments, got 1"},
		{3, "ABS needs 1 argument, got 2"},
		{4, "TODAY takes no arguments, got 1"},
		{5, "SUM needs at least 1 argument, got 0"},
		{6, "Unknown function SUMM — did you mean"},
		{7, "Unknown function XYZUNKNOWN"},
		{8, "range must end with the same kind of reference"},
		{9, "Circular reference"},
	}
	for _, c := range checks {
		got := s.ExplainCell(Ref{Col: 0, Row: c.row})
		if !strings.Contains(got, c.contains) {
			t.Errorf("row %d (%s): ExplainCell = %q, want substring %q", c.row, s.Text(Ref{Col: 0, Row: c.row}), got, c.contains)
		}
	}
	if got := s.ExplainCell(Ref{Col: 0, Row: 10}); got != "" {
		t.Errorf("non-error cell ExplainCell = %q, want empty", got)
	}
	if got := s.ExplainCell(Ref{Col: 99, Row: 99}); got != "" {
		t.Errorf("out-of-range ExplainCell = %q, want empty", got)
	}
}

func TestRegistryCatalogAndDescribe(t *testing.T) {
	reg := NewRegistry()
	names := reg.Names()
	catalog := reg.Catalog()
	if len(catalog) != len(names) {
		t.Fatalf("Catalog len %d != Names len %d", len(catalog), len(names))
	}
	for i, info := range catalog {
		if info.Name != names[i] {
			t.Errorf("Catalog[%d].Name = %q, want %q", i, info.Name, names[i])
		}
		if info.Signature == "" || info.Summary == "" {
			t.Errorf("Catalog entry %q missing metadata: %+v", info.Name, info)
		}
	}
	info, ok := reg.Describe("sumproduct")
	if !ok || info.Name != "SUMPRODUCT" || info.Signature == "" || info.Summary == "" {
		t.Errorf("Describe(sumproduct) = %+v, %v", info, ok)
	}
	if _, ok := reg.Describe("NOT_A_FUNC"); ok {
		t.Errorf("Describe(NOT_A_FUNC) unexpectedly succeeded")
	}
	reg.Register("MYFUNC", 0, 0, func(Environment, []Argument) Value { return Number(1) })
	custom, ok := reg.Describe("myfunc")
	if !ok || custom.Signature != "MYFUNC()" {
		t.Errorf("Describe(myfunc) = %+v, %v", custom, ok)
	}
}

func TestPercentFormatting(t *testing.T) {
	s := FromRows([][]string{
		{"Rate", "Formula"},
		{"10%", "=15%"},
		{"12.5%", "=A2+5%"},
		{"", "=20%-5%"},
		{"", "=A2+A4"},
		{"$30", "=A6*10%"},
		{"", "=2*3%"},
		{"", "=-3%"},
		{"", "=+15%"},
	})
	want := []string{"15%", "15%", "15%", "10%", "$3.00", "0.06", "-0.03", "15%"}
	for i, w := range want {
		if got := s.Display(Ref{Col: 1, Row: i + 1}); got != w {
			t.Errorf("row %d (%s): got %q, want %q", i+1, s.Text(Ref{Col: 1, Row: i + 1}), got, w)
		}
	}
	de := FromRows([][]string{{"=12,5%"}}, WithDecimalComma(true))
	if got := de.Display(Ref{}); got != "12,5%" {
		t.Errorf("decimal comma percent: got %q, want 12,5%%", got)
	}
}
