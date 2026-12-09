package studio

import (
	"path/filepath"
	"strings"
	"testing"

	"mdoffice/e2e/harness"
)

func TestUJCompileRemembersLeftOutNotesAndSkipsDecks(t *testing.T) {
	t.Parallel()
	dir := vaultWith(t, map[string]string{
		"book/00 Talk slides.md": ujSameDeck,
		"book/01 Intro.md":       "---\ntitle: The Field Guide\nauthor: Ada Lovelace\n---\n# Intro\n\nIntro text. See [[02 Methods#Protocol]] and [[03 Results]].\n",
		"book/02 Methods.md":     "# Methods\n\n## Protocol\n\nMethods text.\n",
		"book/03 Results.md":     "# Results\n\nResults text.\n",
	})
	tm := exportStart(t, harness.Launch{Dir: dir, Cols: 120, Rows: 40}, "book/01 Intro.md")
	ujCompileToHTML(tm, func() {
		s := tm.WaitFor("00 Talk slides")
		order := []string{"] 01 Intro", "] 02 Methods", "] 03 Results", "] 00 Talk slides"}
		last := -1
		for _, name := range order {
			_, y := find(t, s, name)
			if y <= last {
				t.Fatalf("%q is out of order:\n%s", name, s.Text())
			}
			last = y
		}
		if !s.Contains("[ ] 00 Talk slides") {
			t.Fatalf("the deck is ticked:\n%s", s.Text())
		}
		tm.WaitFor("3 notes in this order")
		tm.Press("down", "down")
		tm.Press("space")
		tm.WaitFor("[ ] 03 Results")
		tm.Type("t")
		tm.WaitFor("Title page: on")
	})
	page := exportRead(t, tm, "exports/book.html")
	exportExpect(t, page,
		`<p class="cover-title">The Field Guide</p>`, `<p class="cover-meta">Ada Lovelace</p>`,
		`href="#protocol">Protocol</a>`, "and 03 Results.", "Methods text.",
	)
	for _, gone := range []string{"Results text.", "first", "›"} {
		if strings.Contains(page, gone) {
			t.Errorf("the compile contains %q", gone)
		}
	}

	runFromPalette(tm, "Compile Folder…")
	tm.WaitFor("Folder to compile")
	tm.Press("enter")
	s := tm.WaitFor("2 notes in this order")
	for _, want := range []string{"[ ] 03 Results", "[ ] 00 Talk slides"} {
		if !s.Contains(want) {
			t.Errorf("the left-out choice was forgotten: %q\n%s", want, s.Text())
		}
	}
	tm.Press("esc")
	tm.WaitGone("notes in this order")
	harness.WriteFile(t, filepath.Join(dir, "book", "04 Extra slides.md"), ujSameDeck)
	runFromPalette(tm, "Compile Folder…")
	tm.WaitFor("Folder to compile")
	tm.Press("enter")
	s = tm.WaitFor("04 Extra slides")
	if !s.Contains("[ ] 04 Extra slides") {
		t.Errorf("a deck added later is ticked:\n%s", s.Text())
	}
}
