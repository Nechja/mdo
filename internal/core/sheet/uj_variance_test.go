package sheet

import (
	"slices"
	"testing"
)

func TestUJVarianceAndDeviationFunctions(t *testing.T) {
	data := []string{"2", "4", "4", "4", "5", "5", "7", "9"}
	runExpectations(t, []expectation{
		{"=VARP(A1:A8)", data, "4"},
		{"=VAR.P(A1:A8)", data, "4"},
		{"=STDEV.P(A1:A8)", data, "2"},
		{"=STDEVP(A1:A8)", data, "2"},
		{"=VAR(A1:A8)", data, "4.57"},
		{"=var.s(A1:A8)", data, "4.57"},
		{"=STDEV.S(A1:A8)", data, "2.14"},
		{"=STDEV(A1:A8)", data, "2.14"},
		{"=VAR.S(A1)", []string{"3"}, "#DIV/0!"},
		{"=VAR.P(A1)", []string{"3"}, "0"},
		{"=VAR.P(A1:A2)", []string{"x", ""}, "#DIV/0!"},
	})
}

func TestUJAnUnknownFunctionSuggestsCloseNames(t *testing.T) {
	cases := []struct {
		formula string
		name    string
		close   []string
	}{
		{"=STDEVS(A1:A3)", "STDEVS", []string{"STDEV.S", "STDEV", "STDEV.P"}},
		{"=varp(A1:A3)+1", "", nil},
		{"=SUMM(A1:A3)", "SUMM", []string{"SUM"}},
		{"=1+AVERAGEE(A1:A3)", "AVERAGEE", []string{"AVERAGE", "AVERAGEIF"}},
		{"=MOYENNE(A1:A3)", "MOYENNE", nil},
		{"=ROUND(VAR.Q(A1:A3),2)", "VAR.Q", []string{"VAR", "VAR.P", "VAR.S"}},
	}
	for _, c := range cases {
		s := columnSheet(c.formula, "1", "2", "3")
		name, close, unknown := s.UnknownFunction(Ref{Col: 1, Row: 0})
		if name != c.name || unknown != (c.name != "") || !slices.Equal(close, c.close) {
			t.Errorf("%s: unknown %q %v, want %q %v", c.formula, name, close, c.name, c.close)
		}
	}
}
