package widget

import (
	"slices"
	"testing"
)

func TestUJHintLinesWrapAndDropWhatDoesNotFit(t *testing.T) {
	hints := []string{"Space stage", "D discard", "O open", "Alt+Enter commit"}
	if got := HintLines(hints, 80, 2); !slices.Equal(got, []string{"Space stage · D discard · O open · Alt+Enter commit"}) {
		t.Fatalf("wide: %q", got)
	}
	if got := HintLines(hints, 26, 2); !slices.Equal(got, []string{"Space stage · D discard", "O open · Alt+Enter commit"}) {
		t.Fatalf("two lines: %q", got)
	}
	if got := HintLines(hints, 26, 1); !slices.Equal(got, []string{"Space stage · D discard"}) {
		t.Fatalf("one line: %q", got)
	}
	if got := HintLines(hints, 10, 3); !slices.Equal(got, []string{"D discard", "O open"}) {
		t.Fatalf("too wide hints are skipped: %q", got)
	}
}
