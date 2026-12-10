package e2e

import (
	"strings"
	"testing"

	"mdoffice/e2e/rig"
)

func qa2DialogRows(t testing.TB, s *rig.Screen, title string) (top, bottom int) {
	t.Helper()
	x, y, ok := s.Find(title)
	if !ok {
		t.Fatalf("no %q dialog:\n%s", title, s.Text())
	}
	left := x
	for left > 0 && s.Cell(left, y).Content != "╭" {
		left--
	}
	_, rows := s.Size()
	bottom = y
	for bottom < rows-1 && s.Cell(left, bottom).Content != "╰" {
		bottom++
	}
	return y, bottom
}

func TestQA2ToastsStayOffADialogInATinyWindow(t *testing.T) {
	t.Parallel()
	dir := vaultWith(t, map[string]string{"a.md": "alpha\n"})
	tm := start(t, launch{cmd: pluginBinary, dir: dir, args: []string{"a.md"}, cols: 40, rows: 12, config: autosaveOff})
	tm.WaitFor("alpha")
	tm.Type("x")
	rowContains(tm, tabRow, "a.md "+dirtyGlyph)
	qa2RunCommand(tm, "Show Every Toast Level")
	tm.WaitFor("Error toast")
	tm.Press("ctrl+w")
	s := tm.WaitForFunc("the unsaved question beside the toasts", func(s *rig.Screen) bool {
		return s.Contains("Unsaved changes") && s.Contains("Error toast")
	})
	top, bottom := qa2DialogRows(t, s, "Unsaved changes")
	for y := top; y <= bottom+1; y++ {
		if line := s.Line(y); strings.Contains(line, "toast") {
			t.Fatalf("a toast covers the dialog on row %d: %q\n%s", y, line, s.Text())
		}
	}
	_, by, _ := s.Find("Don't Save")
	if line := s.Line(by); !strings.Contains(line, "Save") || !strings.Contains(line, "Cancel") {
		t.Fatalf("the dialog buttons are covered: %q", line)
	}
	cx, cy, _ := s.Find("Cancel")
	tm.Click(cx+len("Cancel")-1, cy)
	tm.WaitGone("Unsaved changes")
	rowContains(tm, tabRow, "a.md "+dirtyGlyph)
	quit2(t, tm, dontSave)
}
