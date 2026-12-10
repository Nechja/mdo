package e2e

import "testing"

func TestUJPromptsSpeakPlainly(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	writeFile(t, dir+"/notes.md", "# Notes\n\nPlain words.\n")
	tm := start(t, launch{dir: dir, args: []string{"notes.md"}, cols: 140, rows: 40})
	tm.WaitFor("Plain words.")
	tm.Press("f1")
	tm.WaitFor(palettePrompt)
	tm.Type("Save as Template")
	tm.WaitFor("File: Save as Template…")
	tm.Press("enter")
	s := tm.WaitFor("Template name")
	if s.Contains("front matter") {
		t.Errorf("the template prompt says front matter:\n%s", s.Text())
	}
	tm.Press("esc")
	tm.WaitGone("Template name")
	tm.Press("ctrl+o")
	s = tm.WaitFor("Tab completes")
	if s.Contains("relative to") {
		t.Errorf("the open prompt says relative to:\n%s", s.Text())
	}
}
