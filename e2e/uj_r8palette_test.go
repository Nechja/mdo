package e2e

import (
	"strings"
	"testing"
)

func TestUJR8PaletteWordsFromTheReports(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	writeFile(t, dir+"/Kapitel 1.md", "# Einleitung\n\nErster Absatz.\n\n| Aufgabe | Wichtig |\n|---|---|\n| Lesen | 2 |\n| Schreiben | 1 |\n")
	tm := start(t, launch{dir: dir, args: []string{"Kapitel 1.md"}, cols: 80, rows: 24})
	tm.WaitFor("Erster Absatz.")
	tm.Press("ctrl+end")
	tm.Press("up")
	for query, want := range map[string]string{
		"gliederung":         "View: Outline",
		"Gliederungen":       "View: Outline",
		"inhaltsverzeichnis": "Insert: Insert Table of Contents",
		"zitat":              "Insert: Insert Citation…",
		"quellen":            "File: New References Note",
		"zeichnung":          "Pixels: Insert Drawing…",
		"vortrag":            "Deck: New Presentation",
		"imprimir":           "File: Export as PDF",
		"print":              "File: Export as PDF",
		"drucken":            "File: Export as PDF",
		"handout":            "File: Export…",
		"save html":          "File: Export as HTML",
		"make slides":        "Deck: New Presentation from This Document…",
		"nueva hoja":         "New Spreadsheet…",
		"add column":         "Insert Column",
		"prioritise":         "Sort Rows by Column",
		"prioritize":         "Sort Rows by Column",
		"clipboard":          "Editor: Copy",
		"no color":           "View: Color Theme…",
		"undo pull":          "Edit: Compare with Previous Version…",
		"new spec":           "File: New File",
	} {
		if rows := paletteList(t, tm, query); len(rows) == 0 || !strings.Contains(rows[0], want) && !(want == "Editor: Copy" && strings.HasPrefix(rows[0], "Editor: ")) {
			t.Errorf("%q: rows %q, want %q first", query, rows, want)
		}
	}
	quit(t, tm)
}

func TestUJR8PaletteUnavailableCommandsExplainThemselves(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	writeFile(t, dir+"/fresh.md", "# Fresh\n\nNothing typed yet.\n")
	tm := start(t, launch{dir: dir, args: []string{"fresh.md"}, cols: 80, rows: 24})
	tm.WaitFor("Nothing typed yet.")
	tm.Press("f1")
	tm.WaitFor(palettePrompt)
	tm.Type("undo")
	tm.WaitFor("Nothing to undo")
	tm.WaitFor("Editor: Undo")
	tm.Press("esc")
	tm.WaitGone(palettePrompt)
	tm.Press("f1")
	tm.WaitFor(palettePrompt)
	tm.Type("redo")
	tm.WaitFor("Nothing to redo")
	tm.Press("enter")
	tm.WaitGone(palettePrompt)
	tm.WaitFor("Editor: Redo: Nothing to redo")
	tm.Press("ctrl+end")
	tm.Type(" More.")
	tm.Press("f1")
	tm.WaitFor(palettePrompt)
	tm.Type("undo")
	tm.WaitFor("Editor: Undo")
	if scr := tm.WaitStable(200e6); strings.Contains(scr.Text(), "Nothing to undo") {
		t.Errorf("undo is available once there is something to undo:\n%s", scr.Text())
	}
	tm.Press("esc")
	quit(t, tm)
}

func TestUJR8PaletteEditorCommandsReachTheEditorFromAPanel(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	writeFile(t, dir+"/memo.md", "# Memo\n\nKeep this line.")
	tm := start(t, launch{dir: dir, args: []string{"memo.md"}, cols: 80, rows: 24})
	tm.WaitFor("Keep this line.")
	tm.Press("ctrl+end")
	tm.Type(" Typo")
	tm.WaitFor("Keep this line. Typo")
	tm.Press("ctrl+e")
	tm.WaitStable(200e6)
	tm.Press("f1")
	tm.WaitFor(palettePrompt)
	tm.Type("undo")
	tm.WaitFor("Editor: Undo")
	scr := tm.WaitStable(200e6)
	if strings.Contains(scr.Text(), "Nothing to undo") || strings.Contains(scr.Text(), "Open a file first") {
		t.Fatalf("undo is offered while the file tree has focus:\n%s", scr.Text())
	}
	tm.Press("enter")
	tm.WaitGone(palettePrompt)
	tm.WaitGone("Typo")
	tm.Type("!")
	tm.WaitFor("Keep this line.!")
	quit(t, tm)
}
