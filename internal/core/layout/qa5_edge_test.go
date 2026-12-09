package layout

import (
	"strings"
	"testing"
	"time"
)

func TestQA5ExtremeLinesWrapWithoutLosingText(t *testing.T) {
	inputs := map[string]string{
		"megabyte words": strings.Repeat("word ", 1<<20/5),
		"megabyte run":   strings.Repeat("x", 1<<20),
		"wide narrow":    strings.Repeat("日本👨‍👩‍👧é\t", 2000),
	}
	for name, text := range inputs {
		for _, width := range []int{1, 2, 3, 80} {
			began := time.Now()
			l := New(text, Options{Width: width, TabWidth: 4, Wrap: true, HangingIndent: true})
			if took := time.Since(began); took > 2*time.Second {
				t.Errorf("%s at width %d took %v", name, width, took)
			}
			covered := 0
			for row := range l.RowCount() {
				if l.RowStart(row) != covered {
					t.Fatalf("%s width %d: row %d starts at %d, want %d", name, width, row, l.RowStart(row), covered)
				}
				covered = l.Row(row).End
			}
			if covered != len(text) {
				t.Fatalf("%s width %d: rows cover %d of %d bytes", name, width, covered, len(text))
			}
		}
	}
}
