package e2e

import (
	"slices"
	"testing"
)

func TestUJPaletteEverydayWordsFindTheRightCommand(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	writeFile(t, dir+"/notes.md", "# Plan\n\nHello there.\n\n| Item | Cost |\n|---|---|\n| Tea | 3 |")
	writeFile(t, dir+"/templates/Meeting.md", "# Meeting {{title}}\n\n## Agenda\n")
	writeFile(t, dir+"/templates/Agenda.md", "# Agenda for {{title}}\n\n- \n")
	writeFile(t, dir+"/templates/Board Minutes.md", "# Minutes\n\nPresent:\n")
	tm := start(t, launch{dir: dir, args: []string{"notes.md"}, cols: 120, rows: 40})
	tm.WaitFor("Hello there.")
	tm.Press("ctrl+end")
	for query, top := range map[string]string{
		"agenda":     "New from Template: Agenda",
		"meeting":    "New from Template: Meeting",
		"minutes":    "New from Template: Board Minutes",
		"last week":  "Edit: Compare with Previous Version…",
		"undo merge": "Edit: Compare with Previous Version…",
		"who":        "File: Open Tasks by Person",
		"thesis":     "File: Compile Folder…",
		"new row":    "Table: Insert Row Below",
	} {
		if rows := paletteList(t, tm, query); len(rows) == 0 || rows[0] != top {
			t.Errorf("%q: rows %q, want %q first", query, rows, top)
		}
	}
	if rows := paletteList(t, tm, "agenda"); !slices.Contains(rows, "New from Template: Meeting") {
		t.Errorf("a template that mentions the word is offered too: %q", rows)
	}
	if rows := paletteList(t, tm, "minutes"); slices.Contains(rows, "New from Template: Meeting") {
		t.Errorf("a template without the word is not offered: %q", rows)
	}
	if rows := paletteList(t, tm, "restore"); !slices.Contains(rows, "Edit: Compare with Previous Version…") {
		t.Errorf("restore: %q", rows)
	}
	tm.Press("f1")
	tm.WaitFor(palettePrompt)
	tm.Type("agenda")
	tm.WaitFor("New from Template: Agenda")
	tm.Press("enter")
	tm.WaitFor("New from Template · Agenda")
	tm.Press("esc")

	tm.WaitGone("New from Template · Agenda")
	tm.Type("Tea is cheap.")
	tm.Press("ctrl+s")
	tm.WaitFor("Saved notes.md")
	tm.Press("f1")
	tm.WaitFor(palettePrompt)
	tm.Type("last week")
	tm.WaitFor("Edit: Compare with Previous Version…")
	tm.Press("enter")
	tm.WaitFor("Compare notes.md with")
	tm.WaitFor("⌕ last week")
	tm.Press("esc")
	quit(t, tm)
}
