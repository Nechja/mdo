package proofing

import (
	"testing"
)

const localeNote = "# Locale\n\nThe colours are fine.\nThe colors are fine.\n"

func TestQA5ABritishLocaleChecksBritishSpellingByDefault(t *testing.T) {
	t.Parallel()
	tm := session{files: map[string]string{"L.md": localeNote}, open: "L.md", env: []string{"LC_ALL=", "LANG=en_GB.UTF-8"}}.start(t)
	tm.WaitFor("# Locale")
	waitSquiggle(tm, "colors are", 6, darkTheme)
	waitPlain(tm, "colours are")
	waitStatus(tm, "en_GB")
	palette(tm, "Spelling Language")
	tm.WaitFor("Automatic · English (UK)")
	tm.Press("esc")
	tm.WaitGone("Automatic · English (UK)")
	palette(tm, "Preferences")
	tm.WaitFor("Appearance")
	tm.ClickText("Spelling")
	tm.WaitFor("Automatic · English (UK)")
}

func TestQA5AnAmericanLocaleChecksAmericanSpellingByDefault(t *testing.T) {
	t.Parallel()
	tm := session{files: map[string]string{"L.md": localeNote}, open: "L.md", env: []string{"LC_ALL=en_US.UTF-8"}}.start(t)
	tm.WaitFor("# Locale")
	waitSquiggle(tm, "colours are", 7, darkTheme)
	waitPlain(tm, "colors are")
	waitStatus(tm, "en_US")
}

func TestQA5AnUnknownLocaleAcceptsBothSpellings(t *testing.T) {
	t.Parallel()
	tm := session{files: map[string]string{"L.md": localeNote + "\nA mispeled word.\n"}, open: "L.md", env: []string{"LC_ALL=C.UTF-8", "LANG=C.UTF-8"}}.start(t)
	tm.WaitFor("# Locale")
	waitSquiggle(tm, "mispeled word", 8, darkTheme)
	waitPlain(tm, "colours are")
	waitPlain(tm, "colors are")
	waitStatus(tm, "Spelling: 1")
}

func TestQA5AnExplicitLanguageWinsOverTheLocale(t *testing.T) {
	t.Parallel()
	tm := session{files: map[string]string{"L.md": localeNote}, open: "L.md", env: []string{"LC_ALL=en_GB.UTF-8"}, config: "[spell]\nlanguage = \"en_US\"\n"}.start(t)
	tm.WaitFor("# Locale")
	waitSquiggle(tm, "colours are", 7, darkTheme)
	waitPlain(tm, "colors are")
	waitStatus(tm, "en_US")
	palette(tm, "Spelling Language")
	tm.WaitFor("Automatic · English (UK)")
	tm.Type("Automatic")
	tm.Press("enter")
	waitSquiggle(tm, "colors are", 6, darkTheme)
	waitPlain(tm, "colours are")
	waitFile(t, tm, configFile(tm), `language = "auto"`)
}
