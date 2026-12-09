package e2e

import (
	"strings"
	"testing"

	"mdoffice/e2e/rig"
)

func paletteList(t testing.TB, tm *rig.Term, query string) []string {
	t.Helper()
	tm.Press("f1")
	tm.WaitFor(palettePrompt)
	tm.Type(query)
	scr := tm.WaitStable(200e6)
	_, y, ok := scr.Find("⌕ " + query)
	if !ok {
		t.Fatalf("palette query %q not shown:\n%s", query, scr.Text())
	}
	var rows []string
	for row := y + 2; row < y+12; row++ {
		line := scr.Line(row)
		start, end := strings.Index(line, "│"), strings.LastIndex(line, "│")
		if start < 0 || end <= start {
			break
		}
		label, _, _ := strings.Cut(strings.TrimSpace(line[start+len("│"):end]), "  ")
		if label == "" {
			break
		}
		rows = append(rows, label)
	}
	tm.Press("esc")
	tm.WaitGone(palettePrompt)
	return rows
}

func TestUJPaletteIntentWordsLeadSomewhereUseful(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	writeFile(t, dir+"/notes.md", "# Memo\n\nHello there.\n")
	writeFile(t, dir+"/Budget 2026.md", "# Budget 2026\n")
	tm := start(t, launch{dir: dir, args: []string{"notes.md"}, cols: 120, rows: 40})
	tm.WaitFor("Hello there.")
	for query, top := range map[string]string{
		"people":      "File: Open Tasks by Person",
		"todo":        "Format: Toggle Task Checkbox",
		"memo":        "File: New File",
		"undo delete": "Edit: Compare with Previous Version…",
		"older draft": "Edit: Compare with Previous Version…",
		"date format": "Preferences: Date format…",
		"budget":      "Open Budget 2026",
		"open budg":   "Open Budget 2026",
	} {
		if rows := paletteList(t, tm, query); len(rows) == 0 || rows[0] != top {
			t.Errorf("%q: rows %q, want %q first", query, rows, top)
		}
	}
	for query, junk := range map[string]string{
		"sort": "Keyboard Shortcuts", "total": "Select All", "merge": "Rename Link Target",
	} {
		for _, row := range paletteList(t, tm, query) {
			if strings.Contains(row, junk) {
				t.Errorf("%q still lists %q", query, row)
			}
		}
	}
	tm.Press("f1")
	tm.WaitFor(palettePrompt)
	tm.Type("date format")
	tm.WaitFor("Preferences: Date format…")
	tm.Press("enter")
	tm.WaitFor("How dates look in Insert Date")
	tm.Press("esc")
	tm.WaitGone("How dates look in Insert Date")
	tm.Press("f1")
	tm.WaitFor(palettePrompt)
	tm.Type("budget")
	tm.WaitFor("Open Budget 2026")
	tm.Press("enter")
	tm.WaitFor("Budget 2026.md ×")
	quit(t, tm)
}
