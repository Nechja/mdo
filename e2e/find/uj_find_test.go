package find_test

import (
	"strings"
	"testing"
)

func TestReplaceBarTypingSearchTabReplacementReplaceAllDoesExactlyThat(t *testing.T) {
	t.Parallel()
	f := open(t, note, setup{})
	f.Press("down", "down")
	f.WaitFor("Ln 3, Col 1")
	f.Press("ctrl+r")
	f.WaitFor("All (Alt+A)")
	f.Type("fox")
	f.WaitFor("1 of 9")
	f.Press("tab")
	f.Type("cat")
	f.cursorInField("cat")
	f.Press("alt+a")
	f.WaitFor("Replaced 9 occurrences")
	f.ExpectText("The last cat.")

	f.Press("esc")
	f.barClosed()
	f.Press("ctrl+r")
	f.WaitFor("All (Alt+A)")
	f.Type("dog")
	f.WaitFor("1 of 1")
	f.Press("tab")
	f.Type("bird")
	f.cursorInField("bird")
	f.Press("alt+a")
	f.WaitFor("over the lazy bird.")
	f.save(strings.Replace(everyFoxBecomes("cat"), "lazy dog", "lazy bird", 1))
}
