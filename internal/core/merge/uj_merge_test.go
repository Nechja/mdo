package merge

import (
	"slices"
	"testing"
)

func TestUJMergeKeepsBothPeoplesSeparateEdits(t *testing.T) {
	base := []string{"| a | 1 |", "| b | 2 |", "| c | 3 |", "| d | 4 |", "| e | 5 |"}
	theirs := []string{"| a | 10 |", "| b | 20 |", "| c | 3 |", "| d | 4 |", "| e | 5 |"}
	mine := []string{"| a | 1 |", "| b | 2 |", "| c | 3 |", "| d | 40 |", "| e | 5 |"}
	r := Three(base, mine, theirs, true)
	want := []string{"| a | 10 |", "| b | 20 |", "| c | 3 |", "| d | 40 |", "| e | 5 |"}
	if r.Conflicts != 0 || !slices.Equal(r.Mine, want) || !slices.Equal(r.Theirs, want) {
		t.Fatalf("got %+v", r)
	}
}

func TestUJMergeFlagsTheSameLineChangedTwice(t *testing.T) {
	base := []string{"one", "two", "three", "four"}
	theirs := []string{"one", "TWO theirs", "three", "four", "five"}
	mine := []string{"zero", "one", "TWO mine", "three", "four"}
	r := Three(base, mine, theirs, true)
	if r.Conflicts != 1 {
		t.Fatalf("conflicts = %d", r.Conflicts)
	}
	if !slices.Equal(r.Mine, []string{"zero", "one", "TWO mine", "three", "four", "five"}) {
		t.Fatalf("mine = %q", r.Mine)
	}
	if !slices.Equal(r.Theirs, []string{"zero", "one", "TWO theirs", "three", "four", "five"}) {
		t.Fatalf("theirs = %q", r.Theirs)
	}
}

func TestUJMergeTakesAnIdenticalEditOnce(t *testing.T) {
	base := []string{"a", "b"}
	both := []string{"a", "B"}
	r := Three(base, both, both, true)
	if r.Conflicts != 0 || !slices.Equal(r.Mine, both) {
		t.Fatalf("got %+v", r)
	}
}
