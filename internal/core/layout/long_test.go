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
		if r.Start != at || r.End <= r.Start || r.Width > 80 || r.Width < 78 && r.End < len(text) {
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

func TestALongLineOfWideTextFillsEachRowAndEndsOnTheText(t *testing.T) {
	text := strings.Repeat("漢字", 12000)
	l := New(text, Options{Width: 81, Wrap: true, TabWidth: 4})
	for i, r := range l.Rows() {
		if r.Width > 81 || (i < l.RowCount()-1 && r.Width < 80) {
			t.Fatalf("row %d is %d cells wide", i, r.Width)
		}
	}
	row, x := l.Locate(len(text))
	last := l.Row(row)
	cells := l.Cells(row)
	end := cells[len(cells)-1]
	if x != end.X+end.Width || x != last.Width {
		t.Fatalf("the end of the line is at cell %d, the last glyph ends at %d", x, end.X+end.Width)
	}
}

func TestTabsInALongLineStopAtColumnsCountedFromTheLineStart(t *testing.T) {
	text := strings.Repeat("ab\t", LongLine/2)
	l := New(text, Options{Width: 81, Wrap: true, TabWidth: 4})
	col := 0
	for row := range l.RowCount() {
		for _, c := range l.Cells(row) {
			if text[c.Col] == '\t' && (col+c.Width)%4 != 0 {
				t.Fatalf("row %d: a tab at line cell %d ends off a tab stop", row, col)
			}
			col += c.Width
		}
	}
}
