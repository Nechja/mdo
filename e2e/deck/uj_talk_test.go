package deck

import (
	"strings"
	"testing"

	"mdoffice/e2e/harness"
)

func TestUJTalkLengthIsOnlyOfferedInDecks(t *testing.T) {
	t.Parallel()
	tm := start(t, launch{cols: 120, rows: 36, files: map[string]string{"notes.md": "# Talk notes\n\nWhat to say.\n\n## Question\n\nWhy?\n\n## Next steps\n\nMore.\n"}})
	tm.WaitFor("# Talk notes")
	tm.Press("f1")
	tm.WaitFor("Type a command")
	tm.Type("talk length")
	tm.WaitFor("⌕ talk length")
	s := tm.WaitGone("Deck: New Slide")
	if s.Contains("Set Talk Length") {
		t.Fatalf("a plain note offers Set Talk Length:\n%s", s.Text())
	}
	tm.Press("esc")
	tm.WaitGone("Type a command")
	if got := harness.ReadFile(t, tm.Dir()+"/notes.md"); strings.Contains(got, "duration") {
		t.Fatalf("the note changed: %q", got)
	}
	quit(t, tm)
}

func TestUJTalkLengthNeedsAClearDeck(t *testing.T) {
	t.Parallel()
	for name, text := range map[string]string{
		"one rule":          "# Notes\n\nIntro.\n\n---\n\n## Later\n\nMore.\n",
		"two titled slides": "# One\n\nalpha\n\n---\n\n## Two\n\nbeta\n",
	} {
		tm := start(t, launch{cols: 120, rows: 36, files: map[string]string{"notes.md": text}})
		tm.WaitFor("## ")
		tm.Press("f1")
		tm.WaitFor("Type a command")
		tm.Type("talk length")
		tm.WaitFor("⌕ talk length")
		if s := tm.WaitStable(300e6); s.Contains("Set Talk Length") {
			t.Errorf("%s offers Set Talk Length:\n%s", name, s.Text())
		}
		tm.Press("esc")
		tm.WaitGone("Type a command")
		quit(t, tm)
	}
	tm := start(t, launch{cols: 120, rows: 36, files: map[string]string{"talk.md": "---\ndeck: true\n---\n# One\n\n---\n\n## Two\n"}})
	tm.WaitFor("# One")
	runPalette(tm, "talk length", "Set Talk Length…")
	tm.WaitFor("Talk length in minutes")
	quit(t, tm)
}
