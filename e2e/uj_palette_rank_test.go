package e2e

import (
	"strings"
	"testing"
)

func TestUJPaletteRanksExactTitlesAndCompareKeywords(t *testing.T) {
	t.Parallel()
	dir := vaultWith(t, map[string]string{"trip.md": "# Trip\n\nPack light.\n"})
	tm := start(t, launch{dir: dir, args: []string{"trip.md"}, cols: 120, rows: 40, config: autosaveOff})
	tm.WaitFor("Pack light.")
	tm.Type("Unsaved ")
	tm.WaitFor("Unsaved # Trip")
	for query, want := range map[string]string{
		"versions":                   "Edit: Compare with Previous Version…",
		"unsaved":                    "Edit: Compare with Saved Version",
		"Compare with Saved Version": "Edit: Compare with Saved Version",
	} {
		tm.Press("f1")
		paletteOpen(tm)
		tm.Type(query)
		tm.WaitFor("⌕ " + query)
		scr := tm.WaitFor(strings.TrimSpace(want))
		if got := scr.Line(pickerFirstRow(t, scr)); !strings.Contains(got, want) {
			t.Errorf("%q ranks %q first, want %q", query, got, want)
		}
		tm.Press("esc")
		tm.WaitGone("Command Palette")
	}
	tm.Press("f1")
	paletteOpen(tm)
	tm.Type("compare")
	tm.WaitFor("⌕ compare")
	for _, title := range []string{"Edit: Compare with Saved Version", "Edit: Compare with Previous Version…", "Edit: Compare with Another Note…"} {
		tm.WaitFor(title)
	}
	tm.Press("esc")
	quitDiscardingAll(t, tm)
}
