package e2e

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"mdoffice/e2e/rig"
	"mdoffice/internal/core/datefmt"
	"mdoffice/internal/core/settings"
)

func ujPaletteShows(t testing.TB, tm *rig.Term, query, label string) {
	t.Helper()
	tm.Press("ctrl+a")
	tm.Type(query)
	tm.WaitFor("⌕ " + query)
	tm.WaitFor(label)
}

func TestUJPaletteFindsCommandsByTheirOtherNames(t *testing.T) {
	t.Parallel()
	dir := vaultWith(t, map[string]string{"a.md": "alpha\n"})
	tm := start(t, launch{dir: dir, args: []string{"a.md"}, cols: 120, rows: 40, config: autosaveOff})
	tm.WaitFor("alpha")
	tm.Press("f1")
	tm.WaitFor("Type a command")
	for query, label := range map[string]string{
		"daily":             "File: Open Today's Note",
		"today":             "File: Open Today's Note",
		"count":             "Tools: Document Statistics",
		"goal":              "Tools: Document Statistics",
		"word cou":          "Tools: Document Statistics",
		"template":          "File: New from Template…",
		"invoice":           "File: New from Template…",
		"gallery":           "File: New from Template…",
		"new from template": "File: New from Template…",
		"vorlagen":          "File: New from Template…",
		"plantillas":        "File: New from Template…",
		"modèle":            "File: New from Template…",
		"duplica":           "File: Duplicate File",
		"copy fil":          "File: Duplicate File",
		"chart":             "Diagrams: Insert Diagram…",
		"theme":             "Format: Deck Style…",
	} {
		ujPaletteShows(t, tm, query, label)
	}
	ujPaletteShows(t, tm, "pie chart", "Diagrams: Insert Diagram…")
	tm.Press("enter")
	tm.WaitFor("What kind of diagram?")
	tm.Type("pie")
	tm.WaitFor("parts of a whole")
	tm.Press("enter")
	tm.WaitFor("pie title Budget")
	quit2(t, tm, dontSave)
}

func TestUJNewFromTemplateFillsTokens(t *testing.T) {
	t.Parallel()
	dir := vaultWith(t, map[string]string{
		"a.md":                 "alpha\n",
		"templates/Invoice.md": "# {{title}}\n\nDate: {{date}}\n",
		"templates/Letter.md":  "Dear,\n",
	})
	tm := start(t, launch{dir: dir, args: []string{"a.md"}, config: autosaveOff})
	tm.WaitFor("alpha")
	qa2RunCommand(tm, "New from Template…")
	tm.WaitFor("Letter")
	tm.Type("invo")
	tm.Press("enter")
	tm.WaitFor("New from Template · Invoice")
	tm.Type("ACME")
	tm.Press("enter")
	today := datefmt.Format(time.Now(), settings.DefaultDateFormat)
	tm.WaitFor("Date: " + today)
	tm.ExpectText("# ACME")
	rowContains(tm, tabRow, "ACME.md")
	if data, err := os.ReadFile(filepath.Join(dir, "templates", "Invoice.md")); err != nil || !strings.Contains(string(data), "{{date}}") {
		t.Fatalf("the template itself must stay untouched: %q %v", data, err)
	}
	quit(t, tm)
}

func TestUJNewFromTemplateWithoutTemplatesOfYourOwnOpensTheGallery(t *testing.T) {
	t.Parallel()
	dir := vaultWith(t, map[string]string{"a.md": "alpha\n"})
	tm := start(t, launch{dir: dir, args: []string{"a.md"}})
	tm.WaitFor("alpha")
	qa2RunCommand(tm, "New from Template…")
	s := tm.WaitFor(galleryPrompt)
	if !s.Contains("Meeting Notes") || s.Contains("No templates") {
		t.Fatalf("the gallery should offer the built-in templates:\n%s", s.Text())
	}
	tm.Press("esc")
	tm.WaitGone(galleryPrompt)
	quit(t, tm)
}

func TestUJDuplicateFileFromPaletteAndTree(t *testing.T) {
	t.Parallel()
	dir := vaultWith(t, map[string]string{"Plan.md": "the plan\n", "Notes.md": "notes\n"})
	tm := start(t, launch{dir: dir, args: []string{"Plan.md"}, config: autosaveOff})
	tm.WaitFor("the plan")
	qa2RunCommand(tm, "Duplicate File")
	tm.WaitFor("Duplicate As")
	tm.Press("enter")
	rowContains(tm, tabRow, "Plan copy.md")
	expectFile(t, filepath.Join(dir, "Plan copy.md"), "the plan\n")
	tm.Press("ctrl+pgup")
	rowContains(tm, statusRow(tm), "Plan.md")
	qa2RunCommand(tm, "Duplicate File")
	tm.WaitFor("Duplicate As")
	tm.Press("enter")
	rowContains(tm, tabRow, "Plan copy 2.md")
	expectFile(t, filepath.Join(dir, "Plan copy 2.md"), "the plan\n")

	rightClickTree(t, tm, "Notes.md")
	tm.ClickText("Duplicate File")
	tm.WaitFor("Duplicate As")
	tm.Press("enter")
	rowContains(tm, tabRow, "Notes copy.md")
	expectFile(t, filepath.Join(dir, "Notes copy.md"), "notes\n")
	quit(t, tm)
}

func TestUJDuplicateFileIsInTheFileMenu(t *testing.T) {
	t.Parallel()
	dir := vaultWith(t, map[string]string{"Plan.md": "the plan\n"})
	tm := start(t, launch{dir: dir, args: []string{"Plan.md"}})
	tm.WaitFor("the plan")
	tm.Press("alt+f")
	tm.WaitFor("Duplicate File")
	tm.WaitFor("Save as Template…")
	tm.Press("esc")
	quit(t, tm)
}

func TestUJSaveAsAddsMarkdownExtensionAndCtrlASelectsAll(t *testing.T) {
	t.Parallel()
	dir := vaultWith(t, map[string]string{"a.md": "alpha\n"})
	tm := start(t, launch{dir: dir, args: []string{"a.md"}, config: autosaveOff})
	tm.WaitFor("alpha")
	tm.Press("ctrl+n")
	rowContains(tm, tabRow, "Untitled-1")
	tm.Type("body")
	tm.Press("ctrl+s")
	tm.WaitFor("Save As")
	tm.Press("ctrl+a")
	tm.Type("plain")
	tm.Press("enter")
	tm.ExpectText("Saved plain.md")
	expectFile(t, filepath.Join(dir, "plain.md"), "body\n")
	expectNoFile(t, filepath.Join(dir, "plain"))
	quit(t, tm)
}

func TestUJCtrlASelectsAllInFind(t *testing.T) {
	t.Parallel()
	dir := vaultWith(t, map[string]string{"a.md": "alpha beta\n"})
	tm := start(t, launch{dir: dir, args: []string{"a.md"}})
	tm.WaitFor("alpha")
	tm.Press("ctrl+f")
	tm.Type("zzz")
	tm.WaitFor("zzz")
	tm.Press("ctrl+a")
	tm.Type("beta")
	tm.WaitFor("beta")
	tm.ExpectNoText("zzz")
	tm.Press("esc")
	quit(t, tm)
}

func TestUJToastsStayOffAPresentation(t *testing.T) {
	t.Parallel()
	dir := vaultWith(t, map[string]string{"talk.md": "# One\n\nfirst\n\n---\n\n# Two\n\nsecond\n"})
	tm := start(t, launch{cmd: pluginBinary, dir: dir, args: []string{"talk.md"}, config: autosaveOff})
	tm.WaitFor("first")
	qa2RunCommand(tm, "Show Every Toast Level")
	tm.WaitFor("Error toast")
	qa2RunCommand(tm, "Present from First Slide")
	s := tm.WaitFor("1 / 2")
	if s.Contains("toast") {
		t.Fatalf("toasts draw over the presentation:\n%s", s.Text())
	}
	tm.Press("esc")
	tm.WaitGone("1 / 2")
	quit(t, tm)
}

func TestUJFinishedCheckToastExpires(t *testing.T) {
	t.Parallel()
	dir := vaultWith(t, map[string]string{"a.md": "hello world\n"})
	tm := start(t, launch{dir: dir, args: []string{"a.md"}, config: autosaveOff})
	tm.WaitFor("hello world")
	tm.WaitFor("Spelling: OK")
	qa2RunCommand(tm, "Check Spelling…")
	tm.WaitFor("No spelling problems found")
	tm.Press("f12")
	tm.WaitFor("Save As")
	time.Sleep(4 * time.Second)
	tm.ExpectNoText("No spelling problems found")
	tm.Press("esc")
	tm.WaitGone("Save As")
	qa2RunCommand(tm, "Check Spelling…")
	tm.WaitFor("No spelling problems found")
	qa2RunCommand(tm, "Export…")
	tm.WaitFor("Export a.md")
	time.Sleep(4 * time.Second)
	tm.ExpectNoText("No spelling problems found")
	tm.Press("esc")
	quit(t, tm)
}

func TestUJCtrlQQuitsFromAModalChooser(t *testing.T) {
	t.Parallel()
	dir := vaultWith(t, map[string]string{"a.md": "alpha\n"})
	tm := start(t, launch{dir: dir, args: []string{"a.md"}})
	tm.WaitFor("alpha")
	qa2RunCommand(tm, "Export…")
	tm.WaitFor("Export a.md")
	tm.Press("ctrl+q")
	if code := tm.WaitExit(); code != 0 {
		t.Fatalf("exit code %d", code)
	}
}

func TestUJCtrlQFromAModalStillAsksAboutUnsavedWork(t *testing.T) {
	t.Parallel()
	dir := vaultWith(t, map[string]string{"a.md": "alpha\n"})
	tm := start(t, launch{dir: dir, args: []string{"a.md"}, config: autosaveOff})
	tm.WaitFor("alpha")
	tm.Type("x")
	rowContains(tm, tabRow, "a.md "+dirtyGlyph)
	qa2RunCommand(tm, "Export…")
	tm.WaitFor("Export a.md")
	tm.Press("ctrl+q")
	tm.WaitFor("Unsaved changes")
	tm.ExpectNoText("Export a.md")
	tm.ClickText(dontSave)
	if code := tm.WaitExit(); code != 0 {
		t.Fatalf("exit code %d", code)
	}
}
