package code

import (
	"math/rand"
	"slices"
	"strconv"
	"testing"
)

func TestDirtyLinesReplayAnyEditSequenceAsOneSplice(t *testing.T) {
	r := rand.New(rand.NewSource(7))
	for round := 0; round < 2000; round++ {
		synced := make([]string, 1+r.Intn(12))
		for i := range synced {
			synced[i] = "l" + strconv.Itoa(i)
		}
		current := slices.Clone(synced)
		var d DirtyLines
		for step := 0; step < 1+r.Intn(6); step++ {
			first := r.Intn(len(current))
			oldLast := first + r.Intn(len(current)-first)
			added := make([]string, 1+r.Intn(4))
			for i := range added {
				added[i] = "r" + strconv.Itoa(round) + "s" + strconv.Itoa(step) + "n" + strconv.Itoa(i)
			}
			current = slices.Concat(current[:first], added, current[oldLast+1:])
			d.Add(first, oldLast, first+len(added)-1)
		}
		e := d.Take(len(current), func(i int) string { return current[i] })
		if got := ApplyLineEdit(synced, e); !slices.Equal(got, current) {
			t.Fatalf("round %d: splice %+v over %v gave %v, want %v", round, e, synced, got, current)
		}
		if d.Pending() {
			t.Fatal("Take leaves nothing pending")
		}
	}
}
