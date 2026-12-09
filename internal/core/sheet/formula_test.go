package sheet

import (
	"strings"
	"testing"
)

func TestOperatorPrecedenceAndAssociativity(t *testing.T) {
	runExpectations(t, []expectation{
		{"=1+2*3", nil, "7"},
		{"=(1+2)*3", nil, "9"},
		{"=10-4-3", nil, "3"},
		{"=100/10/5", nil, "2"},
		{"=2^3^2", nil, "512"},
		{"=2^-1", nil, "0.5"},
		{"=2*3^2", nil, "18"},
		{"=2*3%", nil, "0.06"},
		{"=50%*200", nil, "100"},
		{"=-3%", nil, "-0.03"},
		{"=--2", nil, "2"},
		{"=2+-3", nil, "-1"},
		{"=1+2&3+4", nil, "37"},
		{"=1&2=12", nil, "FALSE"},
		{`=1&2="12"`, nil, "TRUE"},
		{"=1+1=2", nil, "TRUE"},
		{"=2>1=TRUE", nil, "TRUE"},
		{"=1+2>2", nil, "TRUE"},
		{"=3<=2", nil, "FALSE"},
		{"=3<>2", nil, "TRUE"},
		{"=3>=3", nil, "TRUE"},
		{"= ( 1 + 2 ) * 3 ", nil, "9"},
	})
}

func TestUnaryMinusBindsLooserThanPowerSoMinusTwoSquaredIsMinusFour(t *testing.T) {
	runExpectations(t, []expectation{
		{"=-2^2", nil, "-4"},
		{"=(-2)^2", nil, "4"},
		{"=0-2^2", nil, "-4"},
		{"=2^-2^2", nil, "0.06"},
	})
}

func TestCoercion(t *testing.T) {
	runExpectations(t, []expectation{
		{"=A2+5", []string{"", ""}, "5"},
		{"=A2*5", []string{"", ""}, "0"},
		{`="3"+1`, nil, "4"},
		{`="abc"+1`, nil, "#VALUE!"},
		{"=TRUE+1", nil, "2"},
		{"=A1+A2", []string{"x", "3"}, "#VALUE!"},
		{"=SUM(A1:A4)", []string{"x", "3", "true", ""}, "3"},
		{`=SUM("3",1)`, nil, "4"},
		{`=SUM("x",1)`, nil, "#VALUE!"},
		{"=SUM(TRUE,1)", nil, "2"},
		{"=A2=0", []string{"", ""}, "TRUE"},
		{`=A2=""`, []string{"", ""}, "TRUE"},
		{`=A2&"x"`, []string{"", ""}, "x"},
		{`="a"="A"`, nil, "TRUE"},
		{`="a"<"b"`, nil, "TRUE"},
		{`=1<"a"`, nil, "TRUE"},
		{`="z"<TRUE`, nil, "TRUE"},
		{`=1="1"`, nil, "FALSE"},
		{"=A1*2", []string{"**12**"}, "24"},
		{"=A1*2", []string{"_~~1.5~~_"}, "3"},
		{"=A1*2", []string{"`12`"}, "#VALUE!"},
		{"=A1+1", []string{"$5.00"}, "$6.00"},
		{"=A1+1", []string{"€5"}, "€6.00"},
		{"=A1*100", []string{"12%"}, "12"},
		{"=A1+0", []string{"1,234.50"}, "1,234.50"},
		{"=A1+0", []string{"1e3"}, "1000"},
		{"=A1+1", []string{"2026-12-01"}, "2026-12-02"},
		{"=A1-A2", []string{"2026-12-01", "2026-11-01"}, "30"},
		{"=A1&\"!\"", []string{"2026-12-01"}, "2026-12-01!"},
		{"=A2", []string{"", ""}, "0"},
		{"=A1:A2+1", []string{"1", "2"}, "#VALUE!"},
		{"=A1:A1+1", []string{"1", "2"}, "2"},
		{"=0.1+0.2=0.3", nil, "TRUE"},
		{`="a"&TRUE&1.5`, nil, "aTRUE1.5"},
	})
}

func TestAggregateFunctions(t *testing.T) {
	runExpectations(t, []expectation{
		{"=SUM(1,2,3)", nil, "6"},
		{"=sum(a1:a3)", []string{"1", "2", "3"}, "6"},
		{"=SUM(1;2;3)", nil, "6"},
		{"=SUM(A:A)", []string{"1", "2", "3"}, "6"},
		{"=SUM(2:3)", []string{"1", "2", "3"}, "5"},
		{"=SUM(A1:A2,A3,10)", []string{"1", "2", "3"}, "16"},
		{"=AVERAGE(A1:A3)", []string{"1", "2", "x"}, "1.5"},
		{"=AVG(A1:A3)", []string{"1", "2", "x"}, "1.5"},
		{"=AVERAGE(A1:A2)", []string{"x", "y"}, "#DIV/0!"},
		{"=MIN(A1:A3)", []string{"4", "-2", "9"}, "-2"},
		{"=MAX(A1:A3,100)", []string{"4", "-2", "9"}, "100"},
		{"=MAX(A1:A2)", []string{"2026-01-05", "2026-03-01"}, "2026-03-01"},
		{"=MIN(A1:A2)", []string{"x", ""}, "0"},
		{"=COUNT(A1:A5)", []string{"1", "x", "", "true", "=1/0"}, "1"},
		{"=COUNTA(A1:A5)", []string{"1", "x", "", "true", "=1/0"}, "4"},
		{"=PRODUCT(2,3,4)", nil, "24"},
		{"=PRODUCT(A1:A3)", []string{"2", "x", "5"}, "10"},
		{"=MEDIAN(5,1,3)", nil, "3"},
		{"=MEDIAN(1,2,3,4)", nil, "2.5"},
		{"=MEDIAN(A1:A2)", []string{"x", ""}, "#NUM!"},
		{"=STDEV(2,4,4,4,5,5,7,9)", nil, "2.14"},
		{"=STDEV(1)", nil, "#DIV/0!"},
	})
}

func TestConditionalAggregates(t *testing.T) {
	numbers := []string{"1", "2", "3", "4", "x"}
	fruit := []string{"apple", "Avocado", "banana", "", "a?c"}
	runExpectations(t, []expectation{
		{`=COUNTIF(A1:A5,">2")`, numbers, "2"},
		{`=COUNTIF(A1:A5,">=2")`, numbers, "3"},
		{`=COUNTIF(A1:A5,"<>2")`, numbers, "4"},
		{`=COUNTIF(A1:A5,3)`, numbers, "1"},
		{`=COUNTIF(A1:A5,"=3")`, numbers, "1"},
		{`=COUNTIF(A1:A5,"x")`, numbers, "1"},
		{`=COUNTIF(A1:A5,"a*")`, fruit, "3"},
		{`=COUNTIF(A1:A5,"APPLE")`, fruit, "1"},
		{`=COUNTIF(A1:A5,"?????")`, fruit, "1"},
		{`=COUNTIF(A1:A5,"a~?c")`, fruit, "1"},
		{`=COUNTIF(A1:A5,"*an*")`, fruit, "1"},
		{`=COUNTIF(A1:A5,"")`, fruit, "1"},
		{`=COUNTIF(A1:A5,"<>")`, fruit, "4"},
		{`=SUMIF(A1:A5,">1")`, numbers, "9"},
		{`=SUMIF(A1:A5,"<=2")`, numbers, "3"},
	})
	s := FromRows([][]string{
		{"fruit", "10", ""},
		{"veg", "20", ""},
		{"Fruit", "30", ""},
		{"fruit", "n/a", ""},
	})
	s.SetCell(Ref{Col: 2, Row: 0}, `=SUMIF(A1:A4,"fruit",B1:B4)`)
	if got := s.Display(Ref{Col: 2, Row: 0}); got != "40" {
		t.Errorf("SUMIF with sum range: got %q", got)
	}
}

func TestRoundingAndMathFunctions(t *testing.T) {
	runExpectations(t, []expectation{
		{"=ROUND(2.5)", nil, "3"},
		{"=ROUND(-2.5)", nil, "-3"},
		{"=ROUND(1.005,2)", nil, "1.01"},
		{"=ROUND(2.345,2)", nil, "2.35"},
		{"=ROUND(1234.567,-2)", nil, "1200"},
		{"=ROUND(1/3,4)", nil, "0.3333"},
		{"=ROUNDUP(1.21,1)", nil, "1.3"},
		{"=ROUNDUP(-1.21,1)", nil, "-1.3"},
		{"=ROUNDUP(1.2,1)", nil, "1.2"},
		{"=ROUNDDOWN(1.29,1)", nil, "1.2"},
		{"=ROUNDDOWN(-1.29,1)", nil, "-1.2"},
		{"=FLOOR(7.8)", nil, "7"},
		{"=FLOOR(-7.8)", nil, "-8"},
		{"=FLOOR(7,5)", nil, "5"},
		{"=FLOOR(0.35,0.1)", nil, "0.3"},
		{"=FLOOR(7,0)", nil, "#DIV/0!"},
		{"=CEILING(7.2)", nil, "8"},
		{"=CEILING(7,5)", nil, "10"},
		{"=CEILING(0.31,0.1)", nil, "0.4"},
		{"=INT(-1.5)", nil, "-2"},
		{"=INT(1.9)", nil, "1"},
		{"=ABS(-3)", nil, "3"},
		{"=SQRT(16)", nil, "4"},
		{"=SQRT(-1)", nil, "#NUM!"},
		{"=POWER(2,10)", nil, "1024"},
		{"=POWER(0,-1)", nil, "#DIV/0!"},
		{"=0^-1", nil, "#DIV/0!"},
		{"=(-8)^0.5", nil, "#NUM!"},
		{"=MOD(10,3)", nil, "1"},
		{"=MOD(-1,3)", nil, "2"},
		{"=MOD(1,-3)", nil, "-2"},
		{"=MOD(5,0)", nil, "#DIV/0!"},
		{`=ABS("x")`, nil, "#VALUE!"},
	})
}

func TestLogicalFunctions(t *testing.T) {
	runExpectations(t, []expectation{
		{`=IF(1>0,"y","n")`, nil, "y"},
		{`=IF(A2,"y","n")`, []string{"", ""}, "n"},
		{`=IF(0,"y")`, nil, "FALSE"},
		{`=IF("maybe",1,2)`, nil, "#VALUE!"},
		{"=IF(1/0,1,2)", nil, "#DIV/0!"},
		{"=IF(TRUE,1,1/0)", nil, "1"},
		{"=IF(FALSE,1/0,2)", nil, "2"},
		{"=IF(TRUE,,5)", nil, "0"},
		{`=IFERROR(1/0,"oops")`, nil, "oops"},
		{`=IFERROR(5,"oops")`, nil, "5"},
		{`=IFERROR(nosuch(1),"oops")`, nil, "oops"},
		{`=IFERROR(1/0,1/0)`, nil, "#DIV/0!"},
		{"=AND(TRUE,1)", nil, "TRUE"},
		{"=AND(TRUE,FALSE)", nil, "FALSE"},
		{"=AND(A1:A3)", []string{"true", "text", "1"}, "TRUE"},
		{"=AND(A1:A2)", []string{"text", ""}, "#VALUE!"},
		{"=OR(FALSE,0)", nil, "FALSE"},
		{"=OR(FALSE,1)", nil, "TRUE"},
		{"=OR(FALSE,1/0)", nil, "#DIV/0!"},
		{"=NOT(TRUE)", nil, "FALSE"},
		{"=NOT(0)", nil, "TRUE"},
	})
}

func TestTextFunctions(t *testing.T) {
	runExpectations(t, []expectation{
		{`=CONCAT("a",1,TRUE)`, nil, "a1TRUE"},
		{`=CONCAT(A1:A3,"!")`, []string{"x", "", "2"}, "x2!"},
		{`=LEN("héllo")`, nil, "5"},
		{`=LEN(12345)`, nil, "5"},
		{`=UPPER("àb")`, nil, "ÀB"},
		{`=LOWER("ÀB")`, nil, "àb"},
		{`=TRIM("  a   b ")`, nil, "a b"},
		{`=LEFT("hello",2)`, nil, "he"},
		{`=LEFT("hello")`, nil, "h"},
		{`=LEFT("日本語",2)`, nil, "日本"},
		{`=LEFT("x",-1)`, nil, "#VALUE!"},
		{`=RIGHT("hello",3)`, nil, "llo"},
		{`=RIGHT("hi",10)`, nil, "hi"},
		{`=MID("hello",2,3)`, nil, "ell"},
		{`=MID("hello",10,2)`, nil, ""},
		{`=MID("hello",4,99)`, nil, "lo"},
		{`=MID("hello",0,2)`, nil, "#VALUE!"},
		{`=TEXT(1234.5,"0.00")`, nil, "1234.50"},
		{`=TEXT(1234.567,"#,##0")`, nil, "1,235"},
		{`=TEXT(1234567.891,"#,##0.00")`, nil, "1,234,567.89"},
		{`=TEXT(-1234.5,"#,##0.00")`, nil, "-1,234.50"},
		{`=TEXT(0.256,"0%")`, nil, "26%"},
		{`=TEXT(0.256,"0.0%")`, nil, "25.6%"},
		{`=TEXT(5,"000")`, nil, "005"},
		{`=TEXT(0.5,"#.00")`, nil, ".50"},
		{`=TEXT(1.5,"0.0#")`, nil, "1.5"},
		{`=TEXT(1234.5,"$#,##0.00")`, nil, "$1,234.50"},
		{`=TEXT(2.675,"0.00")`, nil, "2.68"},
		{`=TEXT(DATE(2026,12,1),"yyyy-mm-dd")`, nil, "2026-12-01"},
		{`=TEXT(DATE(2026,12,1),"d mmm yyyy")`, nil, "1 Dec 2026"},
		{`=TEXT(DATE(2026,12,1),"dddd")`, nil, "Tuesday"},
		{`=TEXT(NOW(),"hh:mm")`, nil, "15:30"},
		{`=TEXT("abc","0.00")`, nil, "abc"},
		{`=VALUE("12%")`, nil, "0.12"},
		{`=VALUE("1,234.5")`, nil, "1234.5"},
		{`=VALUE("abc")`, nil, "#VALUE!"},
		{`=LEN(1/0)`, nil, "#DIV/0!"},
	})
}

func TestDateFunctions(t *testing.T) {
	runExpectations(t, []expectation{
		{"=TODAY()", nil, "2026-12-01"},
		{"=NOW()", nil, "2026-12-01 15:30"},
		{"=TODAY()+30", nil, "2026-12-31"},
		{"=DATE(2026,12,1)", nil, "2026-12-01"},
		{"=DATE(2026,13,1)", nil, "2027-01-01"},
		{"=DATE(2026,3,0)", nil, "2026-02-28"},
		{"=DATE(2024,2,29)+1", nil, "2024-03-01"},
		{"=DATE(2026,12,1)-DATE(2026,11,1)", nil, "30"},
		{"=YEAR(A1)", []string{"2026-12-25"}, "2026"},
		{"=MONTH(A1)", []string{"2026-12-25"}, "12"},
		{"=DAY(A1)", []string{"2026-12-25"}, "25"},
		{`=DAY("2026-12-25")`, nil, "25"},
		{`=YEAR("soon")`, nil, "#VALUE!"},
		{"=DATE(1900,1,1)+0", nil, "1900-01-01"},
		{"=DATE(2026,12,1)*1", nil, "46357"},
	})
	withoutClock := FromRows([][]string{{"=TODAY()", "=NOW()"}})
	for col := 0; col < 2; col++ {
		if got := withoutClock.Display(Ref{Col: col}); got != "#N/A" {
			t.Errorf("without a clock: got %q", got)
		}
	}
}

func TestLookupFunctions(t *testing.T) {
	s := FromRows([][]string{
		{"Item", "Qty", "Price", ""},
		{"Apples", "3", "1.20", ""},
		{"Pears", "5", "0.80", ""},
		{"Plums", "", "2", ""},
	})
	cases := []struct{ formula, want string }{
		{`=VLOOKUP("Pears",A2:C4,3)`, "0.8"},
		{`=VLOOKUP("pears",A2:C4,2,FALSE)`, "5"},
		{`=VLOOKUP("Kiwi",A2:C4,2)`, "#N/A"},
		{`=VLOOKUP("Pears",A2:C4,4)`, "#REF!"},
		{`=VLOOKUP("Pears",A2:C4,0)`, "#VALUE!"},
		{`=VLOOKUP(3,B2:C4,2)`, "1.2"},
		{`=INDEX(A1:C4,3,1)`, "Pears"},
		{`=INDEX(A1:A4,2)`, "Apples"},
		{`=INDEX(A1:C1,2)`, "Qty"},
		{`=INDEX(A1:C4,5,1)`, "#REF!"},
		{`=INDEX(A1:C4,0,1)`, "#VALUE!"},
		{`=MATCH("Pears",A1:A4,0)`, "3"},
		{`=MATCH("PLUMS",A1:A4)`, "4"},
		{`=MATCH("Kiwi",A1:A4,0)`, "#N/A"},
		{`=MATCH(5,B1:B4,0)`, "3"},
		{`=MATCH("Price",A1:C1,0)`, "3"},
		{`=MATCH(4,B2:B3,1)`, "1"},
		{`=INDEX(C1:C4,MATCH("Plums",A1:A4,0))`, "2"},
		{`=IFERROR(VLOOKUP("Kiwi",A2:C4,2),"none")`, "none"},
	}
	for _, c := range cases {
		s.SetCell(Ref{Col: 3, Row: 0}, c.formula)
		if got := s.Display(Ref{Col: 3, Row: 0}); got != c.want {
			t.Errorf("%s: got %q, want %q", c.formula, got, c.want)
		}
	}
}

func TestErrorsPropagateAsValues(t *testing.T) {
	runExpectations(t, []expectation{
		{"=1/0", nil, "#DIV/0!"},
		{"=A1+1", []string{"=1/0"}, "#DIV/0!"},
		{"=SUM(A1:A3)", []string{"1", "=1/0", "3"}, "#DIV/0!"},
		{"=-A1", []string{"=nope()"}, "#NAME?"},
		{"=A1&\"x\"", []string{"=SQRT(-1)"}, "#NUM!"},
		{"=A1=1", []string{"=1/0"}, "#DIV/0!"},
		{"=Z99", nil, "#REF!"},
		{"=SUM(Z1:Z9)", nil, "#REF!"},
		{"=SUM(A1:A99)", []string{"1", "2"}, "3"},
		{"=#REF!+1", nil, "#REF!"},
		{"=#ref!+1", nil, "#REF!"},
		{"=nosuch(1)", nil, "#NAME?"},
		{"=nosuch", nil, "#NAME?"},
		{"=SUM()", nil, "#VALUE!"},
		{"=ABS(1,2)", nil, "#VALUE!"},
		{"=1/0+nosuch()", nil, "#DIV/0!"},
		{"=nosuch()+1/0", nil, "#NAME?"},
		{"=COUNT(A1:A2)", []string{"=1/0", "2"}, "1"},
		{"=1e308*10", nil, "#NUM!"},
	})
}

func TestSyntaxErrorsCarryMessageAndPosition(t *testing.T) {
	cases := []struct {
		text string
		pos  int
	}{
		{"=1+", 3},
		{"=1+*2", 3},
		{"=(1+2", 5},
		{"=1 2", 3},
		{`="abc`, 1},
		{"=SUM(1,2", 8},
		{"=A1:", 4},
		{"=A1:B", 4},
		{"=1 @ 2", 3},
		{"=", 1},
		{"=)", 1},
		{"**=1+**", 5},
		{"=budget!", 8},
		{`="a\|b"+`, 8},
		{`="\|\|"&"\|"+*2`, 13},
		{`**="\|"+**`, 8},
	}
	for _, c := range cases {
		s := FromRows([][]string{{c.text}})
		if got := s.Display(Ref{}); got != "#ERR!" {
			t.Errorf("%q: displayed %q", c.text, got)
		}
		failure, ok := s.FormulaError(Ref{})
		if !ok || failure.Message == "" {
			t.Errorf("%q: no syntax error reported", c.text)
			continue
		}
		if failure.Pos != c.pos {
			t.Errorf("%q: position %d (%s), want %d", c.text, failure.Pos, failure.Message, c.pos)
		}
	}
	valid := FromRows([][]string{{"=1+1"}})
	if _, ok := valid.FormulaError(Ref{}); ok {
		t.Error("valid formula reported a syntax error")
	}
}

func TestDeeplyNestedFormulaIsRejectedNotOverflowed(t *testing.T) {
	s := FromRows([][]string{{"=" + strings.Repeat("(", 100000)}})
	if got := s.Display(Ref{}); got != "#ERR!" {
		t.Errorf("got %q", got)
	}
	s = FromRows([][]string{{"=" + strings.Repeat("-", 100000) + "1"}})
	if got := s.Display(Ref{}); got != "#ERR!" {
		t.Errorf("got %q", got)
	}
}

func TestAbsoluteAndMixedReferencesEvaluateLikeRelativeOnes(t *testing.T) {
	runExpectations(t, []expectation{
		{"=$A$1+$A2+A$3", []string{"1", "2", "3"}, "6"},
		{"=SUM($A$1:A$3)", []string{"1", "2", "3"}, "6"},
		{"=SUM($A:$A)", []string{"1", "2", "3"}, "6"},
		{"=SUM($1:$2)", []string{"1", "2", "3"}, "#CYCLE!"},
		{"=SUM(A3:A1)", []string{"1", "2", "3"}, "6"},
	})
}

func TestEmphasisedAndCodeFormulas(t *testing.T) {
	s := FromRows([][]string{{"2", "**=A1*3**", "`=A1*3`", "=B1+1"}})
	if got := s.Display(Ref{Col: 1}); got != "6" {
		t.Errorf("bold formula: %q", got)
	}
	if s.IsFormula(Ref{Col: 2}) || s.Display(Ref{Col: 2}) != "`=A1*3`" {
		t.Errorf("code span must stay literal, got %q", s.Display(Ref{Col: 2}))
	}
	if got := s.Display(Ref{Col: 3}); got != "7" {
		t.Errorf("dependent of bold formula: %q", got)
	}
}

func TestPluginFunctionsViaRegistry(t *testing.T) {
	registry := NewRegistry()
	registry.Register("double", 1, 1, func(_ Environment, args []Argument) Value {
		number, ok := args[0].Scalar().ToNumber()
		if !ok {
			return Failure(ErrorValue)
		}
		return Number(number * 2)
	})
	s := FromRows([][]string{{"21", "=DOUBLE(A1)", "=Double(1,2)", `=double("x")`}}, WithFunctions(registry))
	for col, want := range map[int]string{1: "42", 2: "#VALUE!", 3: "#VALUE!"} {
		if got := s.Display(Ref{Col: col}); got != want {
			t.Errorf("column %d: got %q, want %q", col, got, want)
		}
	}
	plain := FromRows([][]string{{"=DOUBLE(1)"}})
	if got := plain.Display(Ref{}); got != "#NAME?" {
		t.Errorf("registry leaked into other sheets: %q", got)
	}
}

func TestFormulaContainingPipeSurvivesTheTable(t *testing.T) {
	s := FromRows([][]string{{"x", ""}})
	s.SetCell(Ref{Col: 1}, `="a|b"&A1`)
	if got := s.Display(Ref{Col: 1}); got != "a|bx" {
		t.Errorf("got %q", got)
	}
	again, err := ParseTable(s.Lines())
	if err != nil || again.Columns() != 2 || again.Display(Ref{Col: 1}) != "a|bx" {
		t.Errorf("after round trip: %v %q", err, again.Lines())
	}
}

func TestMoneyKeepsItsCurrencyThroughTotalsAndArithmetic(t *testing.T) {
	budget := []string{"$12.50", "$1,200", "$4.99"}
	runExpectations(t, []expectation{
		{"=SUM(A1:A3)", budget, "$1,217.49"},
		{"=AVERAGE(A1:A2)", budget, "$606.25"},
		{"=MAX(A1:A3)", budget, "$1,200.00"},
		{"=MIN(A1:A3)", budget, "$4.99"},
		{"=SUM(A1:A3)", []string{"$10", "$5", "2"}, "$17.00"},
		{"=SUM(A1:A2)", []string{"$10", "€5"}, "15"},
		{"=SUM(A1:A2)", []string{"¥1200", "¥30"}, "¥1,230"},
		{"=SUM(A1:A2)", []string{"10 €", "5.50 €"}, "15.50 €"},
		{"=A1-A2", []string{"$10.00", "$12.50"}, "-$2.50"},
		{"=-A1", []string{"£3.20"}, "-£3.20"},
		{"=A1*2", []string{"$3.10"}, "$6.20"},
		{"=A1/A2", []string{"$30", "$10"}, "3"},
		{"=A1/4", []string{"$30"}, "$7.50"},
		{"=A1*A2", []string{"$30", "$10"}, "300"},
		{"=A1*10%", []string{"$30"}, "$3.00"},
		{"=COUNT(A1:A3)", budget, "3"},
		{"=A1+1", []string{"2026-12-01"}, "2026-12-02"},
		{`=SUMIF(A1:A3,">10")`, budget, "$1,212.50"},
	})
}

func TestEverydayConditionalAndLookupFunctions(t *testing.T) {
	s := FromRows([][]string{
		{"Food", "$12.50", "Nov", ""},
		{"Fuel", "$30.00", "Nov", ""},
		{"food", "$7.50", "Dec", ""},
		{"Rent", "$1,200.00", "Nov", ""},
	})
	cases := map[string]string{
		`=SUMIFS(B1:B4,A1:A4,"food")`:             "$20.00",
		`=SUMIFS(B1:B4,A1:A4,"food",C1:C4,"Nov")`: "$12.50",
		`=SUMIFS(B1:B4,A1:A3,"food")`:             "#VALUE!",
		`=SUMIFS(B1:B4,A1:A4)`:                    "#VALUE!",
		`=COUNTIFS(C1:C4,"Nov")`:                  "3",
		`=COUNTIFS(C1:C4,"Nov",B1:B4,">20")`:      "2",
		`=AVERAGEIF(A1:A4,"food",B1:B4)`:          "$10.00",
		`=AVERAGEIF(A1:A4,"none",B1:B4)`:          "#DIV/0!",
		`=XLOOKUP("rent",A1:A4,B1:B4)`:            "$1,200.00",
		`=XLOOKUP("Tax",A1:A4,B1:B4)`:             "#N/A",
		`=XLOOKUP("Tax",A1:A4,B1:B4,"none")`:      "none",
		`=XLOOKUP("Fuel",A1:A4,C1:C4)`:            "Nov",
		`=XLOOKUP("Fuel",A1:B2,C1:C4)`:            "#VALUE!",
	}
	for formula, want := range cases {
		s.SetCell(Ref{Col: 3, Row: 0}, formula)
		if got := s.Display(Ref{Col: 3, Row: 0}); got != want {
			t.Errorf("%s = %q, want %q", formula, got, want)
		}
	}
}
