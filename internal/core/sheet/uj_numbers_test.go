package sheet

import (
	"strings"
	"testing"

	"mdoffice/internal/core/locale"
)

const thesisTable = `# Messungen

| Probe | Masse | Anteil |
|-------|------:|-------:|
| A     | 22,8  | 1.234,5 |
| B     | 17,25 | 0,5    |
| Summe | =SUM(B2:B3) | =C2*2 |`

func TestUJCommaLocalesReadDecimalCommasAndShowResultsTheirWay(t *testing.T) {
	lines := strings.Split(thesisTable, "\n")
	for _, c := range []struct {
		lang        string
		sum, double string
	}{
		{"de_DE.UTF-8", "40,05", "2.469,0"},
		{"fr_FR.UTF-8", "40,05", "2\u202f469,0"},
		{"es_ES.UTF-8", "40,05", "2.469,0"},
		{"pt_BR.UTF-8", "40,05", "2.469,0"},
	} {
		book := ParseDocument(lines, WithNumbers(DocumentNumbers(lines, locale.Parse(c.lang))))
		s := book.Sheet(0)
		if got := s.Display(Ref{Col: 1, Row: 3}); got != c.sum {
			t.Errorf("%s: sum shows %q, want %q", c.lang, got, c.sum)
		}
		if got := s.Display(Ref{Col: 2, Row: 3}); got != c.double {
			t.Errorf("%s: 1.234,5 × 2 shows %q, want %q", c.lang, got, c.double)
		}
		if got := s.Text(Ref{Col: 1, Row: 3}); got != "=SUM(B2:B3)" {
			t.Errorf("%s: the formula stays as written, got %q", c.lang, got)
		}
		if strings.Join(s.Lines(), "\n") != strings.Join(lines[2:], "\n") {
			t.Errorf("%s: reading the table never rewrites it:\n%s", c.lang, strings.Join(s.Lines(), "\n"))
		}
	}
}

func TestUJPeriodLocalesKeepDecimalCommasAsText(t *testing.T) {
	lines := strings.Split(thesisTable, "\n")
	for _, lang := range []string{"es_MX.UTF-8", "en_GB.UTF-8", "en_US.UTF-8", "C.UTF-8", "de_CH.UTF-8"} {
		style := DocumentNumbers(lines, locale.Parse(lang))
		if style.Comma {
			t.Errorf("%s reads numbers with a period", lang)
		}
		s := ParseDocument(lines, WithNumbers(style)).Sheet(0)
		if v := s.Value(Ref{Col: 1, Row: 1}); v.Kind != KindString {
			t.Errorf("%s: 22,8 stays text, got %+v", lang, v)
		}
	}
}

func TestUJACommaLocaleStillReadsATableWrittenWithPeriods(t *testing.T) {
	doc := "| Item | Kg |\n|------|---:|\n| Flour | 2.250 |\n| Sugar | 1.5 |\n| Total | =SUM(B2:B3) |"
	lines := strings.Split(doc, "\n")
	style := DocumentNumbers(lines, locale.Parse("de_DE.UTF-8"))
	if style.Comma {
		t.Fatalf("1.5 can only be a period decimal, so the table keeps periods")
	}
	if got := ParseDocument(lines, WithNumbers(style)).Sheet(0).Display(Ref{Col: 1, Row: 3}); got != "3.75" {
		t.Fatalf("2.250 + 1.5 = 3.75, got %q", got)
	}
}

func TestUJFrontMatterBeatsTheLocale(t *testing.T) {
	doc := "---\nnumber_locale: en\n---\n\n" + thesisTable
	lines := strings.Split(doc, "\n")
	if DocumentNumbers(lines, locale.Parse("de_DE")).Comma {
		t.Fatal("number_locale: en keeps periods under a German locale")
	}
	doc = "---\nnumber_locale: es-MX\n---\n\n" + thesisTable
	if DocumentNumbers(strings.Split(doc, "\n"), locale.Parse("fr_FR")).Comma {
		t.Fatal("es-MX writes decimals with a period")
	}
	doc = "---\nnumber_locale: fr\n---\n\n" + thesisTable
	if got := DocumentNumbers(strings.Split(doc, "\n"), locale.Parse("en_GB")); !got.Comma || got.Group != " " {
		t.Fatalf("number_locale: fr groups with a narrow space: %+v", got)
	}
}

func TestUJSpaceGroupedNumbersReadUnderSpaceGroupingLocales(t *testing.T) {
	doc := "| Poste | Montant |\n|---|---:|\n| Loyer | 1 234,50 € |\n| Café | 12,5 € |\n| Total | =SUM(B2:B3) |"
	lines := strings.Split(doc, "\n")
	s := ParseDocument(lines, WithNumbers(DocumentNumbers(lines, locale.Parse("fr_FR")))).Sheet(0)
	if v := s.Value(Ref{Col: 1, Row: 3}); v.Num != 1247 {
		t.Fatalf("1 234,50 € + 12,5 € = 1247, got %+v", v)
	}
}

func TestUJAFormulaFailingOnNumberLookingTextNamesTheCell(t *testing.T) {
	s := FromRows([][]string{{"Probe", "Masse", "Teil"}, {"A", "22,8", "=B2/2"}, {"B", "n/a", "=B3/2"}, {"C", "Q3 2027", "=B4/2"}})
	ref, text, ok := s.TextPosingAsNumber(Ref{Col: 2, Row: 1})
	if !ok || ref != (Ref{Col: 1, Row: 1}) || text != "22,8" {
		t.Fatalf("C2 fails because B2 holds the text 22,8: %v %q %v", ref, text, ok)
	}
	for _, row := range []int{2, 3} {
		if _, text, ok := s.TextPosingAsNumber(Ref{Col: 2, Row: row}); ok {
			t.Fatalf("%q is plain text, not a number in disguise", text)
		}
	}
	comma := FromRows([][]string{{"Probe", "Masse", "Teil"}, {"A", "22,8", "=B2/2"}}, WithDecimalComma(true))
	if _, _, ok := comma.TextPosingAsNumber(Ref{Col: 2, Row: 1}); ok {
		t.Fatal("with decimal commas 22,8 is a number")
	}
}

func TestUJANumberTypedIntoAMoneyColumnTakesTheColumnsFormat(t *testing.T) {
	for _, c := range []struct {
		name, a, b, typed, want string
		comma                   bool
	}{
		{"pesos", "$450.00", "$1,250.00", "1,200.50", "$1,200.50", false},
		{"plain", "$450.00", "$1,250.00", "75", "$75.00", false},
		{"euros", "450,00 €", "1.250,00 €", "1.200,5", "1.200,50 €", true},
		{"pounds", "£3.10", "£12.00", "4.125", "£4.125", false},
	} {
		s := FromRows([][]string{{"Item", "Cost"}, {"Flour", c.a}, {"Butter", c.b}, {"Eggs", ""}}, WithDecimalComma(c.comma))
		s.SetCell(Ref{Col: 1, Row: 3}, c.typed)
		if !s.AdoptColumnFormat(Ref{Col: 1, Row: 3}) {
			t.Fatalf("%s: %q joins the money column", c.name, c.typed)
		}
		if got := s.Text(Ref{Col: 1, Row: 3}); got != c.want {
			t.Errorf("%s: typed %q reads %q, want %q", c.name, c.typed, got, c.want)
		}
		if s.Text(Ref{Col: 1, Row: 1}) != c.a || s.Text(Ref{Col: 1, Row: 2}) != c.b {
			t.Errorf("%s: the cells nobody typed into stay as written", c.name)
		}
	}
}

func TestUJANumberTypedIntoAMixedColumnStaysAsTyped(t *testing.T) {
	for name, rows := range map[string][][]string{
		"mixed units":  {{"Item", "Cost"}, {"A", "$4.00"}, {"B", "4,00 €"}, {"C", "12"}},
		"plain number": {{"Item", "Cost"}, {"A", "$4.00"}, {"B", "7"}, {"C", "12"}},
		"one example":  {{"Item", "Cost"}, {"A", "$4.00"}, {"B", ""}, {"C", "12"}},
		"percent":      {{"Item", "Cost"}, {"A", "$4.00"}, {"B", "$5.00"}, {"C", "12%"}},
		"text":         {{"Item", "Cost"}, {"A", "$4.00"}, {"B", "$5.00"}, {"C", "twelve"}},
		"unit typed":   {{"Item", "Cost"}, {"A", "$4.00"}, {"B", "$5.00"}, {"C", "12 €"}},
	} {
		s := FromRows(rows)
		before := s.Text(Ref{Col: 1, Row: 3})
		if s.AdoptColumnFormat(Ref{Col: 1, Row: 3}) || s.Text(Ref{Col: 1, Row: 3}) != before {
			t.Errorf("%s: %q stays as typed, got %q", name, before, s.Text(Ref{Col: 1, Row: 3}))
		}
	}
}
