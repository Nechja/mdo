package proofing

import (
	"strings"
	"testing"

	"mdoffice/e2e/harness"
	"mdoffice/e2e/rig"
	"mdoffice/internal/core/theme"
)

const walkNote = "# Walk\n\nFirst teh quick brown fox.\nThen recieve a wrod and teh end.\nAlso Zorblat and Zorblat again.\nFinally a Quuxly thing and Quuxly more.\nLast definately here.\n"

func walk(t testing.TB, s session) *rig.Term {
	t.Helper()
	s.files = map[string]string{"Walk.md": walkNote}
	s.open = "Walk.md"
	tm := s.start(t)
	tm.WaitFor("# Walk")
	waitStatus(tm, "Spelling: 9")
	return tm
}

func dialogShows(tm *rig.Term, word string) *rig.Screen {
	return tm.WaitForFunc("the dialog to stop at "+word, func(s *rig.Screen) bool {
		x, y, ok := s.Find("Not in dictionary")
		if !ok {
			return false
		}
		cells := []rune(s.Line(y + 1))
		for at := x; at+len(word) <= len(cells); at++ {
			if string(cells[at:at+len(word)]) == word && s.Cell(at, y+1).Bold {
				return true
			}
		}
		return false
	})
}

func TestSpellWalkthroughEveryButton(t *testing.T) {
	t.Parallel()
	tm := walk(t, session{})
	menu(t, tm, "Tools", "Check Spelling…")
	s := dialogShows(tm, "teh")
	tm.SnapshotPNG("walkthrough")
	th := themed(darkTheme)
	x, y := find(t, s, "Not in dictionary")
	flagged := s.Cell(x+len("First "), y+1)
	if flagged.Underline != rig.UnderlineCurly || flagged.UnderlineColor != spellingColour(darkTheme) {
		t.Fatalf("the word in the excerpt is %v; want the theme's spelling squiggle", flagged)
	}
	for _, label := range []string{"Change", "Change All", "Ignore", "Ignore All", "Add", "Close", "Suggestions", "Change to", "English (US)"} {
		find(t, s, label)
	}
	bx, by := find(t, s, "Ignore All")
	if !s.Cell(bx+1, by).Underlined() || s.Cell(bx, by).Underlined() {
		t.Fatalf("the mnemonic letter of Ignore All is not underlined")
	}
	if got := rgb(th.Style(theme.Button).BG); s.Cell(bx, by).Bg != got {
		t.Fatalf("button background is %v; want the theme's %v", s.Cell(bx, by).Bg, got)
	}

	tm.Type("l")
	tm.WaitFor("First the quick brown fox.")
	tm.WaitFor("a wrod and the end.")
	dialogShows(tm, "recieve")

	tm.Press("enter")
	tm.WaitFor("Then receive a wrod")
	dialogShows(tm, "wrod")

	tm.Type("i")
	s = dialogShows(tm, "Zorblat")
	tm.SnapshotPNG("no-suggestions")
	tm.Type("g")
	s = dialogShows(tm, "Quuxly")
	waitPlain(tm, "Zorblat again")

	tm.Press("alt+a")
	dialogShows(tm, "definately")
	waitFile(t, tm, dictionaryFile(tm), "Quuxly\n")

	tm.Press("tab")
	tm.Press("ctrl+a")
	tm.Type("certainly")
	tm.Press("enter")
	tm.WaitFor("Last certainly here.")
	tm.WaitFor("Spelling check complete · 4 changed")
	tm.ExpectNoText("Not in dictionary")
	tm.ExpectText("Then receive a wrod and the end.")

	tm.Press("ctrl+z")
	tm.WaitFor("Last definately here.")
	tm.Press("ctrl+z")
	tm.WaitFor("Then recieve a wrod")
	tm.Press("ctrl+z")
	s = tm.WaitFor("First teh quick brown fox.")
	if !strings.Contains(s.Text(), "a wrod and teh end.") {
		t.Fatalf("one undo did not restore every Change All replacement:\n%s", s.Text())
	}
	tm.Press("ctrl+y", "ctrl+y", "ctrl+y")
	tm.WaitFor("Last certainly here.")
	save(t, tm, "Walk.md", "First the quick brown fox.\nThen receive a wrod and the end.\nAlso Zorblat and Zorblat again.\nFinally a Quuxly thing and Quuxly more.\nLast certainly here.\n")
	harness.Quit(t, tm)
}

func TestSpellWalkthroughByMouseAndCancel(t *testing.T) {
	t.Parallel()
	tm := walk(t, session{})
	x, _ := find(t, tm.Screen(), "Spelling: 9")
	_, rows := tm.Screen().Size()
	tm.Click(x+2, rows-1)
	dialogShows(tm, "teh")
	tm.ClickText("ten")
	tm.WaitForFunc("the clicked suggestion to fill the replacement", func(s *rig.Screen) bool {
		_, y, ok := s.Find("Change to")
		return ok && strings.Contains(s.Line(y+1), "ten")
	})
	tm.ClickText("Change")
	tm.WaitFor("First ten quick brown fox.")
	dialogShows(tm, "recieve")
	tm.ClickText("Change All")
	tm.WaitFor("Then receive a wrod")
	dialogShows(tm, "wrod")
	tm.ClickText("Add")
	dialogShows(tm, "teh")
	tm.ClickText("Ignore All")
	dialogShows(tm, "Zorblat")
	waitStatus(tm, "Ln 5, Col 13")
	tm.ClickText("Ignore")
	waitStatus(tm, "Ln 5, Col 25")
	tm.ClickText("Close")
	tm.WaitGone("Not in dictionary")
	tm.ExpectText("Also Zorblat and Zorblat again.")

	palette(tm, "Check Spelling")
	dialogShows(tm, "Zorblat")
	waitStatus(tm, "Ln 5, Col 25")
	tm.Press("esc")
	tm.WaitGone("Not in dictionary")
	tm.Type("x")
	tm.WaitFor("Also Zorblat and x again.")
}

func TestSpellWalkthroughReportsACleanDocument(t *testing.T) {
	t.Parallel()
	tm := session{files: map[string]string{"Clean.md": "# Clean\n\nNothing is wrong here.\n"}, open: "Clean.md"}.start(t)
	waitStatus(tm, "Spelling: OK")
	palette(tm, "Check Spelling")
	tm.WaitFor("No spelling problems found")
	tm.ExpectNoText("Not in dictionary")
}

func TestSpellWalkthroughInATinyTerminalAndResize(t *testing.T) {
	t.Parallel()
	tm := walk(t, session{cols: 60, rows: 16, env: []string{"MDO_ICONS=ascii"}})
	palette(tm, "Check Spelling")
	s := dialogShows(tm, "teh")
	tm.SnapshotPNG("tiny")
	for _, label := range []string{"Change All", "Ignore All", "Add", "Close", "Suggestions"} {
		find(t, s, label)
	}
	assertASCII(t, s, "Check Spelling")
	tm.Resize(100, 30)
	s = dialogShows(tm, "teh")
	tm.SnapshotPNG("resized")
	find(t, s, "Ignore All")
	tm.Resize(60, 16)
	dialogShows(tm, "teh")
	tm.Type("c")
	dialogShows(tm, "recieve")
	tm.Press("esc")
	tm.WaitGone("Not in dictionary")
	tm.WaitFor("First the quick")
}
