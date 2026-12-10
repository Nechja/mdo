package history

import "testing"

func TestUJOutsideVersionsShareOneName(t *testing.T) {
	for _, r := range []Reason{Theirs, Reloaded} {
		if got := r.Note(); got != "theirs (from disk)" {
			t.Errorf("%s note %q", r, got)
		}
	}
}
