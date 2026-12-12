package proofing

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"mdoffice/e2e/harness"
	"mdoffice/e2e/rig"
	"mdoffice/internal/core/theme"
)

const typoNote = "---\ntitle: Tset frontmatter\n---\n\n# Spelling\n\nThis is teh first line with a mispeled word.\nInline `teh code` and a [linkk text](https://exmaple.com/teh) here.\n\n```\nteh inside a fence\n```\n\nVisit https://exmaple.org/teh or [[Tehwiki]] and #tehtag today.\nAnother teh at the end.\n"

func typos(t testing.TB, s session) *rig.Term {
	t.Helper()
	if s.files == nil {
		s.files = map[string]string{"Typos.md": typoNote}
		s.open = "Typos.md"
	}
	tm := s.start(t)
	tm.WaitFor("# Spelling")
	return tm
}

func TestSpellSquigglesOnlyInProse(t *testing.T) {
	t.Parallel()
	tm := typos(t, session{})
	s := waitSquiggle(tm, "teh first", 3, darkTheme)
	tm.SnapshotPNG("squiggles")
	for anchor, width := range map[string]int{"mispeled word": 8, "linkk text": 5, "teh at the end": 3} {
		if !marked(s, anchor, width, rig.UnderlineCurly, spellingColour(darkTheme)) {
			t.Errorf("%q has no curly underline in the spelling colour", anchor)
		}
	}
	for _, anchor := range []string{"Tset frontmatter", "teh code", "exmaple.com/teh", "teh inside a fence", "exmaple.org/teh", "Tehwiki", "tehtag", "This is", "first line with a"} {
		if !plain(s, anchor) {
			t.Errorf("%q is squiggled but is not misspelled prose", anchor)
		}
	}
	waitStatus(tm, "Spelling: 4")
	waitStatus(tm, "en_US")
	harness.Quit(t, tm)
}

func TestSpellLightThemeUsesItsOwnSpellingColour(t *testing.T) {
	t.Parallel()
	tm := typos(t, session{theme: lightTheme})
	waitSquiggle(tm, "teh first", 3, lightTheme)
	tm.SnapshotPNG("light")
	if spellingColour(lightTheme) == spellingColour(darkTheme) {
		t.Fatalf("the light and dark themes share a spelling colour; the test cannot tell them apart")
	}
	harness.Quit(t, tm)
}

func TestSpellDoesNotFlagTheWordBeingTyped(t *testing.T) {
	t.Parallel()
	tm := session{files: map[string]string{"Draft.md": "\n"}, open: "Draft.md"}.start(t)
	waitStatus(tm, "Spelling: OK")
	tm.Type("A wrod")
	tm.WaitFor("A wrod")
	s := tm.WaitStable(settle)
	if !plain(s, "wrod") {
		t.Fatalf("the word under the cursor is flagged while it is still being typed")
	}
	if !strings.Contains(statusLine(s), "Spelling: OK") {
		t.Fatalf("the count includes the word being typed: %q", statusLine(s))
	}
	tm.Type(" ")
	waitSquiggle(tm, "wrod", 4, darkTheme)
	waitStatus(tm, "Spelling: 1")

	tm.Type("is baad")
	tm.Press("left", "left")
	s = tm.WaitStable(settle)
	if !plain(s, "baad") {
		t.Fatalf("moving inside the word being typed flagged it")
	}
	tm.Press("backspace")
	tm.WaitFor("is bad")
	tm.Type("a")
	tm.Press("home")
	waitSquiggle(tm, "baad", 4, darkTheme)
	waitStatus(tm, "Spelling: 2")

	tm.Press("end")
	s = tm.WaitStable(settle)
	if !marked(s, "baad", 4, rig.UnderlineCurly, spellingColour(darkTheme)) {
		t.Fatalf("returning to a finished word hid its squiggle")
	}
	tm.Press("backspace", "backspace")
	tm.Type("d")
	tm.Press("home")
	waitPlain(tm, "is bad")
	waitStatus(tm, "Spelling: 1")
}

func TestSpellQuickFixByMouse(t *testing.T) {
	t.Parallel()
	tm := typos(t, session{})
	s := waitSquiggle(tm, "teh first", 3, darkTheme)
	x, y := find(t, s, "teh first")
	tm.RightClick(x+1, y)
	s = tm.WaitFor("Add to Dictionary")
	tm.SnapshotPNG("context-menu")
	menuX, addY := find(t, s, "Add to Dictionary")
	menuY := firstMenuRow(t, s, menuX, addY)
	if got := textAt(s, menuX, menuY, 4); got != "the " {
		t.Fatalf("the first menu row starts with %q; want the suggestion “the”", got)
	}
	if !s.Cell(menuX, menuY).Bold || s.Cell(menuX, addY).Bold {
		t.Fatalf("suggestions should be bold and the other items regular")
	}
	_, cutY := find(t, s, "Select All")
	if !(menuY < addY && addY < cutY) {
		t.Fatalf("suggestions (row %d) should lead the menu, before Add to Dictionary (row %d) and the edit items (row %d)", menuY, addY, cutY)
	}
	find(t, s, "Ignore All")
	tm.Click(menuX, menuY)
	tm.WaitFor("This is the first line")
	waitStatus(tm, "Spelling: 3")
	tm.Press("ctrl+z")
	tm.WaitFor("This is teh first line")
	waitSquiggle(tm, "teh first", 3, darkTheme)
	tm.Press("ctrl+y")
	tm.WaitFor("This is the first line")
	save(t, tm, "Typos.md", "This is the first line with a mispeled word.\n")

	x, y = find(t, tm.Screen(), "first line")
	tm.RightClick(x, y)
	tm.WaitFor("Select All")
	tm.ExpectNoText("Add to Dictionary")
	tm.Press("esc")
	tm.WaitGone("Select All")
	harness.Quit(t, tm)
}

func quickFixAtWord(t *testing.T, keyboard rig.Keyboard, key string) {
	tm := typos(t, session{keyboard: keyboard})
	s := waitSquiggle(tm, "mispeled word", 8, darkTheme)
	wordX, wordY := find(t, s, "mispeled word")
	tm.Click(wordX+4, wordY)
	tm.WaitFor("Ln 7, Col 35")
	tm.Press(key)
	s = tm.WaitFor("Add to Dictionary")
	tm.SnapshotPNG("quick-fix")
	menuX, addY := find(t, s, "Add to Dictionary")
	if s.Cell(menuX-3, wordY+1).Content != "╭" {
		t.Fatalf("the menu text starts at column %d; want it right under the word at (%d,%d):\n%s", menuX, wordX, wordY, s.Text())
	}
	if !s.Cell(menuX, firstMenuRow(t, s, menuX, addY)).Bold {
		t.Fatalf("the first suggestion is not bold")
	}
	tm.Press("down", "down", "down", "enter")
	tm.WaitFor("with a misspelled word.")
	tm.Press("ctrl+z")
	tm.WaitFor("with a mispeled word.")

	tm.Press(key)
	tm.WaitFor("Add to Dictionary")
	tm.Press("esc")
	tm.WaitGone("Add to Dictionary")
	tm.ExpectText("with a mispeled word.")

	tm.Press("ctrl+home", key)
	waitStatus(tm, "No spelling or grammar problem at the cursor")
}

func TestSpellQuickFixByKeyboard(t *testing.T) {
	t.Parallel()
	quickFixAtWord(t, rig.KeyboardLegacy, "alt+j")
}

func TestSpellQuickFixWithCtrlPeriodOnKitty(t *testing.T) {
	t.Parallel()
	quickFixAtWord(t, rig.KeyboardKitty, "ctrl+.")
}

func dictionaryFile(tm *rig.Term) string { return filepath.Join(tm.ConfigDir(), "dictionary.txt") }

func TestSpellAddToDictionaryPersistsAcrossRestart(t *testing.T) {
	t.Parallel()
	home, dir := t.TempDir(), t.TempDir()
	tm := typos(t, session{home: home, dir: dir})
	s := waitSquiggle(tm, "teh first", 3, darkTheme)
	waitSquiggle(tm, "teh at the end", 3, darkTheme)
	x, y := find(t, s, "teh first")
	tm.RightClick(x, y)
	tm.WaitFor("Add to Dictionary")
	tm.ClickText("Add to Dictionary")
	waitPlain(tm, "teh first")
	waitPlain(tm, "teh at the end")
	waitStatus(tm, "Spelling: 2")
	waitFile(t, tm, dictionaryFile(tm), "teh\n")
	harness.Quit(t, tm)

	tm = session{home: home, dir: dir, open: "Typos.md"}.start(t)
	tm.WaitFor("# Spelling")
	s = waitSquiggle(tm, "mispeled word", 8, darkTheme)
	if !plain(s, "teh first") {
		t.Fatalf("the dictionary word is flagged again after a restart")
	}

	palette(tm, "Manage Dictionary")
	tm.WaitFor("Pick a word to remove")
	tm.SnapshotPNG("manage-dictionary")
	tm.ExpectText("teh")
	tm.Press("enter")
	waitSquiggle(tm, "teh first", 3, darkTheme)
	waitStatus(tm, "Spelling: 4")
	tm.WaitForFunc("the word to leave dictionary.txt", func(*rig.Screen) bool {
		data, err := os.ReadFile(dictionaryFile(tm))
		return err == nil && !strings.Contains(string(data), "teh")
	})

	palette(tm, "Manage Dictionary")
	tm.WaitFor("No words")
	tm.Press("esc")
	tm.WaitGone("No words")
	harness.Quit(t, tm)
}

func TestSpellIgnoreAllLastsForTheSession(t *testing.T) {
	t.Parallel()
	home, dir := t.TempDir(), t.TempDir()
	tm := typos(t, session{home: home, dir: dir})
	waitSquiggle(tm, "teh at the end", 3, darkTheme)
	tm.Press("ctrl+end", "up", "ctrl+right", "ctrl+right", "alt+j")
	tm.WaitFor("Ignore All")
	tm.Press("down", "down", "down", "down", "down", "down", "down")
	tm.ClickText("Ignore All")
	waitPlain(tm, "teh first")
	waitPlain(tm, "teh at the end")
	waitStatus(tm, "Spelling: 2")
	if data, err := os.ReadFile(dictionaryFile(tm)); err == nil && strings.Contains(string(data), "teh") {
		t.Fatalf("Ignore All wrote to the dictionary: %q", data)
	}
	harness.Quit(t, tm)

	tm = session{home: home, dir: dir, open: "Typos.md"}.start(t)
	tm.WaitFor("# Spelling")
	waitSquiggle(tm, "teh first", 3, darkTheme)
}

func TestSpellLanguageSwitch(t *testing.T) {
	t.Parallel()
	tm := session{files: map[string]string{"Lang.md": "# Language\n\nThe colour is fine.\nThe color is fine.\n"}, open: "Lang.md"}.start(t)
	tm.WaitFor("# Language")
	s := waitSquiggle(tm, "colour is", 6, darkTheme)
	if !plain(s, "color is") {
		t.Fatalf("“color” is flagged in en_US")
	}
	palette(tm, "Spelling Language")
	tm.WaitFor("English (UK)")
	tm.SnapshotPNG("language-picker")
	tm.ClickText("English (UK)")
	s = waitSquiggle(tm, "color is", 5, darkTheme)
	if !plain(s, "colour is") {
		t.Fatalf("“colour” is flagged in en_GB")
	}
	waitStatus(tm, "en_GB")
	waitFile(t, tm, configFile(tm), `language = "en_GB"`)

	x, _ := find(t, tm.Screen(), "en_GB")
	_, rows := tm.Screen().Size()
	tm.Click(x+1, rows-1)
	tm.WaitFor("English (US)")
	tm.Press("esc")
	tm.WaitGone("English (US)")
	waitStatus(tm, "en_GB")
	tm.Click(x+1, rows-1)
	tm.WaitFor("English (US)")
	tm.Type("US")
	tm.Press("enter")
	waitSquiggle(tm, "colour is", 6, darkTheme)
	waitPlain(tm, "color is")
	waitFile(t, tm, configFile(tm), `language = "en_US"`)
	harness.Quit(t, tm)
}

func TestSpellToggleOffClearsEverything(t *testing.T) {
	t.Parallel()
	tm := typos(t, session{})
	waitSquiggle(tm, "teh first", 3, darkTheme)
	menu(t, tm, "Tools", "Check Spelling as You Type")
	waitPlain(tm, "teh first")
	s := tm.WaitForFunc("the spelling segments to leave the status bar", func(s *rig.Screen) bool {
		return !strings.Contains(statusLine(s), "Spelling") && !strings.Contains(statusLine(s), "en_US")
	})
	for _, anchor := range []string{"mispeled word", "linkk text", "teh at the end"} {
		if !plain(s, anchor) {
			t.Errorf("%q is still squiggled with spellcheck off", anchor)
		}
	}
	waitFile(t, tm, configFile(tm), "[spell]\nenabled = false")
	tm.Press("f7")
	waitStatus(tm, "No spelling or grammar problems")
	x, y := find(t, tm.Screen(), "teh first")
	tm.RightClick(x, y)
	tm.WaitFor("Select All")
	tm.ExpectNoText("Add to Dictionary")
	tm.Press("esc")

	palette(tm, "Check Spelling as You Type")
	waitSquiggle(tm, "teh first", 3, darkTheme)
	waitStatus(tm, "Spelling: 4")
	waitFile(t, tm, configFile(tm), "[spell]\nenabled = true")
	harness.Quit(t, tm)
}

func TestSpellHoverByMouseAndKeyboard(t *testing.T) {
	t.Parallel()
	tm := typos(t, session{})
	s := waitSquiggle(tm, "teh first", 3, darkTheme)
	x, y := find(t, s, "teh first")
	tm.MouseMove(x+1, y)
	tm.WaitFor("“teh” is not in the dictionary")
	tm.SnapshotPNG("hover")
	tm.ExpectText("Suggestion: the")
	tooltip := rgb(themed(darkTheme).Style(theme.Tooltip).BG)
	tm.ExpectStyleAt("is not in the dictionary", func(c rig.Cell) bool { return c.Bg == tooltip })
	tm.MouseMove(x+50, y+10)
	tm.WaitGone("is not in the dictionary")
	tm.Click(x+1, y)
	tm.Press("alt+k")
	tm.WaitFor("“teh” is not in the dictionary")
	tm.Press("right")
	tm.WaitGone("is not in the dictionary")
}
