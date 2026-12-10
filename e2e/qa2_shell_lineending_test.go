package e2e

import (
	"path/filepath"
	"strings"
	"testing"

	"mdoffice/e2e/rig"
)

func TestQA2MixedLineEndingsShowMixedAndAClickNormalisesThem(t *testing.T) {
	t.Parallel()
	dir := vaultWith(t, map[string]string{"m.md": "one\r\ntwo\nthree\nfour\n"})
	tm := start(t, launch{dir: dir, args: []string{"m.md"}, config: autosaveOff})
	tm.WaitFor("three")
	chromeStatusHas(tm, "Mixed")
	tm.ClickText("Mixed")
	rowContains(tm, tabRow, "m.md "+dirtyGlyph)
	tm.WaitForFunc("the plain LF ending is not shown for a note", func(s *rig.Screen) bool {
		line := s.Line(statusRow(tm))
		return !strings.Contains(line, "Mixed") && !strings.Contains(line, " LF ")
	})
	tm.Press("ctrl+s")
	rowContains(tm, tabRow, "m.md "+closeGlyph)
	expectFile(t, filepath.Join(dir, "m.md"), "one\ntwo\nthree\nfour\n")
	qa2RunCommand(tm, "Change Line Ending (LF/CRLF)")
	rowContains(tm, statusRow(tm), "CRLF")
	quit2(t, tm, dontSave)
}
