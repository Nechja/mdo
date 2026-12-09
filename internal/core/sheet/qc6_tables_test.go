package sheet

import "testing"

func TestQC6AHeadingOrListItemRightAfterATableEndsIt(t *testing.T) {
	for _, next := range []string{"## Next | step", "- item | x", "1. item | x"} {
		lines := []string{"| a | b |", "|---|---|", "| 1 | 2 |", next}
		spans := FindTables(lines)
		if len(spans) != 1 || spans[0].End != 3 {
			t.Errorf("table followed by %q spans %+v, want lines 0-2", next, spans)
		}
	}
}
