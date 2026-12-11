package e2e

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestUJTemplateOpenTasksAreFilledFromTheDailyNotes(t *testing.T) {
	t.Parallel()
	yesterday := time.Now().AddDate(0, 0, -1).Format("2006-01-02")
	dir := vaultWith(t, map[string]string{
		"a.md":                         "alpha\n",
		"journal/" + yesterday + ".md": "# Yesterday\n\n- [ ] call the mill\n- [x] paid rent\n- [ ] order flour\n",
		"Templates/Weekly.md":          "# Weekly Review\n\nStill open:\n{{open_tasks}}\nNext:\n",
	})
	tm := start(t, launch{dir: dir, args: []string{"a.md"}, cols: 120, rows: 40, config: autosaveOff})
	tm.WaitFor("alpha")
	answerTemplate(tm, "Weekly")
	s := tm.WaitFor("- [ ] order flour")
	if s.Contains("{{open_tasks}}") || s.Contains("paid rent") || !s.Contains("- [ ] call the mill") {
		t.Fatalf("open tasks were not filled in:\n%s", s.Text())
	}
	data, err := os.ReadFile(filepath.Join(dir, "journal", yesterday+".md"))
	if err != nil || strings.Contains(string(data), "[>]") {
		t.Fatalf("the daily note was changed by a template: %q %v", data, err)
	}
	quit(t, tm)
}

func TestUJNewFromTemplateWithNoTemplatesOfYourOwnHoldsTyping(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		files map[string]string
		shown string
	}{
		{map[string]string{"a.md": "alpha\n"}, galleryPrompt},
		{map[string]string{"a.md": "alpha\n", "Vorlagen/Brief.md": "# {{titel}}\n\nAn {{empfänger}}\n", "Vorlagen/Notiz.md": "# {{titel}}\n\n{{date}}\n"}, "Use Vorlagen/ as your templates?"},
	} {
		dir := vaultWith(t, c.files)
		tm := start(t, launch{dir: dir, args: []string{"a.md"}, cols: 120, config: autosaveOff})
		tm.WaitFor("alpha")
		qa2RunCommand(tm, "New from Template…")
		tm.WaitFor(c.shown)
		tm.Type("zq")
		tm.Press("esc")
		tm.WaitGone("─ New from Template ─")
		if s := tm.Screen(); s.Contains("zq") {
			t.Fatalf("typing fell through into the note:\n%s", s.Text())
		}
		expectFile(t, filepath.Join(dir, "a.md"), "alpha\n")
		quit(t, tm)
	}
}
