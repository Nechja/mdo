package studio

import (
	"strings"
	"testing"

	"mdoffice/e2e/harness"
)

const ujFrontNote = "---\ntitle: Soil and Wheat\nauthor: Ana Ruiz\ndate: 2026-05-01\n---\n\nIntro text.\n"

func TestUJCompileWithoutTitlePageKeepsTheFrontMatterTitle(t *testing.T) {
	t.Parallel()
	dir := vaultWith(t, map[string]string{"book/01 Intro.md": ujFrontNote, "book/02 Methods.md": "# Methods\n\nMethod text.\n"})
	tm := exportStart(t, harness.Launch{Dir: dir, Cols: 120, Rows: 40}, "book/01 Intro.md")
	ujCompileToHTML(tm, func() { tm.WaitFor("Title page: off") })
	page := exportRead(t, tm, "exports/book.html")
	exportExpect(t, page, `<p class="doc-title">Soil and Wheat</p>`, `<p class="doc-meta">Ana Ruiz · 2026-05-01</p>`)
}

func TestUJCompileTitlePageShowsTheDate(t *testing.T) {
	t.Parallel()
	dir := vaultWith(t, map[string]string{"book/01 Intro.md": ujFrontNote, "book/02 Methods.md": "# Methods\n\nMethod text.\n"})
	tm := exportStart(t, harness.Launch{Dir: dir, Cols: 120, Rows: 40}, "book/01 Intro.md")
	ujCompileToHTML(tm, func() {
		tm.Type("t")
		tm.WaitFor("Title page: on")
	})
	page := exportRead(t, tm, "exports/book.html")
	exportExpect(t, page, `<p class="cover-title">Soil and Wheat</p>`, `<p class="cover-meta">Ana Ruiz · 2026-05-01</p>`)
	if c := strings.Count(page, "Soil and Wheat</p>"); c != 1 {
		t.Errorf("the title shows %d times", c)
	}
}

func TestUJCompileListsANoteBeforeItsSlides(t *testing.T) {
	t.Parallel()
	dir := vaultWith(t, map[string]string{
		"talk/Talk notes.md":        "# Talk\n\nWhat I will say.\n",
		"talk/Talk notes slides.md": "# Talk\n\n---\n\n## Question\n\nWhy?\n",
	})
	tm := exportStart(t, harness.Launch{Dir: dir, Cols: 120, Rows: 40}, "talk/Talk notes.md")
	runFromPalette(tm, "Compile Folder…")
	tm.WaitFor("Folder to compile")
	tm.Press("enter")
	s := tm.WaitFor("Enter choose format")
	notes, slides := -1, -1
	for y, line := range strings.Split(s.Text(), "\n") {
		switch {
		case strings.Contains(line, "] Talk notes slides"):
			slides = y
		case strings.Contains(line, "] Talk notes"):
			notes = y
		}
	}
	if notes < 0 || slides < 0 || notes > slides {
		t.Fatalf("the slides come before the note they were made from:\n%s", s.Text())
	}
}

func TestUJChangeFolderEscGoesBackToTheChooser(t *testing.T) {
	t.Parallel()
	dir := vaultWith(t, map[string]string{"Note.md": "# Note\n\nText.\n"})
	tm := exportStart(t, harness.Launch{Dir: dir}, "Note.md")
	exportOpenChooser(tm)
	tm.Press("down")
	tm.Type("f")
	tm.WaitFor("Change Folder")
	tm.Press("esc")
	tm.WaitGone("Change Folder")
	s := tm.WaitFor("HTML, print-friendly light")
	if s.Contains("Export cancelled") {
		t.Fatalf("Esc abandoned the export:\n%s", s.Text())
	}
	tm.Press("enter")
	tm.WaitFor("Exported ")
	waitFile(tm, dir+"/exports/Note.html", "<!DOCTYPE html>")
}
