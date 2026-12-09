package sheet

import (
	"reflect"
	"strings"
	"testing"

	"github.com/rivo/uniseg"
)

func lines(markdown string) []string {
	return strings.Split(strings.Trim(markdown, "\n"), "\n")
}

func TestFormattedTablesRoundTripByteForByte(t *testing.T) {
	tables := []string{
		`
| Item   | Qty | Price |       Total |
|--------|----:|------:|------------:|
| Apples |   3 |  1.20 |      =B2*C2 |
| Pears  |   5 |  0.80 |      =B3*C3 |
| Sum    |     |       | =SUM(D2:D3) |
`,
		`
| Item   | Qty | Centered |
| ------ | --: | :------: |
| Apples |   3 |    x     |
| Pears  |  50 |   yyy    |
`,
		`
  | 名前   |  数 | メモ         |
  | :----- | --: | ------------ |
  | りんご |   3 | 🍎 fresh     |
  | 梨     |  12 | a \| b ` + "`c|d`" + ` |
`,
		`
| a |
|---|
`,
		`
| a | b |
|:-:|--:|
| 1 | 2 |
`,
	}
	for _, table := range tables {
		source := lines(table)
		s, err := ParseTable(source)
		if err != nil {
			t.Fatalf("%v\n%s", err, table)
		}
		if got := s.Lines(); !reflect.DeepEqual(got, source) {
			t.Errorf("round trip differs:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(source, "\n"))
		}
	}
}

func TestSerialisingWritesFormulasNeverValues(t *testing.T) {
	s := mustParse(t, `
| a | b |
|---|---|
| 2 | =A2*21 |
`)
	if s.Display(at(t, "B2")) != "42" {
		t.Fatalf("precondition: %q", s.Display(at(t, "B2")))
	}
	if got := s.Lines()[2]; got != "| 2 | =A2*21 |" {
		t.Errorf("got %q", got)
	}
}

func TestUnformattedTableIsAlignedByDisplayWidth(t *testing.T) {
	s, err := ParseTable([]string{
		"名前|数|note",
		":--|--:|:-:",
		"りんご|3|ab",
		"梨|1200|=B2+B3",
	})
	if err != nil {
		t.Fatal(err)
	}
	want := []string{
		"| 名前   |   数 |  note  |",
		"| :----- | ---: | :----: |",
		"| りんご |    3 |   ab   |",
		"| 梨     | 1200 | =B2+B3 |",
	}
	got := s.canonicalLines()
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got:\n%s", strings.Join(got, "\n"))
	}
	for _, line := range got {
		if uniseg.StringWidth(line) != uniseg.StringWidth(got[0]) {
			t.Errorf("line %q is not as wide as the header", line)
		}
	}
	if s.Display(Ref{Col: 2, Row: 2}) != "1203" {
		t.Errorf("formula value %q", s.Display(Ref{Col: 2, Row: 2}))
	}
}

func TestCellSplittingRespectsEscapesAndCodeSpans(t *testing.T) {
	cases := []struct {
		line string
		want []string
	}{
		{"| a | b |", []string{"a", "b"}},
		{"a | b", []string{"a", "b"}},
		{"| a \\| b | c |", []string{"a \\| b", "c"}},
		{"| `a|b` | c |", []string{"`a|b`", "c"}},
		{"| ``a`|b`` | c |", []string{"``a`|b``", "c"}},
		{"| `a | b |", []string{"`a", "b"}},
		{"| a || b |", []string{"a", "", "b"}},
		{"|  |  |", []string{"", ""}},
		{"| a | b", []string{"a", "b"}},
		{"|", []string{""}},
		{"| a \\\\| b |", []string{"a \\\\", "b"}},
		{"| =IF(A1>1,\"x\",\"y\") | 2 |", []string{`=IF(A1>1,"x","y")`, "2"}},
	}
	for _, c := range cases {
		if got := splitRow(c.line); !reflect.DeepEqual(got, c.want) {
			t.Errorf("%q: got %q, want %q", c.line, got, c.want)
		}
	}
}

func TestRaggedRowsArePaddedToTheWidestRow(t *testing.T) {
	s, err := ParseTable([]string{
		"| a | b |",
		"|---|--:|",
		"| 1 |",
		"| 1 | 2 | 3 |",
	})
	if err != nil {
		t.Fatal(err)
	}
	want := []string{
		"| a | b |   |",
		"|---|--:|---|",
		"| 1 |   |   |",
		"| 1 | 2 | 3 |",
	}
	if got := s.canonicalLines(); !reflect.DeepEqual(got, want) {
		t.Errorf("got %q", got)
	}
	if s.Alignment(1) != AlignRight || s.Alignment(2) != AlignNone {
		t.Errorf("alignments %v %v", s.Alignment(1), s.Alignment(2))
	}
}

func TestAddressesCountTheHeaderAsRowOneAndSkipTheDelimiter(t *testing.T) {
	s := mustParse(t, `
| Item | Qty |
|------|-----|
| x    | 7   |
`)
	if s.Text(at(t, "A1")) != "Item" || s.Text(at(t, "B2")) != "7" || s.Rows() != 2 {
		t.Errorf("A1=%q B2=%q rows=%d", s.Text(at(t, "A1")), s.Text(at(t, "B2")), s.Rows())
	}
}

func TestParseTableStopsAtBlankLineAndRejectsNonTables(t *testing.T) {
	s, err := ParseTable([]string{"| a |", "|---|", "| 1 |", "", "| 2 |"})
	if err != nil || s.Rows() != 2 {
		t.Errorf("rows %d err %v", s.Rows(), err)
	}
	rejected := [][]string{
		nil,
		{"| a |"},
		{"| a |", "| b |"},
		{"", "|---|"},
		{"| a |", "|   |"},
		{"| a |", "| -x- |"},
		{"| a |", "| : |"},
	}
	for _, input := range rejected {
		if _, err := ParseTable(input); err != ErrNotATable {
			t.Errorf("%q: got %v", input, err)
		}
	}
}

func TestEditedCellTextIsMadeSafeForTheTable(t *testing.T) {
	cases := []struct{ input, stored string }{
		{"a|b", `a\|b`},
		{`a\|b`, `a\|b`},
		{"`a|b`", "`a|b`"},
		{"  padded  ", "padded"},
		{"line1\nline2", "line1<br>line2"},
		{"line1\r\nline2", "line1<br>line2"},
		{"lonely ` tick | pipe", "lonely \\` tick \\| pipe"},
	}
	for _, c := range cases {
		s := New(3, 2)
		s.SetCell(Ref{Col: 1, Row: 1}, c.input)
		s.SetCell(Ref{Col: 2, Row: 1}, "`after`")
		if got := s.Text(Ref{Col: 1, Row: 1}); got != c.stored {
			t.Errorf("%q stored as %q, want %q", c.input, got, c.stored)
		}
		again, err := ParseTable(s.Lines())
		if err != nil || again.Columns() != 3 || again.Text(Ref{Col: 1, Row: 1}) != c.stored || again.Text(Ref{Col: 2, Row: 1}) != "`after`" {
			t.Errorf("%q did not survive a round trip: %q", c.input, s.Lines())
		}
	}
}

func TestColumnNamesBeyondZ(t *testing.T) {
	names := map[int]string{0: "A", 25: "Z", 26: "AA", 27: "AB", 51: "AZ", 52: "BA", 701: "ZZ", 702: "AAA"}
	for index, name := range names {
		if got := ColumnName(index); got != name {
			t.Errorf("ColumnName(%d) = %q, want %q", index, got, name)
		}
		if got, ok := ColumnIndex(strings.ToLower(name)); !ok || got != index {
			t.Errorf("ColumnIndex(%q) = %d, %v", name, got, ok)
		}
	}
	wide := New(30, 2)
	wide.SetCell(Ref{Col: 27, Row: 1}, "5")
	wide.SetCell(Ref{Col: 0, Row: 1}, "=ab2*2+SUM(AA2:AD2)")
	if got := wide.Display(Ref{Col: 0, Row: 1}); got != "15" {
		t.Errorf("reference beyond Z: %q", got)
	}
	for text, want := range map[string]Ref{"A1": {}, "$C$7": {Col: 2, Row: 6}, "aa10": {Col: 26, Row: 9}} {
		if got, ok := ParseRef(text); !ok || got != want {
			t.Errorf("ParseRef(%q) = %v, %v", text, got, ok)
		}
	}
	for _, text := range []string{"", "A", "1", "A0", "A01", "AAAA1", "A1B", "$", "A$"} {
		if _, ok := ParseRef(text); ok {
			t.Errorf("ParseRef(%q) accepted", text)
		}
	}
}
