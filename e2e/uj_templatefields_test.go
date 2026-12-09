package e2e

import (
	"os"
	"path/filepath"
	"testing"

	"mdoffice/e2e/rig"
)

const meetingTemplate = "---\nfolder: clients\n---\n# {{title}}\n\nClient: {{client}}\nProject: {{project}}\n\n{{cursor}}\n"

func answerTemplate(tm *rig.Term, template string, answers ...string) {
	qa2RunCommand(tm, "New from Template…")
	tm.WaitFor("Templates/" + template + ".md")
	tm.Press("enter")
	for _, answer := range answers {
		tm.WaitFor("for the new " + template + " note")
		tm.Type(answer)
		tm.Press("enter")
	}
}

func TestUJTemplateAsksForEveryFieldAndSavesInItsFolder(t *testing.T) {
	t.Parallel()
	dir := vaultWith(t, map[string]string{"a.md": "alpha\n", "Templates/Meeting.md": meetingTemplate})
	tm := start(t, launch{dir: dir, args: []string{"a.md"}, cols: 120, rows: 40})
	tm.WaitFor("alpha")
	answerTemplate(tm, "Meeting", "Kickoff", "Acme", "Roof")
	tm.WaitFor("Client: Acme")
	tm.WaitFor("Created clients/Kickoff.md")
	expectFile(t, filepath.Join(dir, "clients", "Kickoff.md"), "# Kickoff\n\nClient: Acme\nProject: Roof\n\n\n")
	tm.Type("notes")
	waitFileContains(t, filepath.Join(dir, "clients", "Kickoff.md"), "notes")

	answerTemplate(tm, "Meeting", "Follow-up")
	tm.WaitFor("Client for the new Meeting note. Recent: Acme (Tab).")
	tm.Press("tab")
	tm.Press("enter")
	tm.WaitFor("Project for the new Meeting note")
	tm.Press("enter")
	tm.WaitFor("Created clients/Follow-up.md")
	expectFile(t, filepath.Join(dir, "clients", "Follow-up.md"), "# Follow-up\n\nClient: Acme\nProject: \n\n\n")
	quit(t, tm)
}

func TestUJTemplateNotesGoWhereTheLastOneWent(t *testing.T) {
	t.Parallel()
	dir := vaultWith(t, map[string]string{"a.md": "alpha\n", "Templates/Invoice.md": "# {{title}}\n\nAmount:\n"})
	tm := start(t, launch{dir: dir, args: []string{"a.md"}, cols: 120, rows: 40})
	tm.WaitFor("alpha")
	answerTemplate(tm, "Invoice", "March")
	tm.WaitFor("Created March.md")
	tm.Press("f12")
	tm.WaitFor("Save As")
	tm.Press("ctrl+a")
	tm.Type("billing/March.md")
	tm.Press("enter")
	tm.WaitGone("Save As")
	waitFileContains(t, filepath.Join(dir, "billing", "March.md"), "# March")
	answerTemplate(tm, "Invoice", "April")
	tm.WaitFor("Created billing/April.md")
	if _, err := os.Stat(filepath.Join(dir, "billing", "April.md")); err != nil {
		t.Fatal(err)
	}
	quit(t, tm)
}

func TestUJSaveAsTemplateTurnsTheHeadingIntoTheTitle(t *testing.T) {
	t.Parallel()
	dir := vaultWith(t, map[string]string{"Weekly Sync.md": "# Weekly Sync\n\n- Wins:\n"})
	tm := start(t, launch{dir: dir, args: []string{"Weekly Sync.md"}})
	tm.WaitFor("Wins:")
	tm.Press("f10")
	tm.WaitFor("New from Template…")
	tm.WaitFor("Save as Template…")
	tm.WaitFor("Quit")
	tm.ClickText("Save as Template…")
	tm.WaitFor("Template name")
	tm.Press("enter")
	tm.WaitFor("Use the heading \"Weekly Sync\" as the title?")
	tm.Press("enter")
	tm.WaitFor("Saved template templates/Weekly Sync.md")
	expectFile(t, filepath.Join(dir, "templates", "Weekly Sync.md"), "# {{title}}\n\n- Wins:\n")
	quit(t, tm)
}
