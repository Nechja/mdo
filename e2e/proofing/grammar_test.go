package proofing

import (
	"testing"

	"mdoffice/e2e/harness"
	"mdoffice/e2e/rig"
	"mdoffice/internal/core/theme"
)

const (
	rulesNote = "# Rules\n\nThis is the the first sentence.\nIt was an good day.\n\nA clean paragraph.\n"
	modelNote = "# Model\n\nShe dont like apples.\n\nI think their going home.\n\nWe could of won.\n"
)

func rules(t testing.TB, s session) *rig.Term {
	t.Helper()
	s.files = map[string]string{"Rules.md": rulesNote}
	s.open = "Rules.md"
	s.config += rulesConfig
	tm := s.start(t)
	tm.WaitFor("# Rules")
	waitGrammar(tm, "the the first", 7, themeOr(s.theme))
	return tm
}

func TestGrammarRulesUnderlineAsYouType(t *testing.T) {
	t.Parallel()
	tm := rules(t, session{})
	s := waitGrammar(tm, "an good day", 2, darkTheme)
	tm.SnapshotPNG("rules")
	for _, prose := range []string{"A clean paragraph", "This is"} {
		if !plain(s, prose) {
			x, y, _ := s.Find(prose)
			t.Fatalf("correct prose %q is underlined: %+v\n%s", prose, s.Cell(x, y), s.Text())
		}
	}
	waitStatus(tm, "Grammar: basic")

	tm.Press("ctrl+end")
	tm.Type("We saw a elephant today.")
	waitGrammar(tm, "a elephant", 1, darkTheme)
	tm.Press("home", "ctrl+right", "ctrl+right", "ctrl+right")
	tm.Type("n")
	tm.WaitFor("an elephant")
	waitPlain(tm, "an elephant")
	s = tm.Screen()
	if !marked(s, "the the first", 7, rig.UnderlineDotted, grammarColour(darkTheme)) {
		t.Fatalf("editing another paragraph removed an untouched issue")
	}

	tm.Press("ctrl+home", "down", "down")
	tm.Press("enter")
	waitGrammar(tm, "the the first", 7, darkTheme)
	waitGrammar(tm, "an good day", 2, darkTheme)
	tm.Press("ctrl+z")
	waitGrammar(tm, "the the first", 7, darkTheme)
}

func TestGrammarLightThemeUsesItsOwnGrammarColour(t *testing.T) {
	t.Parallel()
	tm := rules(t, session{theme: lightTheme})
	tm.SnapshotPNG("rules-light")
	if grammarColour(lightTheme) == grammarColour(darkTheme) {
		t.Fatalf("the light and dark themes share a grammar colour; the test cannot tell them apart")
	}
}

func TestGrammarHoverQuickFixAndDismiss(t *testing.T) {
	t.Parallel()
	tm := rules(t, session{})
	s := waitGrammar(tm, "an good day", 2, darkTheme)
	x, y := find(t, s, "the the first")
	tm.MouseMove(x+1, y)
	tm.WaitFor("Repeated word “the”")
	tm.SnapshotPNG("hover")
	tm.ExpectText("Suggestion: the")
	tooltip := rgb(themed(darkTheme).Style(theme.Tooltip).BG)
	tm.ExpectStyleAt("Repeated word “the”", func(c rig.Cell) bool { return c.Bg == tooltip })
	tm.MouseMove(x+50, y+12)
	tm.WaitGone("Repeated word “the”")

	tm.Click(x+2, y)
	tm.Press("alt+k")
	tm.WaitFor("Repeated word “the”")
	tm.Press("alt+j")
	s = tm.WaitFor("Replace with “the”")
	tm.SnapshotPNG("quick-fix")
	fixX, fixY := find(t, s, "Replace with “the”")
	if !s.Cell(fixX, fixY).Bold {
		t.Fatalf("the fix is not the bold primary action")
	}
	find(t, s, "Dismiss All Grammar Issues")
	tm.Press("enter")
	tm.WaitFor("This is the first sentence.")
	waitPlain(tm, "the first sentence")
	tm.Press("ctrl+z")
	tm.WaitFor("This is the the first sentence.")
	waitGrammar(tm, "the the first", 7, darkTheme)
	tm.Press("ctrl+y")
	tm.WaitFor("This is the first sentence.")

	x, y = find(t, tm.Screen(), "an good day")
	tm.RightClick(x, y)
	s = tm.WaitFor("Replace with “a”")
	_, fixY = find(t, s, "Replace with “a”")
	_, selectY := find(t, s, "Select All")
	if fixY > selectY {
		t.Fatalf("the grammar fix should lead the context menu")
	}
	tm.ClickText("Dismiss")
	waitPlain(tm, "an good day")
	waitStatus(tm, "Dismissed: Use “a” before a consonant sound")
	tm.Press("end")
	tm.Type(" Truly")
	tm.WaitFor("day. Truly")
	s = tm.WaitStable(2 * settle)
	if !plain(s, "an good day") {
		t.Fatalf("a dismissed issue came back after the paragraph was rechecked")
	}
	save(t, tm, "Rules.md", "This is the first sentence.\nIt was an good day. Truly\n")
	harness.Quit(t, tm)
}

func TestGrammarDismissAllByMenuAndPalette(t *testing.T) {
	t.Parallel()
	tm := rules(t, session{})
	waitGrammar(tm, "an good day", 2, darkTheme)
	menu(t, tm, "Tools", "Dismiss All Grammar Issues")
	waitPlain(tm, "the the first")
	waitPlain(tm, "an good day")
	waitStatus(tm, "2 grammar issues dismissed")
	tm.Press("alt+p")
	tm.WaitFor("Grammar 0")
	tm.Press("esc")

	tm.Press("ctrl+end")
	tm.Type("It is is new.")
	waitGrammar(tm, "is is new", 5, darkTheme)
	palette(tm, "Dismiss All Grammar Issues")
	waitPlain(tm, "is is new")
	tm.Press("f1")
	tm.WaitFor("Type a command")
	tm.Type("Dismiss All Grammar")
	tm.WaitFor("No matching commands")
	tm.Press("esc")
}
