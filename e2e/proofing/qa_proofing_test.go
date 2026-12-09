package proofing

import (
	"strings"
	"testing"

	"mdoffice/e2e/rig"
)

const repeatedTypo = "A wrod and 日本 wrod again wrod.\nSecond wrod line.\n"

func repeated(t testing.TB) *rig.Term {
	t.Helper()
	tm := session{files: map[string]string{"D.md": repeatedTypo}, open: "D.md"}.start(t)
	waitStatus(tm, "Spelling: 4")
	return tm
}

func TestSpellIgnoreOnceHidesOneOccurrenceAndFollowsItThroughEdits(t *testing.T) {
	t.Parallel()
	tm := repeated(t)
	x, y := find(t, tm.Screen(), "wrod again")
	tm.RightClick(x+1, y)
	tm.WaitFor("Ignore Once")
	tm.ClickText("Ignore Once")
	waitStatus(tm, "Spelling: 3")
	waitStatus(tm, "Ignoring this “wrod”")
	waitPlain(tm, "wrod again")
	waitSquiggle(tm, "wrod and", 4, darkTheme)
	waitSquiggle(tm, "wrod.", 4, darkTheme)
	waitSquiggle(tm, "wrod line", 4, darkTheme)

	tm.Press("home")
	tm.Type("xx ")
	tm.WaitFor("xx A wrod")
	waitSquiggle(tm, "wrod and", 4, darkTheme)
	waitPlain(tm, "wrod again")
	tm.Press("ctrl+z", "ctrl+z")
	waitStatus(tm, "Ln 1, Col 1")
	tm.Press("end")
	tm.Type(" tail")
	tm.WaitFor("wrod. tail")
	tm.Press("ctrl+home", "enter")
	waitStatus(tm, "Ln 2, Col 1")
	waitSquiggle(tm, "wrod and", 4, darkTheme)
	s := waitPlain(tm, "wrod again")
	if !strings.Contains(statusLine(s), "Spelling: 3") {
		t.Fatalf("the ignored occurrence came back after edits around it: %q", statusLine(s))
	}
	tm.Press("ctrl+home", "delete")
	waitStatus(tm, "Ln 1, Col 1")
	waitSquiggle(tm, "wrod and", 4, darkTheme)
	waitPlain(tm, "wrod again")

	tm.Press("f7")
	waitStatus(tm, "Ln 1, Col 7")
	tm.Press("f7")
	waitStatus(tm, "Ln 1, Col 30")

	x, y = find(t, tm.Screen(), "wrod again")
	tm.Click(x+4, y)
	tm.Type("s")
	tm.WaitFor("wrods again")
	tm.Press("right")
	waitSquiggle(tm, "wrods again", 5, darkTheme)
	waitStatus(tm, "Spelling: 4")
}

func TestSpellWalkthroughIgnoreSkipsOnlyTheShownOccurrence(t *testing.T) {
	t.Parallel()
	tm := repeated(t)
	palette(tm, "Check Spelling…")
	tm.WaitFor("Not in dictionary")
	waitStatus(tm, "Ln 1, Col 7")
	x, y := find(t, tm.Screen(), "Ignore All")
	tm.Click(x, y-1)
	waitStatus(tm, "Spelling: 3")
	waitStatus(tm, "Ln 1, Col 19")
	tm.Press("esc")
	tm.WaitGone("Not in dictionary")
	waitPlain(tm, "wrod and")
	waitSquiggle(tm, "wrod again", 4, darkTheme)
	waitSquiggle(tm, "wrod line", 4, darkTheme)
}

func TestSpellSuggestsTheLikelyWordFirst(t *testing.T) {
	t.Parallel()
	tm := session{files: map[string]string{"D.md": "My tounge will sieze now.\n"}, open: "D.md"}.start(t)
	waitStatus(tm, "Spelling: 2")
	for typo, want := range map[string]string{"tounge": "tongue", "sieze": "seize"} {
		x, y := find(t, tm.Screen(), typo)
		tm.RightClick(x+1, y)
		s := tm.WaitFor("Add to Dictionary")
		ax, ay := find(t, s, "Add to Dictionary")
		top := firstMenuRow(t, s, ax, ay)
		if got := strings.TrimSpace(textAt(s, ax, top, len(want)+2)); got != want {
			t.Fatalf("the first suggestion for %q is %q, want %q:\n%s", typo, got, want, s.Text())
		}
		tm.Press("esc")
		tm.WaitGone("Add to Dictionary")
	}
}

func TestSpellingLanguageFromTheToolsMenu(t *testing.T) {
	t.Parallel()
	tm := session{files: map[string]string{"D.md": "The colour of the centre.\n"}, open: "D.md"}.start(t)
	waitStatus(tm, "Spelling: 2")
	menu(t, tm, "Tools", "Spelling Language…")
	tm.WaitFor("Choose the dictionary language")
	tm.Type("UK")
	tm.WaitFor("English (UK)")
	tm.Press("enter")
	waitStatus(tm, "en_GB")
	waitStatus(tm, "Spelling: OK")
	waitPlain(tm, "colour")
}

func TestQuickFixFromThePaletteAndTheToolsMenu(t *testing.T) {
	t.Parallel()
	tm := mixed(t, session{})
	x, y := find(t, tm.Screen(), "teh here")
	tm.Click(x+1, y)
	palette(tm, "Quick Fix…")
	tm.WaitFor("Add to Dictionary")
	tm.Press("enter")
	tm.WaitFor("A the here.")
	x, y = find(t, tm.Screen(), "is is fine")
	tm.Click(x+1, y)
	menu(t, tm, "Tools", "Quick Fix…")
	tm.WaitFor("Dismiss")
	tm.Press("enter")
	tm.WaitFor("It is fine.")
	tm.Press("ctrl+home")
	palette(tm, "Quick Fix…")
	waitStatus(tm, "No spelling or grammar problem at the cursor")
}

func TestGrammarFixAllAppliesEveryFixAsOneUndoStep(t *testing.T) {
	t.Parallel()
	tm := rules(t, session{})
	x, y := find(t, tm.Screen(), "the the first")
	tm.RightClick(x+1, y)
	tm.WaitFor("Dismiss All Grammar Issues")
	tm.ClickText("Fix All Grammar Issues")
	waitStatus(tm, "2 grammar issues fixed")
	tm.WaitFor("This is the first sentence.")
	tm.WaitFor("It was a good day.")
	tm.Press("ctrl+z")
	tm.WaitFor("This is the the first sentence.")
	tm.WaitFor("It was an good day.")
	waitGrammar(tm, "the the first", 7, darkTheme)

	palette(tm, "Fix All Grammar Issues")
	tm.WaitFor("It was a good day.")
	tm.Press("ctrl+z")
	tm.WaitFor("It was an good day.")
	waitGrammar(tm, "an good day", 2, darkTheme)
	menu(t, tm, "Tools", "Fix All Grammar Issues")
	tm.WaitFor("This is the first sentence.")
	save(t, tm, "Rules.md", "This is the first sentence.\nIt was a good day.\n")
}

func TestGrammarRulesAllowCommandNamesAndTwoSpacesAfterASentence(t *testing.T) {
	t.Parallel()
	s := session{files: map[string]string{"R.md": "Done. npm will install it.  Then wait.   Three spaces. then lower.\n"}, open: "R.md"}
	s.config += rulesConfig
	tm := s.start(t)
	waitStatus(tm, "Grammar: basic")
	waitGrammar(tm, "then lower", 4, darkTheme)
	tm.Press("alt+p")
	tm.WaitFor("Grammar 2")
	screen := tm.WaitFor("Too many spaces after the sentence")
	if !undotted(screen, "npm will") || !undotted(screen, "it.  Then") {
		t.Fatalf("a command name or a double space after a sentence is flagged:\n%s", screen.Text())
	}
}
