package office_test

import (
	"strings"
	"testing"

	"mdoffice/e2e/rig"
)

func expectASCII(t testing.TB, tm *rig.Term, surface string) {
	t.Helper()
	expectASCIIBut(t, tm, surface, "")
}

func expectASCIIBut(t testing.TB, tm *rig.Term, surface, pixels string) {
	t.Helper()
	s := tm.Screen()
	_, rows := s.Size()
	seen := map[rune]bool{}
	for y := 0; y < rows; y++ {
		for _, r := range s.Line(y) {
			if r > 127 && !seen[r] && !strings.ContainsRune(pixels, r) {
				seen[r] = true
				t.Errorf("%s shows %q with the ascii icon set: %q", surface, r, strings.TrimSpace(s.Line(y)))
			}
		}
	}
}

func asciiPalette(tm *rig.Term, query, row string) {
	tm.Press("ctrl+k")
	tm.WaitFor("Type a command")
	tm.Type(query)
	tm.WaitFor(row)
	tm.Press("enter")
}

func TestTheAsciiIconSetKeepsEverySurfaceAscii(t *testing.T) {
	t.Parallel()
	files := map[string]string{"Budget.md": "# Budget\n\nNotes about teh plan, see [[Roadmap]].\n\n| Month | Income |\n|-------|-------:|\n| Jan   |   1200 |\n| Sum   | =SUM(B2:B2) |\n", "Roadmap.md": roadmap, "Talk.md": talk}
	tm := start(t, office{files: files, open: "Budget.md", cols: 100, rows: 30, env: []string{"MDO_ICONS=ascii"}})
	tm.WaitFor("# Budget")
	tm.WaitFor("Spelling: 1")
	expectASCII(t, tm, "Write")
	surfaces := []struct {
		name  string
		enter func()
		gone  string
	}{
		{"the completion list", func() {
			tm.Press("ctrl+end")
			tm.Type("[[")
			tm.WaitFor("Launch")
		}, "Launch"},
		{"the find bar", func() {
			tm.Press("ctrl+r")
			tm.WaitFor("Replace   All")
			tm.Type("teh")
			tm.WaitFor("1 of 1")
		}, "Replace   All"},
		{"the note finder", func() {
			tm.Press("alt+n")
			tm.WaitFor("Jump to a note by name or alias")
		}, "Find Anything"},
		{"the local graph", func() {
			tm.Press("alt+r")
			tm.WaitFor("Local Graph")
		}, "Local Graph"},
		{"the hover card", func() {
			tm.Press("ctrl+home", "down", "down", "end", "left", "left", "left", "left")
			tm.Press("alt+k")
			tm.WaitFor("Ship the office.")
		}, "Ship the office."},
		{"Preferences", func() {
			tm.Press("shift+f9")
			tm.WaitFor("Preferences")
		}, "Preferences"},
		{"the export chooser", func() {
			asciiPalette(tm, "file export", "File: Export...")
			tm.WaitFor("Export Budget.md")
		}, "Export Budget.md"},
		{"the grammar setup", func() {
			tm.Press("f6")
			tm.WaitFor("Where should grammar checks run?")
		}, "Where should grammar checks run?"},
		{"Theme Studio", func() {
			asciiPalette(tm, "open studio", "Theme: Open Studio...")
			tm.WaitFor("Theme Studio")
		}, "Theme Studio"},
		{"the keyboard shortcuts", func() {
			asciiPalette(tm, "keyboard shortcuts", "Keyboard Shortcuts")
			tm.WaitFor("Quick Open")
		}, "Search commands and keys"},
	}
	for _, s := range surfaces {
		s.enter()
		expectASCII(t, tm, s.name)
		tm.Press("esc")
		tm.WaitGone(s.gone)
	}

	tm.Press("alt+p")
	tm.WaitFor("Not in the dictionary")
	expectASCII(t, tm, "the problems panel")
	tm.Press("esc")
	tm.Press("alt+p")
	tm.WaitGone("Not in the dictionary")
	tm.Press("alt+b")
	tm.WaitFor("LINKED MENTIONS")
	expectASCII(t, tm, "the backlinks panel")
	tm.Press("esc")
	tm.Press("alt+b")
	tm.WaitGone("LINKED MENTIONS")

	goToLine(tm, "7")
	tm.Press("alt+a")
	tm.WaitFor("Cell A2")
	expectASCII(t, tm, "the Mathlines grid")
	tm.Press("f3")
	tm.WaitFor("Function Reference")
	expectASCII(t, tm, "the function reference")
	tm.Press("esc")
	tm.WaitGone("Function Reference")
	tm.Press("ctrl+e")
	tm.WaitFor("| Month")

	tm.Press("f5")
	tm.WaitFor("1 / 1")
	expectASCII(t, tm, "the presenter")
	tm.Press("?")
	tm.WaitFor("Esc")
	expectASCII(t, tm, "the presenter help")
	tm.Press("esc")
	tm.Press("esc")
	tm.WaitFor("Ln ")

	tm.Press("ctrl+end")
	asciiPalette(tm, "insert drawing", "Insert Drawing...")
	tm.WaitFor("Canvas size in pixels")
	expectASCII(t, tm, "the new drawing prompt")
	tm.Press("ctrl+a")
	tm.Type("8")
	tm.Press("enter")
	tm.WaitFor("Palette for the 8x8 drawing")
	expectASCII(t, tm, "the palette picker")
	tm.Press("enter")
	tm.WaitFor("8x8 px")
	tm.Press("space")
	expectASCIIBut(t, tm, "the Pixels canvas", "▀▄█")
	tm.Press("ctrl+e")
	tm.WaitFor("to paint")
	expectASCII(t, tm, "a drawing in Write")
}
