package wordcount

import (
	"strings"
	"testing"
)

type lines []string

func (l lines) LineCount() int    { return len(l) }
func (l lines) Line(i int) string { return l[i] }

func TestOnlyDocumentsSmallInBytesAreCountedOnTheSpot(t *testing.T) {
	if !small(lines{"a few words", "more words"}) {
		t.Fatal("a short note was sent to the background")
	}
	if small(lines{strings.Repeat("word ", 1<<20)}) {
		t.Fatal("a single 5 MB line was counted on the UI goroutine")
	}
	if small(make(lines, smallDocument+1)) {
		t.Fatal("a document with many lines was counted on the UI goroutine")
	}
}
