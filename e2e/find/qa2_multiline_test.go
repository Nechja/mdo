package find_test

import (
	"strings"
	"testing"

	"mdoffice/internal/core/theme"
)

const multiNote = "start\nend of one\nstart\nend of two\nstart only\n"

func TestQA2RegexWithANewlineMatchesAcrossLinesAndHighlightsBothParts(t *testing.T) {
	t.Parallel()
	f := open(t, multiNote, setup{})
	f.openFind()
	f.Press("alt+r")
	f.pressed(".*")
	f.Type(`start\nend`)
	f.WaitFor("1 of 2")
	f.span(0, 0, 5, theme.FindMatchActive)
	f.span(1, 0, 3, theme.FindMatchActive)
	f.span(2, 0, 5, theme.FindMatch)
	f.span(3, 0, 3, theme.FindMatch)
	f.cellNotBg(0, 4, theme.FindMatch)
	f.Press("enter")
	f.WaitFor("2 of 2")
	f.span(2, 0, 5, theme.FindMatchActive)
	f.Press("enter")
	f.WaitFor("1 of 2")
	f.Press("shift+f3")
	f.WaitFor("2 of 2")
	f.Press("esc")
	f.barClosed()
	f.status("2 lines, 9 chars selected")
}

func TestQA2ReplaceAllAcrossLinesIsOneUndoStep(t *testing.T) {
	t.Parallel()
	f := open(t, multiNote, setup{})
	f.openFind()
	f.Press("alt+r")
	f.Type(`start\n(end)`)
	f.WaitFor("1 of 2")
	f.openReplace()
	f.Type("$1 joined")
	f.Press("alt+a")
	f.WaitFor("Replaced 2 occurrences")
	f.save("end joined of one\nend joined of two\nstart only\n")
	f.Press("ctrl+z")
	f.WaitFor("end of one")
	f.save(multiNote)
}

func TestQA2ReplaceOneAcrossLinesMovesToTheNextMatch(t *testing.T) {
	t.Parallel()
	f := open(t, multiNote, setup{})
	f.openFind()
	f.Press("alt+r")
	f.Type(`start\nend`)
	f.WaitFor("1 of 2")
	f.openReplace()
	f.Type("X")
	f.Press("enter")
	f.WaitFor("1 of 1")
	f.save("X of one\nstart\nend of two\nstart only\n")
	f.Press("enter")
	f.WaitFor("No results")
	f.save("X of one\nX of two\nstart only\n")
}

func TestQA2PastingMultiLineTextIntoFindSearchesItLiterally(t *testing.T) {
	t.Parallel()
	f := open(t, "a.b\nc+d\na.b\nc+d\naxb\nc+d\n", setup{})
	f.openFind()
	f.Paste("a.b\nc+d")
	f.pressed(".*")
	f.WaitFor(`a\.b\nc\+d`)
	f.WaitFor("1 of 2")
	f.status("Multi-line search uses a regular expression")
	f.span(1, 0, 3, theme.FindMatchActive)
	f.cellNotBg(0, 4, theme.FindMatch)
}

func TestQA2AMultiLineMatchAcrossTheCountingChunkBoundaryIsCounted(t *testing.T) {
	t.Parallel()
	for _, filler := range []int{511, 6000} {
		f := open(t, strings.Repeat("x\n", filler)+"start\nend\n", setup{})
		f.openFind()
		f.Press("alt+r")
		f.Type(`start\nend`)
		f.WaitFor("1 of 1")
		f.Close()
	}
}
