package sheet

import (
	"strings"
	"testing"
)

func TestADocumentCanUseDecimalCommas(t *testing.T) {
	table := "| Item | Amount |\n| --- | --: |\n| Rent | 1.234,50 |\n| Food | 0,25 |\n| Tax | 12,5% |\n| Fee | 3,10 € |\n| Day | 2024-02-29 |\n| Sum | =SUM(B2:B3) |\n| Half | =B2/2 |\n| Big | =B2*1000 |\n| Fees | =B5*2 |\n| Next | =B6+1 |\n| Note | v1.2 |"
	for _, c := range []struct {
		front string
		comma bool
	}{
		{"---\nnumber_locale: de\n---\n", true},
		{"---\nnumber_locale: \"de-AT\"\n---\n", true},
		{"---\ndecimal: \",\"\n---\n", true},
		{"---\nnumber_locale: en\n---\n", false},
		{"---\nnumber_locale: de\ndecimal: \".\"\n---\n", false},
		{"", false},
		{"Text\n---\nnumber_locale: de\n---\n", false},
	} {
		lines := strings.Split(c.front+"\n"+table, "\n")
		if got := DocumentDecimalComma(lines); got != c.comma {
			t.Fatalf("front matter %q: decimal comma %v, want %v", c.front, got, c.comma)
		}
		if !c.comma {
			continue
		}
		s := ParseDocument(lines).Sheet(0)
		want := map[string]string{"B7": "1.234,75", "B8": "617,25", "B9": "1.234.500,00", "B10": "6,20 €", "B11": "2024-03-01"}
		for name, value := range want {
			ref, _ := ParseRef(name)
			if got := s.Display(ref); got != value {
				t.Errorf("%s = %q, want %q", name, got, value)
			}
		}
		if v := s.Value(Ref{Col: 1, Row: 3}); v.Num != 0.125 {
			t.Errorf("12,5%% reads as %v", v.Num)
		}
		if v := s.Value(Ref{Col: 1, Row: 11}); v.Kind != KindString {
			t.Errorf("v1.2 stays text, got %+v", v)
		}
	}
	plain := ParseDocument(strings.Split(table, "\n")).Sheet(0)
	if got := plain.Display(Ref{Col: 1, Row: 6}); got != "0" {
		t.Fatalf("without a locale 1.234,50 is text and SUM shows %q", got)
	}
}

func TestDecimalCommaFormulasReadCommaNumbersWithoutBreakingCommaSeparators(t *testing.T) {
	for formula, want := range map[string]string{
		"=B2*1,19":            "119",
		"=ROUND(1,5;0)":       "2",
		"=ROUND(B2*1,19;1)":   "119",
		"=SUM(1,5;2)":         "3,5",
		"=SUM(1,5)":           "6",
		"=IF(B2>0,1,2)":       "1",
		"=ROUND(B2/3,2)":      "33,33",
		"=1.5+1":              "2,5",
		"=SUM(B2,B2;1,25)":    "201,25",
		"=IF(B2>0,1,\"a;b\")": "1",
	} {
		s := New(2, 3, WithDecimalComma(true))
		s.SetCell(Ref{Col: 1, Row: 1}, "100")
		s.SetCell(Ref{Col: 1, Row: 2}, formula)
		if got := s.Display(Ref{Col: 1, Row: 2}); got != want {
			t.Errorf("%s = %q, want %q", formula, got, want)
		}
	}
	s := New(2, 3)
	s.SetCell(Ref{Col: 1, Row: 2}, "=SUM(1,5)")
	if got := s.Display(Ref{Col: 1, Row: 2}); got != "6" {
		t.Errorf("without a decimal comma =SUM(1,5) = %q", got)
	}
}

func TestTotalsKeepTheGroupingAndDecimalsOfTheirInputs(t *testing.T) {
	for _, c := range []struct {
		cells   []string
		formula string
		want    string
	}{
		{[]string{"1,234.50", "99.9"}, "=SUM(B2:B3)", "1,334.40"},
		{[]string{"1,200", "300"}, "=SUM(B2:B3)", "1,500"},
		{[]string{"1,200", "300"}, "=B2*2", "2,400"},
		{[]string{"1,200", "300"}, "=-B2", "-1,200"},
		{[]string{"1,200", "$3.50"}, "=SUM(B2:B3)", "$1,203.50"},
		{[]string{"1200", "300"}, "=SUM(B2:B3)", "1500"},
		{[]string{"1,200", "300"}, "=AVERAGE(B2:B3)", "750"},
	} {
		s := New(2, 4)
		s.SetCell(Ref{Col: 1, Row: 1}, c.cells[0])
		s.SetCell(Ref{Col: 1, Row: 2}, c.cells[1])
		s.SetCell(Ref{Col: 1, Row: 3}, c.formula)
		if got := s.Display(Ref{Col: 1, Row: 3}); got != c.want {
			t.Errorf("%v %s = %q, want %q", c.cells, c.formula, got, c.want)
		}
	}
}
