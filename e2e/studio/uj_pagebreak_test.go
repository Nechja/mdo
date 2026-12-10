package studio

import (
	"path/filepath"
	"testing"

	"mdoffice/e2e/harness"
)

func TestUJPageBreakUnderAHeadingGoesAboveIt(t *testing.T) {
	t.Parallel()
	dir := vaultWith(t, map[string]string{"Note.md": "# Note\n\nFirst page.\n\n## Second\n\nMore.\n"})
	tm := exportStart(t, harness.Launch{Dir: dir, Cols: 120}, "Note.md")
	tm.Press("down", "down", "down", "down", "down")
	runFromPalette(tm, "Insert Page Break")
	tm.Press("ctrl+s")
	waitFile(tm, filepath.Join(dir, "Note.md"), "First page.\n\n<!-- pagebreak -->\n\n## Second\n")
}

func TestUJPageBreakMarkerIsHiddenOffTheCursorLine(t *testing.T) {
	t.Parallel()
	dir := vaultWith(t, map[string]string{"Note.md": "# Note\n\nFirst page.\n\n<!-- pagebreak -->\n\n## Second\n"})
	tm := exportStart(t, harness.Launch{Dir: dir, Cols: 120}, "Note.md")
	s := tm.WaitFor("── page break ──")
	x, y, ok := s.Find("<!-- pagebreak -->")
	if !ok {
		return
	}
	for i := range len("<!-- pagebreak -->") {
		if c := s.Cell(x+i, y); !c.Conceal || c.Fg != c.Bg {
			t.Fatalf("the raw marker shows beside the page break rule at %d,%d: %+v", x+i, y, c)
		}
	}
}

func TestUJPageBreakUnderTheFirstHeadingStaysBelowIt(t *testing.T) {
	t.Parallel()
	dir := vaultWith(t, map[string]string{"Note.md": "# Note\n\nFirst page.\n"})
	tm := exportStart(t, harness.Launch{Dir: dir}, "Note.md")
	tm.Press("down")
	runFromPalette(tm, "Insert Page Break")
	tm.Press("ctrl+s")
	waitFile(tm, filepath.Join(dir, "Note.md"), "# Note\n<!-- pagebreak -->")
}

func TestUJPageBreakWithCaretOnAHeadingGoesAboveIt(t *testing.T) {
	t.Parallel()
	dir := vaultWith(t, map[string]string{"Note.md": "# Note\n\nFirst page.\n\n## Second\n\nMore.\n"})
	tm := exportStart(t, harness.Launch{Dir: dir, Cols: 120}, "Note.md")
	tm.Press("down", "down", "down", "down", "end")
	runFromPalette(tm, "Insert Page Break")
	tm.Press("ctrl+s")
	waitFile(tm, filepath.Join(dir, "Note.md"), "First page.\n\n<!-- pagebreak -->\n\n## Second\n\nMore.\n")
}
