package find_test

import (
	"strings"
	"testing"
)

func TestQA5ReplaceAllPastTheCounterCapReplacesEveryMatchInOneUndo(t *testing.T) {
	t.Parallel()
	original := strings.Repeat("ab ab ab ab ab ab ab ab ab ab\n", 2_000)
	f := open(t, original, setup{})
	f.openFind()
	f.Type("ab")
	f.WaitFor("1 of 9999+")
	f.openReplace()
	f.Type("Q")
	f.Press("alt+a")
	f.WaitFor("Replaced 20000 occurrences")
	f.save(strings.Repeat("Q Q Q Q Q Q Q Q Q Q\n", 2_000))
	f.Press("esc")
	f.barClosed()
	f.Press("ctrl+z")
	f.WaitFor("ab ab ab")
	f.save(original)
}

func TestQA5ReplacingEmptyRegexMatchesKeepsEmojiWhole(t *testing.T) {
	t.Parallel()
	f := open(t, "👨‍👩‍👧 é\n", setup{})
	f.openFind()
	f.Press("alt+r")
	f.Type(`x*`)
	f.WaitFor("1 of 5")
	f.openReplace()
	f.Type("-")
	f.Press("alt+a")
	f.WaitFor("Replaced")
	f.save("-👨‍👩‍👧- -é-\n-\n")
}
