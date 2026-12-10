package sheet

import (
	"reflect"
	"testing"
)

func TestCSVParsingFollowsRFC4180(t *testing.T) {
	cases := []struct {
		data string
		want [][]string
	}{
		{"a,b\n1,2\n", [][]string{{"a", "b"}, {"1", "2"}}},
		{"a,b\r\n1,2", [][]string{{"a", "b"}, {"1", "2"}}},
		{`"a,b","say ""hi"""` + "\n", [][]string{{"a,b", `say "hi"`}}},
		{"\"line1\nline2\",x\n", [][]string{{"line1\nline2", "x"}}},
		{"\"line1\r\nline2\",x\r\n", [][]string{{"line1\r\nline2", "x"}}},
		{"a,,c\n,,\n", [][]string{{"a", "", "c"}, {"", "", ""}}},
		{"a,\"\"\n\"\"\n", [][]string{{"a", ""}, {""}}},
		{"\xEF\xBB\xBFa,b\n", [][]string{{"a", "b"}}},
		{"it's 5\" wide,x\n", [][]string{{`it's 5" wide`, "x"}}},
		{"", nil},
		{"a\n\nb\n", [][]string{{"a"}, {"b"}}},
		{"\"unterminated,x\n", [][]string{{"unterminated,x\n"}}},
	}
	for _, c := range cases {
		if got := ParseCSV(c.data, ','); !reflect.DeepEqual(got, c.want) {
			t.Errorf("%q: got %q, want %q", c.data, got, c.want)
		}
	}
	if got := ParseCSV("a\tb,c\t\"d\te\"\n", '\t'); !reflect.DeepEqual(got, [][]string{{"a", "b,c", "d\te"}}) {
		t.Errorf("tsv: %q", got)
	}
}

func TestCSVRoundTripWithQuotesNewlinesAndPipes(t *testing.T) {
	source := "Item,Note,Total\n" +
		"\"Apples, red\",\"she said \"\"ok\"\"\",\"=B2&\"\"!\"\"\"\n" +
		"Pears,\"two\nlines\",a|b\n" +
		"\"=SUM(1,2)\",,\"=IF(A2=\"\"x\"\",1,2)\"\n"
	s := FromCSV(source, ',')
	if got := s.CSV(',', ExportFormulas); got != source {
		t.Errorf("formulas export:\n%s\nwant:\n%s", got, source)
	}
	if got := s.Text(at(t, "B3")); got != "two<br>lines" {
		t.Errorf("newline stored as %q", got)
	}
	reparsed, err := ParseTable(s.Lines())
	if err != nil || reparsed.CSV(',', ExportFormulas) != source {
		t.Errorf("csv -> markdown -> csv differs: %v\n%s", err, reparsed.CSV(',', ExportFormulas))
	}
	tsv := s.CSV('\t', ExportFormulas)
	if got := FromCSV(tsv, '\t').CSV(',', ExportFormulas); got != source {
		t.Errorf("through tsv:\n%s", got)
	}
}

func TestCSVExportOfComputedValues(t *testing.T) {
	s := mustParse(t, `
| Item        | Qty | Price | Total       |
|-------------|----:|------:|------------:|
| Apples, red |   3 |  1.20 | =B2*C2      |
| Pears       |   5 |  0.80 | =B3*C3      |
| Sum         |     |       | =SUM(D2:D3) |
| Bad         |     |       | =1/0        |
`)
	want := "Item,Qty,Price,Total\n\"Apples, red\",3,1.20,3.60\nPears,5,0.80,4.00\nSum,,,7.60\nBad,,,#DIV/0!\n"
	if got := s.CSV(',', ExportValues); got != want {
		t.Errorf("got:\n%s", got)
	}
}
