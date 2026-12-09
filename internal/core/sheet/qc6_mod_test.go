package sheet

import "testing"

func TestQC6ModOfLargeNumbersIsExact(t *testing.T) {
	cases := map[string]string{
		"=MOD(1e20,3)": "1",
		"=MOD(-7,3)":   "2",
		"=MOD(7,-3)":   "-2",
		"=MOD(-6,3)":   "0",
		"=MOD(5.5,2)":  "1.5",
	}
	for formula, want := range cases {
		if got := shown(formula); got != want {
			t.Errorf("%s = %q, want %q", formula, got, want)
		}
	}
}
