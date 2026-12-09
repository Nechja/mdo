package spell

import (
	"math/rand/v2"
	"reflect"
	"strings"
	"testing"
)

func TestCheckWindowMatchesTheWholeLineInsideTheWindow(t *testing.T) {
	c := newChecker(t, EnUS)
	words := []string{"the", "wrod", "teh", "https://exmaple.com/pth", "re-wrok", "cat's", "日本", "naïve", "x", "\t", "  ", "speling,", "(qoute)"}
	rng := rand.New(rand.NewPCG(3, 4))
	for range 300 {
		var b strings.Builder
		for range rng.IntN(60) {
			b.WriteString(words[rng.IntN(len(words))])
			b.WriteString([]string{" ", "", "\t"}[rng.IntN(3)])
		}
		text := b.String()
		skip := []Range{{Start: rng.IntN(len(text) + 1), End: rng.IntN(len(text) + 1)}}
		lo, hi := Window(text, rng.IntN(len(text)+1), rng.IntN(len(text)+1))
		var want []Misspelling
		for _, m := range c.CheckLine(text, skip) {
			if m.Start >= lo && m.End <= hi {
				want = append(want, m)
			}
		}
		if got := c.CheckWindow(text, skip, lo, hi); !reflect.DeepEqual(got, want) {
			t.Fatalf("window %d..%d of %q:\n got %+v\nwant %+v", lo, hi, text, got, want)
		}
	}
}

func TestWindowStopsSearchingForABoundaryInsideAHugeWord(t *testing.T) {
	text := "start " + strings.Repeat("a", 1<<20) + " end"
	lo, hi := Window(text, 1<<19, 1<<19+10)
	if hi-lo > 2*windowSlack+10 {
		t.Fatalf("window grew to %d bytes", hi-lo)
	}
}
