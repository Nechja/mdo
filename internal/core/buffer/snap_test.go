package buffer

import (
	"math/rand/v2"
	"strings"
	"testing"
)

func snapFromStart(line string, col int) (snap, prev int) {
	EachCluster(line, func(start, _, _ int) bool {
		if start <= col {
			snap = start
		}
		if start < col {
			prev = start
		}
		return start <= col
	})
	if col >= len(line) {
		snap = len(line)
	}
	return snap, prev
}

func TestSnappingFromANearbyBoundaryMatchesSnappingFromTheLineStart(t *testing.T) {
	pieces := []string{"a", "b", " ", "\t", "\r", "\n", "é", "é", "👍🏽", "👨‍👩‍👧", "1️⃣", "🇳🇱", "中", "؀", "x\u200d", "กำ"}
	r := rand.New(rand.NewPCG(1, 2))
	for range 300 {
		var b strings.Builder
		for range 40 + r.IntN(60) {
			b.WriteString(pieces[r.IntN(len(pieces))])
		}
		line := b.String()
		for col := 0; col <= len(line); col++ {
			snap, prev := snapFromStart(line, col)
			if got := SnapCol(line, col); got != snap {
				t.Fatalf("SnapCol(%q, %d) = %d, want %d", line, col, got, snap)
			}
			if col > 0 && col <= len(line) {
				if got := PrevCol(line, col); got != prev {
					t.Fatalf("PrevCol(%q, %d) = %d, want %d", line, col, got, prev)
				}
			}
		}
	}
}
