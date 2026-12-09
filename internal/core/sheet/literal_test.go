package sheet

import (
	"testing"
)

func TestCellTextParsing(t *testing.T) {
	numbers := map[string]float64{
		"42":                     42,
		"-3":                     -3,
		"+3":                     3,
		"1,234.50":               1234.5,
		"1,234,567":              1234567,
		"12%":                    0.12,
		"-12.5 %":                -0.125,
		"$5.00":                  5,
		"-$5.00":                 -5,
		"$-5":                    -5,
		"€5":                     5,
		"5 €":                    5,
		"£1,000":                 1000,
		"1e3":                    1000,
		"1.5E-2":                 0.015,
		".5":                     0.5,
		"5.":                     5,
		"**12**":                 12,
		"*1.5*":                  1.5,
		"__7__":                  7,
		"~~**3**~~":              3,
		"  8  ":                  8,
		"0.07":                   0.07,
		"(5.00)":                 -5,
		"($1,234.50)":            -1234.5,
		"$(5)":                   -5,
		"(12%)":                  -0.12,
		"1\u00a0234":             1234,
		"12\u202f345\u202f678.9": 12345678.9,
		"2026-12-01":             46357,
		"1900-01-01":             2,
	}
	for text, want := range numbers {
		got := ParseLiteral(text)
		if got.Kind != KindNumber || got.Num != want {
			t.Errorf("%q: got %+v, want number %v", text, got, want)
		}
	}
	strings := []string{
		"abc", "1,2", "1,23,456", "12,3456", ",123", "1 2", "1e", "e3", "--3", "$", "%", "1.2.3", "0x10",
		"Inf", "NaN", "1_000", "12abc", "2026-13-01", "2026-02-30", "2026-1-1", "12-01-2026", "`12`", "****", "1e999",
		"**", "$€5", "(-5)", "()", "(abc)", "(5", "1\u00a02", "1 234", "1\u00a0234,567", "1\u2009234,5",
	}
	for _, text := range strings {
		if got := ParseLiteral(text); got.Kind != KindString || got.Str != text {
			t.Errorf("%q: got %+v, want it kept as text", text, got)
		}
	}
	if got := ParseLiteral("   "); got.Kind != KindEmpty {
		t.Errorf("blank: %+v", got)
	}
	for text, want := range map[string]bool{"true": true, "FALSE": false, "True": true, "**true**": true} {
		if got := ParseLiteral(text); got.Kind != KindBool || got.Bool != want {
			t.Errorf("%q: got %+v", text, got)
		}
	}
	if got := ParseLiteral("2026-12-01"); got.Layout != LayoutDate {
		t.Errorf("date literal lost its layout: %+v", got)
	}
	if got := ParseLiteral("2026-12-01 18:00"); got.Num != 46357.75 {
		t.Errorf("date with time: %+v", got)
	}
	if got := ParseLiteral("**bold text**"); got.Str != "**bold text**" {
		t.Errorf("text must keep its markup: %+v", got)
	}
}

func TestDisplayFormattingHidesFloatNoise(t *testing.T) {
	runExpectations(t, []expectation{
		{"=0.1+0.2", nil, "0.3"},
		{"=1/3", nil, "0.33"},
		{"=2/3", nil, "0.67"},
		{"=10/2", nil, "5"},
		{"=100*1.1", nil, "110"},
		{"=3*1.2", nil, "3.6"},
		{"=1.005*1000", nil, "1005"},
		{"=1.15*100", nil, "115"},
		{"=0.001", nil, "0.001"},
		{"=-0.00042", nil, "-0.00042"},
		{"=1234567.891", nil, "1234567.89"},
		{"=0.005", nil, "0.01"},
		{"=-0.5+0.5", nil, "0"},
		{"=-1*0", nil, "0"},
		{"=2.999", nil, "3"},
		{"=1e20", nil, "1e+20"},
		{"=123456789012", nil, "123456789012"},
		{"=ROUND(1/3,5)", nil, "0.33333"},
		{"=ROUND(2.5,3)", nil, "2.5"},
		{"=ROUND(1234.5678,-2)+0.001", nil, "1200"},
		{"=A1", []string{"=ROUND(2/3,4)"}, "0.6667"},
		{`=TEXT(1/3,"0.0000")`, nil, "0.3333"},
		{"=TRUE", nil, "TRUE"},
		{"=1=2", nil, "FALSE"},
	})
}

func TestMaxDecimalsIsConfigurable(t *testing.T) {
	s := FromRows([][]string{{"=1/3", "=ROUND(1/3,1)", "1.23456"}}, WithMaxDecimals(4))
	if got := s.Display(Ref{}); got != "0.3333" {
		t.Errorf("four decimals: %q", got)
	}
	s.SetMaxDecimals(0)
	if got := s.Display(Ref{}) + " " + s.Display(Ref{Col: 1}) + " " + s.Display(Ref{Col: 2}); got != "0.3 0.3 1.23456" {
		t.Errorf("zero decimals, explicit rounding and literal text: %q", got)
	}
	s.SetMaxDecimals(-1)
	if got := s.Display(Ref{}); got != "0.333333333333333" {
		t.Errorf("unlimited decimals: %q", got)
	}
	if got := FormatValue(Number(0.1+0.2), -1); got != "0.3" {
		t.Errorf("full precision still hides float noise: %q", got)
	}
}
