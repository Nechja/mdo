package merge

import (
	"slices"
	"strings"
	"testing"
)

func TestUJMergeJoinsEditsToDifferentSentencesOfOneParagraph(t *testing.T) {
	base := []string{"# Diary", "", "It rained on Tuesday. We stayed in and read.", "", "End."}
	for _, tc := range []struct{ theirs, want string }{
		{"It rained on Tuesday. We stayed in and read. The cat slept all day.", "It rained on grey Tuesday. We stayed in and read. The cat slept all day."},
		{"It rained on Tuesday. The cat slept all day. We stayed in and read.", "It rained on grey Tuesday. The cat slept all day. We stayed in and read."},
	} {
		mine := slices.Clone(base)
		mine[2] = strings.Replace(base[2], "Tuesday", "grey Tuesday", 1)
		theirs := slices.Clone(base)
		theirs[2] = tc.theirs
		r := Three(base, mine, theirs, true)
		if r.Conflicts != 0 || r.Mine[2] != tc.want || !slices.Equal(r.Mine, r.Theirs) {
			t.Fatalf("got %d conflicts: %q", r.Conflicts, r.Mine)
		}
	}
}

func TestUJMergeStillFlagsTheSameSentenceChangedTwice(t *testing.T) {
	base := []string{"It rained on Tuesday. We stayed in."}
	r := Three(base, []string{"It rained on grey Tuesday. We stayed in."}, []string{"It poured on Tuesday. We stayed in."}, true)
	if r.Conflicts != 1 || r.Mine[0] != "It rained on grey Tuesday. We stayed in." || r.Theirs[0] != "It poured on Tuesday. We stayed in." {
		t.Fatalf("got %+v", r)
	}
}

func TestUJKeepBothPutsTheOldSentenceBackBesideTheNewOne(t *testing.T) {
	old := []string{"We leave on Friday. Pack light."}
	cur := []string{"We leave on Friday. Pack heavy. Bring maps."}
	got := Both(old, cur, true)
	if !slices.Equal(got, []string{"We leave on Friday. Pack light. Pack heavy. Bring maps."}) {
		t.Fatalf("got %q", got)
	}
	if got := Both([]string{"a"}, []string{"b", "c"}, true); !slices.Equal(got, []string{"b", "c", "a"}) {
		t.Fatalf("lines: %q", got)
	}
	if got := Both([]string{"| row | 1 |"}, []string{"| row | 2 |"}, true); !slices.Equal(got, []string{"| row | 2 |", "| row | 1 |"}) {
		t.Fatalf("rows: %q", got)
	}
}

func TestSentencesPartitionTheLine(t *testing.T) {
	line := "First one. Second!  Third? fourth"
	got := Sentences(line)
	if strings.Join(got, "") != line || !slices.Equal(got, []string{"First one.", " Second!", "  Third? fourth"}) {
		t.Fatalf("got %q", got)
	}
}
