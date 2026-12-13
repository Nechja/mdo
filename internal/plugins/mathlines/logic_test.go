package mathlines

import (
	"reflect"
	"slices"
	"strings"
	"testing"

	"mdoffice/internal/core/buffer"
	"mdoffice/internal/core/sheet"
)

func TestRowCellSpansHonoursEscapesAndCode(t *testing.T) {
	cases := []struct {
		line string
		want []string
	}{
		{"| a | b |", []string{"a", "b"}},
		{"a | b", []string{"a", "b"}},
		{"|a|b|c|", []string{"a", "b", "c"}},
		{`| a \| b | c |`, []string{`a \| b`, "c"}},
		{"| `x | y` | z |", []string{"`x | y`", "z"}},
		{"| ``a ` | b`` | z |", []string{"``a ` | b``", "z"}},
		{"| `open | z |", []string{"`open", "z"}},
		{"  | 日本 |  | 🎉 |", []string{"日本", "", "🎉"}},
		{"> > | q | r |", []string{"q", "r"}},
		{"- | l | m |", []string{"l", "m"}},
		{"  3. | n |", []string{"n"}},
		{"| only |", []string{"only"}},
		{"|  |", []string{""}},
	}
	for _, c := range cases {
		var got []string
		sh, err := sheet.ParseTable([]string{c.line, strings.Repeat(" ", len(c.line)-len(strings.TrimLeft(c.line, " >-3."))) + strings.Repeat(">", strings.Count(c.line, ">")) + "|-|"})
		if err != nil {
			t.Fatalf("%q: %v", c.line, err)
		}
		for _, span := range rowCellSpans(c.line, prefixLength(sh, 0, c.line)) {
			got = append(got, c.line[span.start:span.end])
		}
		if !reflect.DeepEqual(got, c.want) {
			t.Errorf("rowCellSpans(%q) = %q, want %q", c.line, got, c.want)
		}
	}
	line := "| ab | cd | ef |"
	for col, want := range map[int]int{0: 0, 3: 0, 4: 0, 5: 1, 9: 1, 12: 2, 16: 2} {
		if got := columnAtByte(line, 0, col); got != want {
			t.Errorf("columnAtByte(%d) = %d, want %d", col, got, want)
		}
	}
}

func TestOnlyListMarkersOutsideTheirItemStayCells(t *testing.T) {
	for document, want := range map[string]int{
		"> | a | b |\n> |---|---|\n> | 1 | 2 |":     1,
		"- | a | b |\n  |---|---|\n  | 1 | 2 |":     1,
		"12. | a |\n    |---|\n    | 1 |":           1,
		"- | a | b |\n|---|---|---|\n| 1 | 2 | 3 |": 0,
		"| - | - |\n|---|---|\n| 1 | 2 |":           1,
		"  | a |\n  |---|\n  | 1 |":                 1,
	} {
		if got := parseTables(strings.Split(document, "\n"), 2).count(); got != want {
			t.Errorf("%q: %d tables can be opened, want %d", document, got, want)
		}
	}
}

func TestScanRefs(t *testing.T) {
	cases := []struct {
		text string
		want []string
	}{
		{"=A1+B2", []string{"A1", "B2"}},
		{"=SUM(A1:B3)*$C$4", []string{"A1:B3", "C4"}},
		{`="A1"&B2`, []string{"B2"}},
		{"=SUM(B:C)", []string{"B1:C9"}},
		{"=LOG10(A1)", []string{"A1"}},
		{"=prices!B2+B3", []string{"!B2", "B3"}},
		{"**=A1**", []string{"A1"}},
		{"A1+B2", nil},
		{"=A1:", []string{"A1"}},
		{"=SUM(", nil},
	}
	for _, c := range cases {
		var got []string
		for _, token := range scanRefs(c.text, 9) {
			label := token.area.text()
			if token.sheet != "" {
				label = "!" + label
			}
			got = append(got, label)
			if token.start < 0 || token.end > len(c.text) || token.start >= token.end {
				t.Errorf("scanRefs(%q): bad token bounds %+v", c.text, token)
			}
		}
		if !reflect.DeepEqual(got, c.want) {
			t.Errorf("scanRefs(%q) = %q, want %q", c.text, got, c.want)
		}
	}
}

func TestReferenceColoursRepeatForTheSameArea(t *testing.T) {
	refs := scanRefs("=A1+B2+A1+C3+B2", 9)
	var got []int
	for i := range refs {
		got = append(got, refColorIndex(refs, i))
	}
	if want := []int{0, 1, 0, 2, 1}; !reflect.DeepEqual(got, want) {
		t.Errorf("colour indexes %v, want %v", got, want)
	}
}

func TestAcceptsReferenceAndFunctionPrefix(t *testing.T) {
	accepts := map[string]bool{
		"=": true, "=SUM(": true, "=A1+": true, "=A1": false, "=SUM(A1,": true, "=SUM(A1, ": true,
		"plain": false, `="text`: false, `="a"&`: true, "=A1:": true, "=1<": true, "": false, "=SU": false,
	}
	for text, want := range accepts {
		if got := acceptsReference(text, len(text)); got != want {
			t.Errorf("acceptsReference(%q) = %v, want %v", text, got, want)
		}
	}
	if acceptsReference("=A1+B2", 4) {
		t.Errorf("a caret directly before a word must not start point mode")
	}
	prefixes := map[string]string{
		"=su": "su", "=SUM(av": "av", "=A1+ro": "ro", "=1+": "", "=": "", "text": "", `="su`: "", "=prices!b": "", "=A1:b": "", "=$A": "", "=2x": "",
	}
	for text, want := range prefixes {
		start, got, ok := functionPrefix(text, len(text))
		if ok != (want != "") || got != want {
			t.Errorf("functionPrefix(%q) = %q, %v; want %q", text, got, ok, want)
		}
		if ok && text[start:] != want {
			t.Errorf("functionPrefix(%q) starts at %d", text, start)
		}
	}
	if got := enclosingFunction("=IF(SUM(A1:A2)>3, ", len("=IF(SUM(A1:A2)>3, ")); got != "IF" {
		t.Errorf("enclosingFunction = %q, want IF", got)
	}
	if got := enclosingFunction("=IF(sum(A1", len("=IF(sum(A1")); got != "SUM" {
		t.Errorf("enclosingFunction = %q, want SUM", got)
	}
}

func TestEveryEngineFunctionHasAHint(t *testing.T) {
	for _, name := range functionNames() {
		hint := hintFor(name)
		if !strings.HasPrefix(hint.signature, name+"(") || hint.summary == "" {
			t.Errorf("function %s has no usable hint: %+v", name, hint)
		}
	}
	if got := matchingFunctions("su"); !reflect.DeepEqual(got, []string{"SUM", "SUMIF", "SUMIFS", "SUBSTITUTE", "SUMPRODUCT"}) {
		t.Errorf("matchingFunctions(su) = %v", got)
	}
}

func TestParseArea(t *testing.T) {
	for text, want := range map[string]string{"b2": "B2", "B2": "B2", "C3:A1": "A1:C3", "$A$1:$B$2": "A1:B2", " D4 ": "D4", "A": "", "1": "", "A1:": "", "A1:B": ""} {
		got, ok := parseArea(text)
		if ok != (want != "") || ok && got.text() != want {
			t.Errorf("parseArea(%q) = %v, %v; want %q", text, got, ok, want)
		}
	}
}

func TestParseSheetSize(t *testing.T) {
	cases := map[string][2]int{
		"4x5": {4, 5}, " 3 X 2 ": {3, 2}, "2×9": {2, 9}, "1x2": {1, 2}, "1x1": {}, "52x2000": {52, 2000},
		"0x5": {}, "53x2": {}, "2x2001": {}, "4": {}, "axb": {}, "4x": {}, "": {}, "-1x3": {},
	}
	for text, want := range cases {
		columns, rows, ok := parseSheetSize(text)
		if ok != (want != [2]int{}) || ok && (columns != want[0] || rows != want[1]) {
			t.Errorf("parseSheetSize(%q) = %d, %d, %v; want %v", text, columns, rows, ok, want)
		}
	}
	lines := blankSheetLines(3, 3)
	if len(lines) != 4 || rowCellSpans(lines[0], 0)[2] == (cellSpan{}) || len(rowCellSpans(lines[3], 0)) != 3 {
		t.Errorf("blankSheetLines(3, 3) = %q", lines)
	}
	for _, s := range starters {
		if book := parseBook(s.lines(), 2); book.Tables() != 1 || book.Sheet(0).Rows() < 4 {
			t.Errorf("the %s starter is not a sheet: %q", s.name, s.lines())
		}
	}
}

func TestParseClipboard(t *testing.T) {
	cases := []struct {
		text string
		want [][]string
	}{
		{"a\tb\nc\td", [][]string{{"a", "b"}, {"c", "d"}}},
		{"a\tb\r\nc\td\r\n", [][]string{{"a", "b"}, {"c", "d"}}},
		{"a\tb\nc", [][]string{{"a", "b"}, {"c", ""}}},
		{"x,y\n1,2\n", [][]string{{"x", "y"}, {"1", "2"}}},
		{"n,c\n\"Nut, big\",12", [][]string{{"n", "c"}, {"Nut, big", "12"}}},
		{"one, two", [][]string{{"one, two"}}},
		{"Hello, world\nplain line", [][]string{{"Hello, world"}, {"plain line"}}},
		{"single", [][]string{{"single"}}},
		{"a\n\nb\n", [][]string{{"a"}, {""}, {"b"}}},
		{"", nil},
	}
	for _, c := range cases {
		if got := parseClipboard(c.text); !reflect.DeepEqual(got, c.want) {
			t.Errorf("parseClipboard(%q) = %q, want %q", c.text, got, c.want)
		}
	}
	if got := formatTSV([][]string{{"a", "b\tc"}, {"line<br>break", ""}}); got != "a\t\"b\tc\"\n\"line\nbreak\"\t" {
		t.Errorf("formatTSV = %q", got)
	}
	if delimiterOfPath("x.TSV") != '\t' || delimiterOfPath("x.csv") != ',' || sniffDelimiter("a;b;c\n1;2;3\n") != ';' || sniffDelimiter("a\tb\n") != '\t' || sniffDelimiter("a,b\n") != ',' {
		t.Errorf("delimiters are not detected")
	}
}

func sheetOf(t *testing.T, lines ...string) *sheet.Sheet {
	t.Helper()
	book := parseBook(lines, 2)
	if book.Tables() != 1 {
		t.Fatalf("fixture has %d tables", book.Tables())
	}
	return book.Sheet(0)
}

func TestSortBlocksKeepDerivedRowsInPlace(t *testing.T) {
	head := []string{"| k | v |", "| - | - |"}
	cases := []struct {
		rows   []string
		blocks []sheet.RowBlock
	}{
		{[]string{"| a | 1 |", "| b | 2 |", "| sum | =SUM(B2:B3) |"}, []sheet.RowBlock{{First: 1, Last: 2}}},
		{[]string{"| a | 1 |", "| b | =B2*2 |", "| c | =B2*3 |"}, []sheet.RowBlock{{First: 1, Last: 1}}},
		{[]string{"| a | 1 |", "| b | 2 |", "| sum | =SUM(B2:B3) |", "| avg | =AVERAGE(B2:B3) |"}, []sheet.RowBlock{{First: 1, Last: 2}}},
		{[]string{"| a | 1 |", "| b | 2 |"}, []sheet.RowBlock{{First: 1, Last: 2}}},
		{[]string{"| a | 1 |", "| s | =B2 |", "| c | 3 |", "| d | 4 |"}, []sheet.RowBlock{{First: 1, Last: 1}, {First: 3, Last: 4}}},
	}
	for _, c := range cases {
		got := sheetOf(t, append(append([]string{}, head...), c.rows...)...).SortBlocks()
		if !slices.Equal(got, c.blocks) {
			t.Errorf("SortBlocks(%q) = %v; want %v", c.rows, got, c.blocks)
		}
	}
}

func TestSelectionStatsAndErrors(t *testing.T) {
	sh := sheetOf(t, "| a | b |", "| - | - |", "| 1 | x |", "| 2.5 | =A2/0 |", "|  | =A2+A3 |")
	stats := statsOf(sh, area{0, 1, 1, 3})
	if stats.count != 5 || stats.numbers != 3 || stats.sum != 7 {
		t.Errorf("statsOf = %+v", stats)
	}
	code, message, ok := cellError(sh, sheet.Ref{Col: 1, Row: 2})
	if !ok || code != "#DIV/0!" || message == "" {
		t.Errorf("cellError = %q, %q, %v", code, message, ok)
	}
	if _, _, ok := cellError(sh, sheet.Ref{Col: 1, Row: 1}); ok {
		t.Errorf("a plain cell reports an error")
	}
	if !hasFormulas(sh) || hasFormulas(sheetOf(t, "| a |", "| - |", "| 1 |")) {
		t.Errorf("hasFormulas is wrong")
	}
	aritySheet := sheetOf(t, "| a | b |", "| - | - |", "| 1 | =SUMIF(A2) |")
	if _, msg, ok := cellError(aritySheet, sheet.Ref{Col: 1, Row: 1}); !ok || !strings.Contains(msg, "SUMIF") {
		t.Errorf("wrong-arity cellError = %q, %v", msg, ok)
	}
	for _, errCode := range []sheet.ErrorCode{
		sheet.ErrorDivisionByZero, sheet.ErrorReference, sheet.ErrorName, sheet.ErrorValue,
		sheet.ErrorCycle, sheet.ErrorSyntax, sheet.ErrorNumber, sheet.ErrorNotAvailable,
	} {
		if sheet.ExplainError(errCode) == "" {
			t.Errorf("no explanation for %s", errCode)
		}
	}
}

func TestTableSetSkipsLooseListTablesAndMapsLines(t *testing.T) {
	lines := []string{"| a | b |", "| - | - |", "| 1 | 2 |", "", "- | q |", "| - | - |", "| 1 | 2 |", "", "<!-- sheet: named -->", "| c |", "| - |", "| 3 |"}
	set := parseTables(lines, 2)
	if set.count() != 2 || set.count() != len(set.indexes()) || set.addressableAt(2) != 0 || set.addressableAt(3) != -1 || set.addressableAt(5) != -1 {
		t.Fatalf("addressable tables are wrong: %+v", set.addressable)
	}
	last := set.indexes()[len(set.indexes())-1]
	if set.label(0) != "Table 1" || set.label(last) != "named" || set.addressableAt(11) != last {
		t.Errorf("labels: %q, %q", set.label(0), set.label(last))
	}
	span := set.book.Span(0)
	for line, want := range map[int]int{0: 0, 2: 1} {
		if row, ok := sheetRowOfLine(span, line); !ok || row != want || lineOfSheetRow(span, row) != line {
			t.Errorf("line %d maps to row %d, %v", line, row, ok)
		}
	}
	if _, ok := sheetRowOfLine(span, 1); ok {
		t.Errorf("the alignment row maps to a sheet row")
	}
	if _, ok := sheetRowOfLine(span, 3); ok {
		t.Errorf("a line after the table maps to a sheet row")
	}
}

func TestDocStateShiftsSpansWithEdits(t *testing.T) {
	lines := []string{"x", "| a |", "| - |", "| =1+1 |", "", "| b |", "| - |", "| =2 |"}
	st := newDocState(parseTables(lines, 2), 1)
	if st.tableAt(3) != 0 || st.tableAt(4) != -1 || st.tableAt(7) != 1 || st.tableAt(0) != -1 {
		t.Fatalf("tableAt before edits: %+v", st.spans)
	}
	st.shift(buffer.Change{FirstLine: 0, OldLastLine: 0, NewLastLine: 2})
	if st.tableAt(5) != 0 || st.tableAt(2) != -1 || st.tableAt(9) != 1 {
		t.Errorf("spans after inserting lines above: %+v", st.spans)
	}
	st.shift(buffer.Change{FirstLine: 5, OldLastLine: 5, NewLastLine: 6})
	if st.tableAt(6) != 0 || st.tableAt(10) != 1 || st.tableAt(7) != -1 {
		t.Errorf("spans after growing the first table: %+v", st.spans)
	}
	st.shift(buffer.Change{FirstLine: 3, OldLastLine: 6, NewLastLine: 3})
	if st.spans[0].End-st.spans[0].First < 2 || st.tableAt(7) != 1 {
		t.Errorf("spans after deleting most of the first table: %+v", st.spans)
	}
}

func TestCycleReferenceWalksTheFourForms(t *testing.T) {
	text, caret := "=SUM(A1:B2)+c3", 6
	var seen []string
	for i := 0; i < 4; i++ {
		var ok bool
		text, caret, ok = cycleReference(text, caret, 9)
		if !ok {
			t.Fatalf("no reference under the caret in %q", text)
		}
		seen = append(seen, text)
	}
	want := []string{"=SUM($A$1:$B$2)+c3", "=SUM(A$1:B$2)+c3", "=SUM($A1:$B2)+c3", "=SUM(A1:B2)+c3"}
	if !reflect.DeepEqual(seen, want) {
		t.Errorf("cycle: %q", seen)
	}
	if got, _, _ := cycleReference("=A:B", 2, 9); got != "=$A:$B" {
		t.Errorf("column range: %q", got)
	}
	if _, _, ok := cycleReference(`="A1"+1`, 3, 9); ok {
		t.Errorf("a reference inside a string was cycled")
	}
}

func TestSeriesContinueNumbersAndDatesOnly(t *testing.T) {
	cases := []struct {
		cells []string
		index int
		want  string
		ok    bool
	}{
		{[]string{"1", "2"}, 3, "4", true},
		{[]string{"10", "7.5"}, 2, "5", true},
		{[]string{"0.1", "0.2", "0.3"}, 3, "0.4", true},
		{[]string{"2026-01-30", "2026-01-31"}, 2, "2026-02-01", true},
		{[]string{"2026-01-01", "2026-01-08"}, 2, "2026-01-15", true},
		{[]string{"1", "2", "4"}, 3, "", false},
		{[]string{"1"}, 1, "", false},
		{[]string{"a", "b"}, 2, "", false},
		{[]string{"1", "=A1+1"}, 2, "", false},
		{[]string{"$1", "$2"}, 2, "", false},
		{[]string{"1", "2026-01-01"}, 2, "", false},
	}
	for _, c := range cases {
		got, ok := seriesAlong(c.cells).at(c.index)
		if ok != c.ok || got != c.want {
			t.Errorf("%q at %d: %q, %v; want %q, %v", c.cells, c.index, got, ok, c.want, c.ok)
		}
	}
}

func TestChangedAreaBoundsTheDifferingCells(t *testing.T) {
	base := sheetOf(t, "| a | b | c |", "|---|---|---|", "| 1 | 2 | 3 |", "| 4 | 5 | 6 |")
	edited := sheetOf(t, "| a | b | c |", "|---|---|---|", "| 1 | x | 3 |", "| 4 | 5 | y |")
	if got, ok := changedArea(base, edited); !ok || got != (area{1, 1, 2, 2}) {
		t.Errorf("cell edits: %+v %v", got, ok)
	}
	longer := sheetOf(t, "| a | b | c |", "|---|---|---|", "| 1 | 2 | 3 |", "| 4 | 5 | 6 |", "|   |   |   |")
	if got, ok := changedArea(base, longer); !ok || got != (area{0, 3, 2, 3}) {
		t.Errorf("appended row: %+v %v", got, ok)
	}
	if _, ok := changedArea(base, base); ok {
		t.Errorf("identical sheets report a change")
	}
}
