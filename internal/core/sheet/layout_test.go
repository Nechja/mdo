package sheet

import (
	"strings"
	"testing"
)

const handAligned = `
| Month | Income | Costs | Net        |
|-------|-------:|------:|------------|
| Jan   |   1200 |   800 | =B2-C2     |
| Total |        |       | =SUM(D2:D3)|
`

func edited(t *testing.T, source string, edit func(s *Sheet)) string {
	t.Helper()
	s, err := ParseTable(strings.Split(strings.Trim(source, "\n"), "\n"))
	if err != nil {
		t.Fatalf("parse: %v\n%s", err, source)
	}
	edit(s)
	return "\n" + strings.Join(s.Lines(), "\n") + "\n"
}

func setting(t *testing.T, cell, text string) func(s *Sheet) {
	return func(s *Sheet) {
		if _, err := s.SetCell(at(t, cell), text); err != nil {
			t.Fatal(err)
		}
	}
}

func TestCellEditsKeepTheHandWrittenLayout(t *testing.T) {
	cases := []struct {
		name   string
		source string
		edit   func(s *Sheet)
		want   string
	}{
		{"shorter text keeps the column width and its right anchoring", handAligned, setting(t, "B2", "5"), `
| Month | Income | Costs | Net        |
|-------|-------:|------:|------------|
| Jan   |      5 |   800 | =B2-C2     |
| Total |        |       | =SUM(D2:D3)|
`},
		{"an empty right aligned cell is filled against the right edge", handAligned, setting(t, "B3", "12"), `
| Month | Income | Costs | Net        |
|-------|-------:|------:|------------|
| Jan   |   1200 |   800 | =B2-C2     |
| Total |     12 |       | =SUM(D2:D3)|
`},
		{"a cell that had no right padding is padded to the old width", handAligned, setting(t, "D3", "=1"), `
| Month | Income | Costs | Net        |
|-------|-------:|------:|------------|
| Jan   |   1200 |   800 | =B2-C2     |
| Total |        |       | =1         |
`},
		{"longer text widens only its own column, in every row", handAligned, setting(t, "B2", "1234567"), `
| Month |  Income | Costs | Net        |
|-------|--------:|------:|------------|
| Jan   | 1234567 |   800 | =B2-C2     |
| Total |         |       | =SUM(D2:D3)|
`},
		{"wide characters are measured in terminal cells", handAligned, setting(t, "A2", "名前名前"), `
| Month    | Income | Costs | Net        |
|----------|-------:|------:|------------|
| 名前名前 |   1200 |   800 | =B2-C2     |
| Total    |        |       | =SUM(D2:D3)|
`},
		{"clearing a cell leaves its slot as wide as it was", handAligned, setting(t, "C2", ""), `
| Month | Income | Costs | Net        |
|-------|-------:|------:|------------|
| Jan   |   1200 |       | =B2-C2     |
| Total |        |       | =SUM(D2:D3)|
`},
		{"alignment only rewrites the delimiter cell", handAligned, func(s *Sheet) {
			_ = s.SetAlignment(0, AlignCenter)
			_ = s.SetAlignment(1, AlignNone)
		}, `
| Month | Income | Costs | Net        |
|:-----:|--------|------:|------------|
| Jan   |   1200 |   800 | =B2-C2     |
| Total |        |       | =SUM(D2:D3)|
`},
		{"a compact table stays compact", "a|b\n-|-\n1|2", setting(t, "B2", "hello"), `
a|b
-|-
1|hello
`},
		{"a ragged column grows only the edited cell", "| a | b |\n|:-:|---|\n|  x  | 2 |\n| yyy | 3 |", setting(t, "A2", "wider"), `
| a | b |
|:-:|---|
| wider | 2 |
| yyy | 3 |
`},
		{"a shorter value in a ragged column keeps the table's own spacing", "| a | b |\n|---|---|\n| 1 | =SUM(1,2) |\n| 3 | 4 |", setting(t, "B2", "7"), `
| a | b |
|---|---|
| 1 | 7 |
| 3 | 4 |
`},
		{"a shorter value in a tight table stays tight", "|Month|Income|\n|-|-:|\n|Jan|1200|\n|Feb|1350|", setting(t, "B2", "7"), `
|Month|Income|
|-|-:|
|Jan|7|
|Feb|1350|
`},
		{"a spaced delimiter keeps its spaces when the column widens", "| a | b |\n| - | - |\n| 1 | 2 |", setting(t, "A2", "100"), `
| a   | b |
| --- | - |
| 100 | 2 |
`},
		{"a block quote keeps its markers", "> | a | b |\n> |---|---|\n> | 1 | =A2*2 |", setting(t, "A2", "500"), `
> | a   | b |
> |-----|---|
> | 500 | =A2*2 |
`},
		{"a list item keeps its marker and indentation", "- | a | b |\n  |---|---|\n  | 1 | =A2*2 |", setting(t, "B1", "bb"), `
- | a | bb |
  |---|---|
  | 1 | =A2*2 |
`},
	}
	for _, c := range cases {
		if got := edited(t, c.source, c.edit); got != c.want {
			t.Errorf("%s:\n%s\nwant:\n%s", c.name, got, c.want)
		}
	}
}

func TestStructuralEditsOfNestedTablesKeepEveryPrefix(t *testing.T) {
	insert := func(s *Sheet) { _ = s.InsertRow(2) }
	cases := []struct{ source, want string }{
		{"1. | a | b |\n   |---|---|\n   | 1 | =A2*2 |", `
1. | a | b     |
   |---|-------|
   | 1 | =A2*2 |
   |   |       |
`},
		{">> | a | b |\n>> |---|---|\n> > | 1 | =A2*2 |", `
>> | a | b     |
>> |---|-------|
>> | 1 | =A2*2 |
>> |   |       |
`},
	}
	for _, c := range cases {
		if got := edited(t, c.source, insert); got != c.want {
			t.Errorf("%q:\n%s\nwant:\n%s", c.source, got, c.want)
		}
	}
}

func TestNestedTablesAreFoundAndAddressedWithoutTheirPrefix(t *testing.T) {
	document := strings.Split(`> quoted
>
> | n | twice |
> |---|-------|
> | 4 | =A2*2 |
> after

- item
- | k | v |
  |---|---|
  | 3 | =A2+1 |
- | not | a table |
|---|---|
`, "\n")
	w := ParseDocument(document)
	if w.Tables() != 3 {
		t.Fatalf("tables: %d", w.Tables())
	}
	quoted, listed, loose := w.Sheet(0), w.Sheet(1), w.Sheet(2)
	if span := w.Span(0); span.First != 2 || span.End != 5 {
		t.Errorf("quoted span %+v", span)
	}
	if quoted.Text(at(t, "A1")) != "n" || quoted.Display(at(t, "B2")) != "8" || quoted.RowPrefix(1) != "> " {
		t.Errorf("quoted table: A1=%q B2=%q prefix=%q", quoted.Text(at(t, "A1")), quoted.Display(at(t, "B2")), quoted.RowPrefix(1))
	}
	if listed.Text(at(t, "A1")) != "k" || listed.Display(at(t, "B2")) != "4" || listed.RowPrefix(0) != "- " || listed.RowPrefix(1) != "  " {
		t.Errorf("listed table: A1=%q B2=%q prefixes %q %q", listed.Text(at(t, "A1")), listed.Display(at(t, "B2")), listed.RowPrefix(0), listed.RowPrefix(1))
	}
	if loose.RowPrefix(0) != "" || loose.Text(at(t, "A1")) != "-" {
		t.Errorf("a marker whose delimiter row is outside the item must stay a cell: prefix %q A1 %q", loose.RowPrefix(0), loose.Text(at(t, "A1")))
	}
}
