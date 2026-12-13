package sheet

import (
	"fmt"
	"strings"
	"testing"
)

var errorSources = map[string]ErrorCode{
	"1/0": ErrorDivisionByZero, "NOPE(1)": "#NAME?", `"x"*1`: "#VALUE!", "Z99": ErrorReference,
}

var swallowsErrors = map[string]bool{
	"IF": true, "IFERROR": true, "IFNA": true,
	"COUNT": true, "COUNTA": true,
	"ISBLANK": true, "ISNUMBER": true, "ISTEXT": true, "ISERROR": true,
}

func TestEveryFunctionPassesAnErrorArgumentThrough(t *testing.T) {
	for _, name := range NewRegistry().Names() {
		if swallowsErrors[name] {
			continue
		}
		for source := range errorSources {
			for arity := 1; arity <= 3; arity++ {
				args := strings.TrimPrefix(strings.Repeat("1,", arity-1)+source, ",")
				formula := "=" + name + "(" + args + ")"
				got := shown(formula)
				if !strings.HasPrefix(got, "#") {
					t.Errorf("%s = %q, want an error", formula, got)
				}
			}
		}
	}
}

func TestErrorsSurviveOperatorsAndTheRightOneWins(t *testing.T) {
	cases := map[string]string{
		"=1/0+NOPE(1)": "#DIV/0!", "=-(1/0)": "#DIV/0!", `=(1/0)&"x"`: "#DIV/0!",
		"=(1/0)=1": "#DIV/0!", "=IFERROR(1/0,7)": "7", `=IF(1/0,1,2)`: "#DIV/0!",
		"=SUM(1,Z99)": "#REF!", `=SUM("a",1)`: "#VALUE!",
	}
	for formula, want := range cases {
		if got := shown(formula); got != want {
			t.Errorf("%s = %q, want %q", formula, got, want)
		}
	}
}

func TestNumbersAtTheEdgesOfFloatingPoint(t *testing.T) {
	cases := map[string]string{
		"=0.1+0.2": "0.3", "=0.1+0.2=0.3": "TRUE", "=1e308*10": "#NUM!", "=2^1024": "#NUM!",
		"=-0": "0", "=0*-1": "0", "=1/3*3": "1", "=1e308": "1e+308", "=SQRT(-1)": "#NUM!",
		"=MOD(-1,3)": "2", "=MOD(5,0)": "#DIV/0!", "=ROUND(-2.5,0)": "-3", "=ROUND(1.005,2)": "1.01",
	}
	for formula, want := range cases {
		if got := shown(formula); got != want {
			t.Errorf("%s = %q, want %q", formula, got, want)
		}
	}
}

func TestDatesAcrossLeapDaysAndDaylightSaving(t *testing.T) {
	cases := map[string]string{
		"=DATE(2024,2,29)": "2024-02-29", "=DATE(2023,2,29)": "2023-03-01",
		"=DATE(2024,2,29)+365": "2025-02-28", "=DATE(2024,3,10)-DATE(2024,3,9)": "1",
		"=DATE(2024,11,3)+1": "2024-11-04", "=DATE(2024,13,1)": "2025-01-01", "=DATE(2024,0,0)": "2023-11-30",
		"=DATE(2100,3,1)-DATE(2100,2,28)": "1", "=DATE(2000,3,1)-DATE(2000,2,28)": "2",
	}
	for formula, want := range cases {
		if got := shown(formula); got != want {
			t.Errorf("%s = %q, want %q", formula, got, want)
		}
	}
}

func TestAggregatesTellEmptyZeroTextAndBooleansApart(t *testing.T) {
	cells := []string{"", "0", "x", "5", "TRUE"}
	cases := map[string]string{
		"=SUM(A1:A5)": "5", "=AVERAGE(A1:A5)": "2.5", "=COUNT(A1:A5)": "2", "=COUNTA(A1:A5)": "4",
		"=MIN(A1:A5)": "0", "=MAX(A1:A5)": "5", "=A1+1": "1", "=A3+1": "#VALUE!", `=A1&"z"`: "z",
		"=AVERAGE(A1)": "#DIV/0!", "=SUM(A:A)": "5", "=COUNT(A:A)": "2", "=A1=0": "TRUE", `=A1=""`: "TRUE",
	}
	for formula, want := range cases {
		if got := shown(formula, cells...); got != want {
			t.Errorf("%s = %q, want %q", formula, got, want)
		}
	}
	if got := shown("=SUM(1:1)"); got != "#CYCLE!" {
		t.Errorf("a whole-row reference that includes the formula = %q, want #CYCLE!", got)
	}
}

func TestEscapedPipesAndBackticksAreOneCharacterInValues(t *testing.T) {
	s := mustParse(t, "| a | b | c |\n|---|---|---|\n| p \\| q | `x|y` | \\`tick |\n| =LEN(A2) | =A2=\"p \\| q\" | =LEN(C2) |")
	cases := map[string]string{"A3": "5", "B3": "TRUE", "C3": "5"}
	for cell, want := range cases {
		if got := s.Display(at(t, cell)); got != want {
			t.Errorf("%s = %q, want %q", cell, got, want)
		}
	}
	if got := s.Text(at(t, "B2")); got != "`x|y`" {
		t.Errorf("a pipe inside a code span stays in its cell: %q", got)
	}
}

func TestFiftyNamedSheetsReferringAlongAChainAndBack(t *testing.T) {
	var b strings.Builder
	for i := 0; i < 50; i++ {
		ahead := "1"
		if i > 0 {
			ahead = fmt.Sprintf("s%d!A2+1", i-1)
		}
		back := ""
		if i < 49 {
			back = fmt.Sprintf("=s%d!A2", i+1)
		}
		fmt.Fprintf(&b, "<!-- sheet: s%d -->\n| v | w |\n|---|---|\n| =%s | %s |\n\n", i, ahead, back)
	}
	w := ParseDocument(strings.Split(b.String(), "\n"))
	if got := w.Sheet(49).Display(at(t, "A2")); got != "50" {
		t.Errorf("s49!A2 = %q, want 50", got)
	}
	if got := w.Sheet(0).Display(at(t, "B2")); got != "2" {
		t.Errorf("s0!B2 = %q, want 2", got)
	}
	if _, err := w.SetCell(0, at(t, "A2"), "=10"); err != nil {
		t.Fatal(err)
	}
	if got := w.Sheet(49).Display(at(t, "A2")); got != "59" {
		t.Errorf("after an edit s49!A2 = %q, want 59", got)
	}

	b.Reset()
	for i := 0; i < 50; i++ {
		fmt.Fprintf(&b, "<!-- sheet: r%d -->\n| v |\n|---|\n| =r%d!A2+1 |\n\n", i, (i+1)%50)
	}
	ring := ParseDocument(strings.Split(b.String(), "\n"))
	for i := 0; i < 50; i++ {
		if got := ring.Sheet(i).Display(at(t, "A2")); got != "#CYCLE!" {
			t.Fatalf("r%d!A2 in a ring of references = %q, want #CYCLE!", i, got)
		}
	}
}

func TestATableTwoHundredColumnsWide(t *testing.T) {
	head, rule, row := make([]string, 200), make([]string, 200), make([]string, 200)
	for i := range head {
		head[i], rule[i], row[i] = ColumnName(i), "---", fmt.Sprint(i)
	}
	row[199] = "=SUM(A2:GP2)"
	lines := []string{"| " + strings.Join(head, " | ") + " |", "| " + strings.Join(rule, " | ") + " |", "| " + strings.Join(row, " | ") + " |"}
	s, err := ParseTable(lines)
	if err != nil {
		t.Fatal(err)
	}
	if s.Columns() != 200 || ColumnName(199) != "GR" {
		t.Fatalf("columns = %d, last = %s", s.Columns(), ColumnName(199))
	}
	if got := s.Display(at(t, "GR2")); got != "19503" {
		t.Errorf("GR2 = %q, want 19503", got)
	}
	if _, err := s.SetCell(at(t, "GR2"), "=SUM(2:2)"); err != nil {
		t.Fatal(err)
	}
	if got := s.Display(at(t, "GR2")); got != "#CYCLE!" {
		t.Errorf("a row sum that includes itself = %q", got)
	}
}
