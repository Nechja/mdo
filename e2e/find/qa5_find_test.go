package find_test

import (
	"testing"
)

const pastedNote = "a.b\nc+d\na.b\nc+d\naxb\nc+d\n"

func TestQA5RetypingAfterAMultiLinePasteSearchesLiterallyAgain(t *testing.T) {
	t.Parallel()
	f := open(t, pastedNote, setup{})
	f.openFind()
	f.Paste("a.b\nc+d")
	f.WaitFor(`a\.b\nc\+d`)
	f.pressed(".*")
	f.WaitFor("1 of 2")
	f.Press("ctrl+a")
	f.Type("a.b")
	f.released(".*")
	f.WaitFor("1 of 2")
	f.status("Regular expression off")
}

func TestQA5DeletingThePastedLineBreakTurnsTheSearchBackIntoPlainText(t *testing.T) {
	t.Parallel()
	f := open(t, pastedNote, setup{})
	f.openFind()
	f.Paste("a.b\nc+d")
	f.WaitFor(`a\.b\nc\+d`)
	for range 6 {
		f.Press("backspace")
	}
	f.released(".*")
	f.cursorInField("a.b")
	f.WaitFor("1 of 2")
	f.Type("\nx")
	f.WaitFor("No results")
}

func TestQA5TheNextFindFromAWordDoesNotInheritThePastedRegex(t *testing.T) {
	t.Parallel()
	f := open(t, "axb\n"+pastedNote, setup{})
	f.openFind()
	f.Paste("a.b\nc+d")
	f.WaitFor(`a\.b\nc\+d`)
	f.WaitFor("1 of 2")
	f.Press("esc")
	f.barClosed()
	f.Press("ctrl+home")
	f.openFind()
	f.WaitFor("axb")
	f.released(".*")
	f.WaitFor("1 of 2")
}

func TestQA5TurningRegexOnByHandSurvivesAMultiLinePasteAndARetype(t *testing.T) {
	t.Parallel()
	f := open(t, pastedNote, setup{})
	f.openFind()
	f.Press("alt+r")
	f.pressed(".*")
	f.Paste("a.b\nc+d")
	f.WaitFor(`a.b\nc+d`)
	f.WaitFor("No results")
	f.Press("ctrl+a")
	f.Type("a.b")
	f.pressed(".*")
	f.WaitFor("1 of 3")
}
