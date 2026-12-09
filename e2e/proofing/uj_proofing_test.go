package proofing

import (
	"testing"
)

const ujNote = "# Minutes\n\nThe attendees met Mira Velmorath.\nThen qzxwvkjq spoke.\n"

func TestProblemsPanelAddsToTheDictionaryAndNoteTitlesAreKnownWords(t *testing.T) {
	t.Parallel()
	tm := session{
		files: map[string]string{"Minutes.md": ujNote, "people/Mira Velmorath.md": "# Mira Velmorath\n"},
		open:  "Minutes.md",
	}.start(t)
	tm.WaitFor("# Minutes")
	waitStatus(tm, "Spelling: 1")
	tm.Press("alt+p")
	tm.WaitFor("All 1")
	tm.WaitFor("no suggestions")
	tm.ExpectNoText("remove")
	tm.WaitFor("A add")
	tm.Press("f")
	waitStatus(tm, "No suggestions for “qzxwvkjq”")
	tm.Press("a")
	waitStatus(tm, "Added “qzxwvkjq” to the dictionary")
	tm.WaitFor("All 0")
	waitFile(t, tm, dictionaryFile(tm), "qzxwvkjq\n")
}
