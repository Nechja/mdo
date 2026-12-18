package e2e

import (
	"testing"

	"mdoffice/e2e/harness"
)

func TestVoiceMenuPaletteAndPreferences(t *testing.T) {
	t.Parallel()
	dir := vaultWith(t, map[string]string{"note.md": "# Hello\n\nSome text to read.\n"})
	tm := start(t, launch{dir: dir, args: []string{"note.md"}, cols: 120, rows: 36})
	tm.WaitFor("Some text to read.")

	harness.ClickMenu(t, tm, "Tools")
	harness.ClickMenuItem(t, tm, "Voice")
	s := tm.WaitFor("Summarize Screen")
	for _, item := range []string{"Toggle Dictation", "Read Aloud", "Read Screen", "Summarize Screen", "Summarize Screen (Detailed)", "Where Am I?", "Stop Speaking"} {
		if !s.Contains(item) {
			t.Fatalf("Tools > Voice submenu missing %q:\n%s", item, s.Text())
		}
	}
	tm.Press("esc", "esc")
	menuClosed(tm)

	tm.Press("f1")
	tm.WaitFor("Type a command")
	tm.Type("Summarize Screen")
	tm.WaitFor("Tools: Summarize Screen")
	tm.Press("ctrl+a")
	tm.Type("Toggle Dictation")
	tm.WaitFor("Tools: Toggle Dictation")
	tm.Press("esc")
	tm.WaitGone("Type a command")

	harness.ClickMenu(t, tm, "Preferences")
	harness.ClickMenuItem(t, tm, "Preferences…")
	tm.WaitFor("Search settings, shortcuts and plugins")
	tm.ClickText("Voice")
	s = tm.WaitFor("Transcription URL")
	if !s.Contains("Speech engine") {
		t.Fatalf("Voice preferences page missing Speech engine:\n%s", s.Text())
	}
	tm.Press("esc")
	quit(t, tm)
}
