package layout

import (
	"strings"
	"testing"
)

func TestAVeryLongLineIsCutIntoRowsWithoutReadingItWhole(t *testing.T) {
	text := strings.Repeat("word é👍🏽 ", LongLine/8)
	l := New(text, Options{Width: 80, Wrap: true, TabWidth: 4})
	at := 0
	for i, r := range l.Rows() {
		if r.Start != at || r.End <= r.Start || r.End-r.Start > 80+8 {
			t.Fatalf("row %d = %+v after %d", i, r, at)
		}
		at = r.End
	}
	if at != len(text) {
		t.Fatalf("rows end at %d of %d", at, len(text))
	}
	for _, col := range []int{0, 79, 80, 4000, len(text) - 1, len(text)} {
		row, _ := l.Locate(col)
		if r := l.Row(row); col < r.Start || (col > r.End) {
			t.Fatalf("Locate(%d) gave row %d %+v", col, row, r)
		}
	}
	if !New(text, Options{Width: 80, TabWidth: 4}).Rows()[0].fits(1024) {
		t.Fatal("an unwrapped very long line is still laid out as one row")
	}
}

func (r Row) fits(n int) bool { return r.End-r.Start <= n }
