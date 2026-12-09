package proofing

import (
	"testing"

	"mdoffice/e2e/harness"
)

func TestQA6APossessiveTypoIsUnderlinedWithoutItsApostropheS(t *testing.T) {
	t.Parallel()
	note := "# Gig\n\nThe band played rock’n’roll and rock'n'roll, fish’n’chips after.\nThe dog's bowl and James’ hat.\n"
	tm := session{files: map[string]string{"Gig.md": note}, open: "Gig.md"}.start(t)
	waitStatus(tm, "Spelling: OK")
	tm.Press("ctrl+end")
	tm.Type("The wrod’s end and the bnad's van.")
	waitSquiggle(tm, "wrod’s", 4, darkTheme)
	waitSquiggle(tm, "bnad's", 4, darkTheme)
	s := waitStatus(tm, "Spelling: 2")
	for _, clean := range []string{"rock’n’roll", "rock'n'roll", "fish’n’chips", "dog's", "James’"} {
		if !plain(s, clean) {
			t.Fatalf("%q is underlined:\n%s", clean, s.Text())
		}
	}
	harness.Quit(t, tm)
}
