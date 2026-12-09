package proofing

import "testing"

func TestUJSpellWalkthroughEndsWithoutASelection(t *testing.T) {
	t.Parallel()
	s := session{files: map[string]string{"Short.md": "# Short\n\nOne mispeled word.\n"}, open: "Short.md"}
	tm := s.start(t)
	tm.WaitFor("# Short")
	waitStatus(tm, "Spelling: 1")
	menu(t, tm, "Tools", "Check Spelling…")
	dialogShows(tm, "mispeled")
	tm.Type("g")
	tm.WaitFor("Spelling check complete")
	tm.Type("X")
	tm.WaitFor("mispeledX")
}
