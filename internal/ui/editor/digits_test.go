package editor

import (
	"strconv"
	"testing"
)

func TestDecimalDigitsMatchesFormattedWidth(t *testing.T) {
	for _, n := range []int{0, 1, 9, 10, 99, 100, 999, 1000, 54321, 1 << 40} {
		if got, want := decimalDigits(n), len(strconv.Itoa(n)); got != want {
			t.Fatalf("decimalDigits(%d) = %d, want %d", n, got, want)
		}
	}
}
