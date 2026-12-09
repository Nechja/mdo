package e2e

import (
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestUJTemplateSaveHintExplainsQuestionsAndFolder(t *testing.T) {
	t.Parallel()
	dir := vaultWith(t, map[string]string{"Standup.md": "plain notes\n"})
	tm := start(t, launch{dir: dir, args: []string{"Standup.md"}, cols: 140, config: autosaveOff})
	tm.WaitFor("plain notes")
	qa2RunCommand(tm, "New from Template…")
	tm.WaitFor("No templates yet")
	qa2RunCommand(tm, "Save as Template…")
	tm.WaitFor("becomes a question")
	tm.WaitFor("folder:")
	tm.Press("enter")
	s := tm.WaitFor("Saved template templates/Standup.md")
	if strings.Contains(s.Text(), "No templates yet") {
		t.Fatalf("the stale no-templates toast is still up:\n%s", s.Text())
	}
	quit(t, tm)
}

func TestUJTemplateRecurringNoteGetsTheDate(t *testing.T) {
	t.Parallel()
	dir := vaultWith(t, map[string]string{
		"a.md":                  "alpha\n",
		"Templates/Ops Sync.md": "# Weekly Ops Sync\n\n- Wins:",
		"Weekly Ops Sync.md":    "# Weekly Ops Sync\n\nlast week\n",
	})
	tm := start(t, launch{dir: dir, args: []string{"a.md"}, cols: 120, config: autosaveOff})
	tm.WaitFor("alpha")
	answerTemplate(tm, "Ops Sync")
	name := "Weekly Ops Sync " + time.Now().Format("2006-01-02") + ".md"
	tm.WaitFor("Created " + name)
	expectFile(t, filepath.Join(dir, name), "# Weekly Ops Sync\n\n- Wins:\n")
	quit(t, tm)
}
