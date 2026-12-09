package e2e

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"mdoffice/e2e/harness"
	"mdoffice/e2e/rig"
)

func TestUndoCapKeepsTheTabDirty(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, filepath.Join(dir, "big.md"), strings.Repeat("the quick brown fox jumps over\n", 1200000))
	tm := start(t, launch{dir: dir, args: []string{"big.md"}, config: autosaveOff})
	tm.WaitFor("the quick brown fox", 30*time.Second)
	tm.Press("ctrl+a", "ctrl+c", "ctrl+end", "ctrl+v")
	tm.WaitForFunc("dirty", func(s *rig.Screen) bool { return strings.Contains(s.Line(tabRow), dirtyGlyph) }, 30*time.Second)
	tm.Press("ctrl+home", "ctrl+v")
	tm.WaitStable(time.Second, 30*time.Second)
	tm.Press("ctrl+z")
	tm.WaitStable(time.Second, 30*time.Second)
	tm.Press("ctrl+end")
	harness.WaitStatus(tm, "Ln 2400001")
	tm.Press("ctrl+w")
	tm.WaitFor("Save changes", 10*time.Second)
}

func TestQuickOpenSeesFilesCreatedOutside(t *testing.T) {
	t.Parallel()
	dir := harness.SampleVault(t)
	tm := start(t, launch{dir: dir, args: []string{"README.md"}, config: autosaveOff})
	tm.WaitFor("Markdown Office sample vault")
	tm.Press("ctrl+p")
	tm.WaitFor("projects/Budget.md")
	tm.Press("esc")
	tm.WaitGone("Quick Open")
	writeFile(t, filepath.Join(dir, "zebra.md"), "# Zebra\n")
	treeRowOf(t, tm, "zebra.md")
	tm.Press("ctrl+p")
	tm.WaitFor("Quick Open")
	tm.Type("zebra")
	tm.WaitFor("⌕ zebra")
	tm.WaitFor("│ ▪ zebra.md", 3*time.Second)
}

func TestQuickOpenDropsAFileRenamedOutside(t *testing.T) {
	t.Parallel()
	dir := harness.SampleVault(t)
	writeFile(t, filepath.Join(dir, "okapi.md"), "# Okapi\n")
	tm := start(t, launch{dir: dir, args: []string{"README.md"}, config: autosaveOff})
	tm.WaitFor("Markdown Office sample vault")
	tm.Press("ctrl+p")
	tm.Type("okapi")
	tm.WaitFor("│ ▪ okapi.md")
	tm.Press("esc")
	tm.WaitGone("Quick Open")
	if err := os.Rename(filepath.Join(dir, "okapi.md"), filepath.Join(dir, "quagga.md")); err != nil {
		t.Fatal(err)
	}
	treeRowOf(t, tm, "quagga.md")
	tm.Press("ctrl+p")
	tm.Type("okapi")
	tm.WaitFor("⌕ okapi")
	tm.WaitGone("│ ▪ okapi.md", 3*time.Second)
	tm.Press("ctrl+a")
	tm.Type("quagga")
	tm.WaitFor("│ ▪ quagga.md", 3*time.Second)
}

func TestExternalNoteResolvesLinks(t *testing.T) {
	t.Parallel()
	dir := harness.SampleVault(t)
	tm := start(t, launch{dir: dir, args: []string{"README.md"}, config: autosaveOff})
	tm.WaitFor("1 backlink")
	writeFile(t, filepath.Join(dir, "Linker.md"), "see [[README]]\n")
	treeRowOf(t, tm, "Linker.md")
	tm.Blur()
	tm.Focus()
	harness.WaitStatus(tm, "2 backlinks")
}

func TestExternalNoteMendsABrokenLink(t *testing.T) {
	t.Parallel()
	dir := harness.SampleVault(t)
	writeFile(t, filepath.Join(dir, "Hopeful.md"), "# Hopeful\n\nwaiting for [[Nowhere]]\n")
	tm := start(t, launch{dir: dir, args: []string{"Hopeful.md"}, config: autosaveOff})
	brokenUnder := func(s *rig.Screen) bool {
		x, y, ok := s.Find("[[Nowhere]]")
		return ok && s.Cell(x+2, y).Underline == rig.UnderlineDashed
	}
	tm.WaitForFunc("[[Nowhere]] drawn as a broken link", brokenUnder)
	writeFile(t, filepath.Join(dir, "Nowhere.md"), "# Nowhere\n")
	treeRowOf(t, tm, "Nowhere.md")
	tm.Blur()
	tm.Focus()
	tm.WaitForFunc("[[Nowhere]] drawn as a working link", func(s *rig.Screen) bool {
		x, y, ok := s.Find("[[Nowhere]]")
		return ok && s.Cell(x+2, y).Underline != rig.UnderlineDashed
	})
}

func TestLongLineEndCursorStaysOnTheText(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	writeFile(t, filepath.Join(dir, "wide.md"), "first\n"+strings.Repeat("漢字", 12000)+"\n")
	tm := start(t, launch{dir: dir, args: []string{"wide.md"}, config: autosaveOff})
	tm.WaitFor("first")
	tm.Press("down", "end")
	harness.WaitStatus(tm, "Ln 2,")
	tm.WaitForFunc("the caret right after the last glyph", func(s *rig.Screen) bool {
		if !s.CursorVisible {
			return false
		}
		cols, _ := s.Size()
		last := -1
		for x := 0; x < cols; x++ {
			if c := s.Cell(x, s.Cursor.Y); c.Content == "漢" || c.Content == "字" {
				last = x + 1
			}
		}
		return last >= 0 && s.Cursor.X >= last-1 && s.Cursor.X <= last+2
	})
}

var caretPosition = regexp.MustCompile(`Ln \d+, Col \d+`)
