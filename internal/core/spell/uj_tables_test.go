package spell

import "testing"

func TestUJTableHeaderAbbreviationsAreKnown(t *testing.T) {
	for _, lang := range Languages() {
		c := newChecker(t, lang)
		c.SetOptions(Options{})
		for _, word := range []string{"Qty", "qty", "QTY", "Amt", "Avg", "Misc", "approx", "Dept", "Est"} {
			if !c.Check(word) {
				t.Errorf("%s: %q is flagged, but it heads table columns every day", lang, word)
			}
		}
	}
}
