package e2e

import (
	"path/filepath"
	"testing"
)

func TestQA2MixedLineEndingsShowMixedAndAClickNormalisesThem(t *testing.T) {
	t.Parallel()
	dir := vaultWith(t, map[string]string{"m.md": "one\r\ntwo\nthree\nfour\n"})
	tm := start(t, launch{dir: dir, args: []string{"m.md"}, config: autosaveOff})
	tm.WaitFor("three")
	chromeStatusHas(tm, "Mixed")
	tm.ClickText("Mixed")
	rowContains(tm, statusRow(tm), " LF ")
	rowContains(tm, tabRow, "m.md "+dirtyGlyph)
	tm.Press("ctrl+s")
	rowContains(tm, tabRow, "m.md "+closeGlyph)
	expectFile(t, filepath.Join(dir, "m.md"), "one\ntwo\nthree\nfour\n")
	tm.ClickText(" LF ")
	rowContains(tm, statusRow(tm), "CRLF")
	quit2(t, tm, "d")
}
