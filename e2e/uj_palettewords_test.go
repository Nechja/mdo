package e2e

import (
	"strings"
	"testing"
)

func TestUJPaletteEverydayWordsFindTheRightCommand(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	writeFile(t, dir+"/notes.md", "# Plan\n\nHello there.\n\n| Item | Cost |\n|---|---|\n| Tea | 3 |")
	writeFile(t, dir+"/templates/Meeting.md", "# Meeting {{title}}\n\n## Agenda\n")
	tm := start(t, launch{dir: dir, args: []string{"notes.md"}, cols: 120, rows: 40})
	tm.WaitFor("Hello there.")
	tm.Press("ctrl+end")
	for query, top := range map[string]string{
		"agenda":     "New from Template: Meeting",
		"meeting":    "New from Template: Meeting",
		"minutes":    "New from Template: Meeting",
		"last week":  "Edit: Compare with Previous Version…",
		"undo merge": "Edit: Compare with Previous Version…",
		"who":        "File: Open Tasks by Person",
		"thesis":     "File: Compile Folder…",
		"notes":      "Links: Search Notes…",
		"new row":    "Table: Insert Row Below",
	} {
		if rows := paletteList(t, tm, query); len(rows) == 0 || rows[0] != top {
			t.Errorf("%q: rows %q, want %q first", query, rows, top)
		}
	}
	if rows := paletteList(t, tm, "restore"); !strings.Contains(strings.Join(rows, "|"), "Compare with Previous Version") {
		t.Errorf("restore: %q", rows)
	}
	if rows := paletteList(t, tm, "meeting"); len(rows) < 2 || rows[1] != "Open Meeting" {
		t.Errorf("meeting: the template file opens second: %q", rows)
	}
	for query, junk := range map[string]string{"agenda": "Change Indentation", "restore": "Present"} {
		for _, row := range paletteList(t, tm, query) {
			if strings.Contains(row, junk) {
				t.Errorf("%q still lists %q", query, row)
			}
		}
	}
	tm.Press("f1")
	tm.WaitFor(palettePrompt)
	tm.Type("agenda")
	tm.WaitFor("New from Template: Meeting")
	tm.Press("enter")
	tm.WaitFor("for the new Meeting note")
}
