package proofing

import (
	"testing"

	"mdoffice/e2e/harness"
)

func TestQA5EverydayTechnicalProseIsNotFlagged(t *testing.T) {
	t.Parallel()
	note := "# Résumé notes\n\n" +
		"Mail jane+news@exmaple.co.uk or visit https://exmaple.com/pathh. Then open ./src/mainn.go.\n" +
		"It’s the 21st, don't panic: the café’s façade is naïve.\n" +
		"Run `gofmtt -w` and ```lsx``` in C:\\Usrs\\me on 1,000 files at 3.14 GHz.\n" +
		"A well-known self-esteem state-of-the-art NASA GPU, rock ’n’ roll.\n"
	tm := session{files: map[string]string{"Note.md": note}, open: "Note.md"}.start(t)
	waitStatus(tm, "Spelling: OK")
	tm.Press("ctrl+end")
	tm.Type("A speling-bee wrod’s.")
	waitSquiggle(tm, "speling-bee", 7, darkTheme)
	waitStatus(tm, "Spelling: 2")
	harness.Quit(t, tm)
}
