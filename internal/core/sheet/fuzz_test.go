package sheet

import (
	"reflect"
	"strings"
	"testing"
)

func FuzzFormula(f *testing.F) {
	seeds := []string{
		"1+2*3", "-2^2", "SUM(A1:B3)", "IF(A1>1,\"x\",\"y\")", "$A$1+A$1+$A1", "B:B", "2:2", "1e3%", "\"a\"&1",
		"VLOOKUP(1,A1:C3,2)", "TEXT(1234.5,\"#,##0.00\")", "DATE(2026,12,1)", "budget!B2", "((((", "1 2", "#REF!+1",
		"SUM(A1:", "A1:B", "MID(\"x\",1e9,1e9)", "ROUND(1e300,300)", "TEXT(1,\"%%%%%%%%\")", "LEFT(\"é\",1)",
		"COUNTIF(A:A,\"*a*?~*\")", "INDEX(A1:C3,MATCH(1,A:A,0),2)", "1<>2<=3>=4", "TEXT(NOW(),\"yyyy-mm-dd hh:mm:ss\")",
	}
	for _, seed := range seeds {
		f.Add(seed)
	}
	f.Fuzz(func(t *testing.T, body string) {
		if len(body) > 2000 {
			return
		}
		text := "=" + body
		s := FromRows([][]string{
			{"h", "2", "x"},
			{"1", "2026-12-01", "true"},
			{"", "=A2+1", "=1/0"},
		}, WithClock(fixedClock))
		target := Ref{Col: 0, Row: 2}
		if _, err := s.SetCell(target, text); err != nil {
			t.Fatal(err)
		}
		incremental := s.Value(target)
		_ = s.Display(target)
		failure, failed := s.FormulaError(target)
		if failed && (failure.Pos < 0 || failure.Pos > len(s.Text(target))) {
			t.Fatalf("error position %d outside %q", failure.Pos, s.Text(target))
		}
		s.Recalculate()
		if full := s.Value(target); full != incremental {
			t.Fatalf("incremental %+v, full %+v for %q", incremental, full, text)
		}
		stored := s.Text(target)
		if unchanged := ShiftFormula(stored, 0, 0); unchanged != stored {
			t.Fatalf("shifting by nothing rewrote %q to %q", stored, unchanged)
		}
		shifted := ShiftFormula(stored, 1, 1)
		if away := ShiftFormula(shifted, 2, 2); !strings.Contains(away, string(ErrorReference)) {
			if back := ShiftFormula(away, -2, -2); back != shifted {
				t.Fatalf("shift there and back: %q became %q", shifted, back)
			}
		}
		s.InsertRow(1)
		s.InsertColumn(0)
		s.MoveRow(1, 2)
		s.SortRows(1, true)
		s.DeleteColumn(1)
		s.DeleteRow(1)
		_ = s.CSV(',', ExportValues)
		if _, err := ParseTable(s.Lines()); err != nil {
			t.Fatalf("sheet no longer serialises to a table: %v", err)
		}
	})
}

func FuzzTable(f *testing.F) {
	seeds := []string{
		"| a | b |\n|---|--:|\n| 1 | =A2*2 |",
		"a|b\n:-:|:--\n`x|y`|\\|",
		"| 名前 | 数 |\n| --- | --- |\n| りんご | 3 |",
		"|a|\n|-|\n|`|\n|``|`|",
		"| = | =A1 |\n|---|---|\n| =SUM(A:B) | =B2 |",
		"  | x |\n  |:-:|\n\n| y |",
		"\\|\n-\n\\",
		"|\n-|-|-\n|||||",
	}
	for _, seed := range seeds {
		f.Add(seed)
	}
	f.Fuzz(func(t *testing.T, document string) {
		if len(document) > 2000 {
			return
		}
		source := strings.Split(document, "\n")
		_ = FindTables(source)
		_ = ParseDocument(source)
		s, err := ParseTable(source, WithClock(fixedClock))
		if err != nil {
			return
		}
		first := s.Lines()
		again, err := ParseTable(first)
		if err != nil {
			t.Fatalf("serialised table does not parse: %v\n%q", err, first)
		}
		if again.Rows() != s.Rows() || again.Columns() != s.Columns() {
			t.Fatalf("shape changed from %dx%d to %dx%d\n%q", s.Columns(), s.Rows(), again.Columns(), again.Rows(), first)
		}
		if second := again.Lines(); !reflect.DeepEqual(first, second) {
			t.Fatalf("serialising is not stable:\n%q\n%q", first, second)
		}
		for row := 0; row < s.Rows(); row++ {
			for col := 0; col < s.Columns(); col++ {
				_ = s.Display(Ref{Col: col, Row: row})
			}
		}
		_ = FromCSV(s.CSV(',', ExportFormulas), ',').Lines()
		s.SortRows(0, false)
		s.InsertColumn(0)
		s.MoveColumn(0, s.Columns()-1)
		s.InsertRow(1)
		s.DeleteColumn(0)
		if _, err := ParseTable(s.Lines()); err != nil {
			t.Fatalf("edited table does not parse: %v", err)
		}
	})
}
