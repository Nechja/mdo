package sheet

import "testing"

func TestEverydayFunctionsFollowSpreadsheetRules(t *testing.T) {
	cases := map[string]string{
		"=LN(EXP(2))": "2", "=LN(0)": "#NUM!", "=LN(-1)": "#NUM!",
		"=LOG(1000)": "3", "=LOG(8,2)": "3", "=LOG(8,1)": "#DIV/0!", "=LOG(8,0)": "#NUM!", "=LOG10(0.01)": "-2",
		"=EXP(1000)": "#NUM!", "=EXP(0)": "1",

		"=DAYS(DATE(2024,3,1),DATE(2024,2,1))": "29", `=DAYS("2024-03-01","2024-02-01")`: "29",
		"=DAYS(DATE(2024,2,1),DATE(2024,3,1))": "-29",

		"=EDATE(DATE(2024,1,31),1)":     "2024-02-29",
		"=EDATE(DATE(2023,1,31),1)":     "2023-02-28",
		"=EDATE(DATE(2024,3,31),-1)":    "2024-02-29",
		"=EDATE(DATE(2024,5,15),-17)":   "2022-12-15",
		"=EOMONTH(DATE(2024,3,15),0)":   "2024-03-31",
		"=EOMONTH(DATE(2024,3,15),-1)":  "2024-02-29",
		"=EOMONTH(DATE(2024,1,10),-13)": "2022-12-31",
		"=EOMONTH(DATE(2024,1,10),1.9)": "2024-02-29",

		"=WEEKDAY(DATE(2024,6,2))":    "1",
		"=WEEKDAY(DATE(2024,6,2),2)":  "7",
		"=WEEKDAY(DATE(2024,6,2),3)":  "6",
		"=WEEKDAY(DATE(2024,6,3),3)":  "0",
		"=WEEKDAY(DATE(2024,6,5),11)": "3",
		"=WEEKDAY(DATE(2024,6,5),13)": "1",
		"=WEEKDAY(DATE(2024,6,5),17)": "4",
		"=WEEKDAY(DATE(2024,6,5),4)":  "#NUM!",

		"=WEEKNUM(DATE(2024,1,1))":      "1",
		"=WEEKNUM(DATE(2024,1,7))":      "2",
		"=WEEKNUM(DATE(2024,1,7),2)":    "1",
		"=WEEKNUM(DATE(2024,12,31))":    "53",
		"=WEEKNUM(DATE(2021,1,1),21)":   "53",
		"=WEEKNUM(DATE(2024,12,30),21)": "1",
		"=WEEKNUM(DATE(2024,1,1),5)":    "#NUM!",

		`=DATEDIF(DATE(2000,2,29),DATE(2024,2,28),"Y")`: "23",
		`=DATEDIF(DATE(2000,2,29),DATE(2024,2,29),"Y")`: "24",
		`=DATEDIF(DATE(2024,1,31),DATE(2024,2,29),"M")`: "0",
		`=DATEDIF(DATE(2024,1,31),DATE(2024,3,31),"M")`: "2",
		`=DATEDIF(DATE(2024,1,1),DATE(2024,12,31),"D")`: "365",
		`=DATEDIF(DATE(2020,5,10),DATE(2024,2,9),"YM")`: "8",
		`=DATEDIF(DATE(2020,5,10),DATE(2024,2,9),"MD")`: "30",
		`=DATEDIF(DATE(2015,1,31),DATE(2015,3,1),"MD")`: "-2",
		`=DATEDIF(DATE(2020,5,10),DATE(2024,2,9),"YD")`: "275",
		`=DATEDIF(DATE(2020,5,10),DATE(2024,6,9),"yd")`: "30",
		`=DATEDIF(DATE(2024,2,1),DATE(2024,1,1),"D")`:   "#NUM!",
		`=DATEDIF(DATE(2024,1,1),DATE(2024,2,1),"W")`:   "#NUM!",

		"=NETWORKDAYS(DATE(2024,1,1),DATE(2024,1,31))":       "23",
		"=NETWORKDAYS(DATE(2024,1,31),DATE(2024,1,1))":       "-23",
		"=NETWORKDAYS(DATE(2024,1,6),DATE(2024,1,7))":        "0",
		"=NETWORKDAYS(DATE(2024,1,1),DATE(2024,1,31),A1:A3)": "21",

		`=TEXTJOIN(", ",TRUE,"a","","b")`:   "a, b",
		`=TEXTJOIN("-",FALSE,"a","","b")`:   "a--b",
		`=IFS(1>2,"no",2>1,"yes")`:          "yes",
		`=IFS(1>2,"no")`:                    "#N/A",
		`=IFS(TRUE,"a",TRUE)`:               "#VALUE!",
		`=SWITCH("b","A",1,"B",2)`:          "2",
		`=SWITCH(3,1,"one",2,"two","many")`: "many",
		`=SWITCH(3,1,"one",2,"two")`:        "#N/A",
		`=SWITCH(1/0,1,"one")`:              "#DIV/0!",
	}
	for formula, want := range cases {
		if got := shown(formula, "2024-01-01", "2024-01-02", "2024-01-06"); got != want {
			t.Errorf("%s = %q, want %q", formula, got, want)
		}
	}
}

func TestCountBlankCountsEmptyCellsAndEmptyTexts(t *testing.T) {
	s := FromRows([][]string{{"", `=""`, "0", "x", "=COUNTBLANK(A1:D1)"}}, WithClock(fixedClock))
	if got := s.Display(Ref{Col: 4}); got != "2" {
		t.Fatalf("COUNTBLANK = %q, want 2", got)
	}
}
