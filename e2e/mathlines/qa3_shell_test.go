package mathlines_test

import (
	"strings"
	"testing"
	"time"

	"mdoffice/e2e/harness"
	"mdoffice/e2e/rig"
)

func lineWith(s *rig.Screen, text string) string {
	_, y, ok := s.Find(text)
	if !ok {
		return ""
	}
	return s.Line(y)
}

func TestQA3PaletteRanksTheGridsOwnCommandFirst(t *testing.T) {
	t.Parallel()
	tm := openGrid(t, setup{config: autosaveOff})
	tm.Press("f1")
	tm.WaitFor("Type a command")
	tm.Type("duplicate")
	s := tm.WaitForFunc("the filtered duplicate commands", func(s *rig.Screen) bool {
		return s.Contains("⌕ duplicate") && s.Contains("Mathlines: Duplicate Sheet")
	})
	if s.Contains("Deck: Duplicate Slide") {
		t.Fatalf("in the grid, Deck's Duplicate Slide must not be offered:\n%s", s.Text())
	}
	tm.Press("enter")
	tm.WaitFor("This is a copy of")
	if got := strings.Count(save(t, tm, "Budget.md"), "# Budget"); got != 1 {
		t.Fatalf("the whole note was duplicated (%d headings)", got)
	}
	harness.Quit(t, tm)
}

func TestQA3CtrlSemicolonInsertsTodayInTheGridOnKittyOnly(t *testing.T) {
	t.Parallel()
	today := time.Now().Format("2006-01-02")
	tm := openGrid(t, setup{kitty: true, config: autosaveOff})
	clickMenu(t, tm, "Mathlines")
	s := tm.WaitFor("Insert Today's Date")
	if !strings.Contains(lineWith(s, "Insert Today's Date"), "Ctrl+;") {
		t.Fatalf("the kitty keyboard can send Ctrl+;, so the menu shows it:\n%s", s.Text())
	}
	tm.Press("esc")
	tm.WaitGone("Insert Today's Date")
	tm.Press("ctrl+;")
	tm.WaitFor("fx " + today)
	tm.Press("enter")
	if got := save(t, tm, "Budget.md"); !strings.Contains(got, "| "+today) {
		t.Fatalf("today's date did not reach the table:\n%s", got)
	}
	harness.Quit(t, tm)

	legacy := openGrid(t, setup{config: autosaveOff})
	clickMenu(t, legacy, "Mathlines")
	s = legacy.WaitFor("Insert Today's Date")
	if strings.Contains(lineWith(s, "Insert Today's Date"), "Ctrl+;") {
		t.Fatalf("a legacy terminal cannot send Ctrl+;, so the menu must not offer it:\n%s", s.Text())
	}
	legacy.Press("esc")
	harness.Quit(t, legacy)
}
