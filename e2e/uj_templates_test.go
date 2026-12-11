package e2e

import (
	"path/filepath"
	"testing"
	"time"
)

func TestUJTemplateAsksForTitleAndPlacesTheCaret(t *testing.T) {
	t.Parallel()
	dir := vaultWith(t, map[string]string{
		"a.md":                     "alpha\n",
		"Templates/Lesson Plan.md": "# {{title}} Lesson Plan\n\nWritten {{date:DD.MM.YYYY}} on {{date:dddd}}\n\nGoal: {{cursor}}\n",
	})
	tm := start(t, launch{dir: dir, args: []string{"a.md"}, cols: 120, rows: 40, config: autosaveOff})
	tm.WaitFor("alpha")
	qa2RunCommand(tm, "New from Template…")
	tm.WaitFor("Lesson Plan")
	tm.Press("enter")
	tm.WaitFor("New from Template · Lesson Plan")
	tm.Type("Fractions")
	tm.Press("enter")
	now := time.Now()
	tm.WaitFor("# Fractions Lesson Plan")
	tm.WaitFor("Written " + now.Format("02.01.2006") + " on " + now.Format("Monday"))
	tm.Type("halves")
	tm.WaitFor("Goal: halves")
	tm.WaitFor("Fractions Lesson Plan.md ")
	expectFile(t, filepath.Join(dir, "Fractions Lesson Plan.md"), "# Fractions Lesson Plan\n\nWritten "+now.Format("02.01.2006")+" on "+now.Format("Monday")+"\n\nGoal: \n")
	quit2(t, tm, dontSave)
}

func TestUJSaveAsTemplateAddsItToTheTemplatesFolder(t *testing.T) {
	t.Parallel()
	dir := vaultWith(t, map[string]string{"Standup.md": "# {{title}}\n\n- Yesterday:\n"})
	tm := start(t, launch{dir: dir, args: []string{"Standup.md"}, config: autosaveOff})
	tm.WaitFor("Yesterday:")
	qa2RunCommand(tm, "Save as Template…")
	tm.WaitFor("Save as Template")
	tm.Press("enter")
	tm.WaitFor("Saved template templates/Standup.md")
	expectFile(t, filepath.Join(dir, "templates", "Standup.md"), "# {{title}}\n\n- Yesterday:\n")
	qa2RunCommand(tm, "New from Template…")
	tm.WaitFor("templates/Standup.md")
	tm.Press("esc")
	quit(t, tm)
}

func TestUJWelcomeOffersNewFromTemplate(t *testing.T) {
	t.Parallel()
	tm := start(t, launch{})
	tm.WaitFor("Start")
	tm.ClickText("New from Template…")
	tm.WaitFor(galleryPrompt)
	galleryChoose(tm, "meeting", "Meeting Notes")
	tm.WaitFor("New from Template · Meeting Notes")
	tm.Type("Trail Crew")
	tm.Press("enter")
	tm.WaitFor("Created Trail Crew.md")
	tm.WaitFor("# Trail Crew")
	quit(t, tm)
}
