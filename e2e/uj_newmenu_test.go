package e2e

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"mdoffice/e2e/rig"
	"mdoffice/internal/core/templates"
)

const galleryPrompt = "Pick a template, or type to find one"

func builtinBody(t testing.TB, id string) string {
	t.Helper()
	tp, ok := templates.Builtin(id)
	if !ok {
		t.Fatalf("no built-in %s", id)
	}
	return tp.Body
}

func builtinSource(t testing.TB, id string) string {
	t.Helper()
	tp, ok := templates.Builtin(id)
	if !ok {
		t.Fatalf("no built-in %s", id)
	}
	return tp.Source
}

func openGalleryFromMenu(t testing.TB, tm *rig.Term) {
	t.Helper()
	tm.Press("alt+f")
	menuTitleOpen(t, tm, "File")
	menuSelected(tm, "New")
	tm.Press("right")
	menuSelected(tm, "Note")
	menuGoTo(t, tm, "From Template…")
	tm.Press("enter")
	tm.WaitFor(galleryPrompt)
}

func galleryChoose(tm *rig.Term, query, label string) {
	tm.Type(query)
	tm.WaitForFunc("the gallery to offer "+label, func(s *rig.Screen) bool {
		_, y, ok := s.Find(label)
		return ok && !strings.Contains(s.Line(y), galleryPrompt)
	})
	tm.Press("enter")
}

func today() string { return time.Now().Format("2006-01-02") }

func noMdo(t testing.TB, dir string) {
	t.Helper()
	err := filepath.WalkDir(dir, func(p string, d os.DirEntry, err error) error {
		if err == nil && strings.EqualFold(d.Name(), ".mdo") {
			t.Errorf("%s was written", p)
		}
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
}

func TestUJGalleryMakesANoteFromTheMeetingTemplateBesideTheOpenNote(t *testing.T) {
	t.Parallel()
	dir := vaultWith(t, map[string]string{"club/Ideas.md": "# Ideas\n"})
	tm := start(t, launch{dir: dir, args: []string{"club/Ideas.md"}, cols: 120, rows: 36, config: autosaveOff})
	tm.WaitFor("# Ideas")
	openGalleryFromMenu(t, tm)
	for _, group := range []string{"Notes", "Spreadsheets", "Presentations", "Diagrams"} {
		tm.WaitFor(group)
	}
	galleryChoose(tm, "meeting", "Meeting Notes")
	tm.WaitFor("New from Template · Meeting Notes")
	tm.Type("Trail Crew")
	tm.Press("enter")
	tm.WaitFor("Created club/Trail Crew.md")
	tm.Type("route")
	tm.WaitFor("- route")
	expectFile(t, filepath.Join(dir, "club", "Trail Crew.md"), "# Trail Crew\n\nDate: "+today()+"\nPeople:\n\n## Agenda\n\n- \n\n## Notes\n\n## Decisions\n\n## Next steps\n\n- [ ] \n")
	expectNoFile(t, filepath.Join(dir, "templates"))
	quit2(t, tm, dontSave)
}

func TestUJGallerySheetOpensTheGridAndNeverOverwritesAnExistingFile(t *testing.T) {
	t.Parallel()
	dir := vaultWith(t, nil)
	before := readFile(t, filepath.Join(dir, "projects", "Budget.md"))
	tm := start(t, launch{dir: dir, args: []string{"projects/Budget.md"}, cols: 120, rows: 36, config: autosaveOff})
	tm.WaitFor("Back to")
	qa2RunCommand(tm, "New from Template…")
	tm.WaitFor(galleryPrompt)
	galleryChoose(tm, "budget", "household costs")
	tm.WaitFor("Cell B2")
	tm.WaitFor("6 rows × 4 columns")
	made := filepath.Join(dir, "projects", "Budget "+today()+".md")
	expectFile(t, made, builtinBody(t, "sheets/budget"))
	expectFile(t, filepath.Join(dir, "projects", "Budget.md"), before)
	quit(t, tm)
}

func TestUJGalleryPresentationAsksForATitleAndOpensTheEditor(t *testing.T) {
	t.Parallel()
	dir := vaultWith(t, map[string]string{"a.md": "alpha\n"})
	tm := start(t, launch{dir: dir, args: []string{"a.md"}, cols: 120, rows: 36, config: autosaveOff})
	tm.WaitFor("alpha")
	qa2RunCommand(tm, "New from Template…")
	tm.WaitFor(galleryPrompt)
	galleryChoose(tm, "short talk", "Short Talk")
	tm.WaitFor("New from Template · Short Talk")
	tm.Type("Ridge Walk")
	tm.Press("enter")
	tm.WaitFor("Created Ridge Walk.md")
	s := tm.WaitFor("Move…")
	if !s.Contains("presents") {
		t.Fatalf("the new deck note does not say how to present it:\n%s", s.Text())
	}
	want := strings.ReplaceAll(strings.Replace(builtinBody(t, "decks/talk"), "{{cursor}}", "", 1), "{{title}}", "Ridge Walk")
	expectFile(t, filepath.Join(dir, "Ridge Walk.md"), want)
	tm.Type("Up high")
	tm.WaitFor("## Up high")
	quit2(t, tm, dontSave)
}

func TestUJGalleryDiagramOpensTheVisualEditor(t *testing.T) {
	t.Parallel()
	dir := vaultWith(t, map[string]string{"a.md": "alpha\n"})
	tm := start(t, launch{dir: dir, args: []string{"a.md"}, cols: 120, rows: 36, config: autosaveOff})
	tm.WaitFor("alpha")
	qa2RunCommand(tm, "New from Template…")
	tm.WaitFor(galleryPrompt)
	galleryChoose(tm, "flowchart example", "Flowchart Example")
	s := tm.WaitFor("Arrows select")
	if !s.Contains("Worth it?") {
		t.Fatalf("the flowchart is not drawn:\n%s", s.Text())
	}
	expectFile(t, filepath.Join(dir, "Flowchart Example.md"), builtinBody(t, "diagrams/flowchart-example"))
	tm.Press("esc")
	tm.WaitFor("# Flowchart Example")
	tm.WaitGone("Arrows select")
	quit(t, tm)
}

func TestUJToursFromTheHelpMenuOpenAnUnsavedCopy(t *testing.T) {
	t.Parallel()
	dir := vaultWith(t, map[string]string{"a.md": "alpha\n"})
	tm := start(t, launch{dir: dir, args: []string{"a.md"}, cols: 120, rows: 36, config: autosaveOff})
	tm.WaitFor("alpha")
	tm.Press("alt+h")
	menuTitleOpen(t, tm, "Help")
	menuGoTo(t, tm, "Tours…")
	tm.Press("enter")
	s := tm.WaitFor("Pick a tour")
	for _, tour := range []string{"A Tour of Notes", "A Tour of Spreadsheets", "A Tour of Diagrams", "A Tour of Deck"} {
		tm.WaitFor(tour)
	}
	s = tm.WaitStable(100 * time.Millisecond)
	for _, other := range []string{"Meeting Notes", "Budget", "Flowchart"} {
		if s.Contains(other) {
			t.Fatalf("Tours lists %q, which is not a tour:\n%s", other, s.Text())
		}
	}
	galleryChoose(tm, "notes", "A Tour of Notes")
	tm.WaitFor("Untitled-1")
	tm.WaitFor("# A Tour of Notes")
	tm.WaitFor("Mount Rainier")
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		if strings.Contains(e.Name(), "Tour") {
			t.Fatalf("a tour wrote %s into the folder", e.Name())
		}
	}
	quit2(t, tm, dontSave)
}

func TestUJYourTemplateShadowsTheBuiltinOfTheSameName(t *testing.T) {
	t.Parallel()
	mine := "---\ntemplate:\n  name: Budget\n  kind: sheet\n  description: our flat\n---\n# Flat Costs\n\n| Item | Cost |\n| ---- | ---: |\n| Rent |      |\n| Food |      |\n"
	dir := vaultWith(t, map[string]string{"a.md": "alpha\n", "templates/Flat.md": mine})
	tm := start(t, launch{dir: dir, args: []string{"a.md"}, cols: 120, rows: 36, config: autosaveOff})
	tm.WaitFor("alpha")
	qa2RunCommand(tm, "New from Template…")
	s := tm.WaitFor("yours · our flat")
	if s.Contains("household costs") {
		t.Fatalf("the built-in Budget is still offered beside yours:\n%s", s.Text())
	}
	_, mineY, _ := s.Find("yours · our flat")
	_, teamY, ok := s.Find("Team Budget")
	if !ok || teamY < mineY {
		t.Fatalf("your template should come first among the spreadsheets:\n%s", s.Text())
	}
	galleryChoose(tm, "budget", "yours · our flat")
	tm.WaitFor("Cell B2")
	expectFile(t, filepath.Join(dir, "Flat Costs.md"), "# Flat Costs\n\n| Item | Cost |\n| ---- | ---: |\n| Rent |      |\n| Food |      |\n")
	expectFile(t, filepath.Join(dir, "templates", "Flat.md"), mine)
	quit(t, tm)
}

func TestUJEditACopyAsksBeforeMakingTheTemplatesFolder(t *testing.T) {
	t.Parallel()
	dir := vaultWith(t, map[string]string{"a.md": "alpha\n"})
	tm := start(t, launch{dir: dir, args: []string{"a.md"}, cols: 120, rows: 36, config: autosaveOff})
	tm.WaitFor("alpha")
	qa2RunCommand(tm, "New from Template…")
	tm.WaitFor(galleryPrompt)
	tm.Type("journal")
	tm.WaitFor("Journal Entry")
	tm.WaitFor("Edit a Copy")
	tm.Press("ctrl+e")
	tm.WaitFor("Make the Folder")
	expectNoFile(t, filepath.Join(dir, "templates"))
	tm.Press("esc")
	tm.WaitGone("Make the Folder")
	expectNoFile(t, filepath.Join(dir, "templates"))

	qa2RunCommand(tm, "New from Template…")
	tm.WaitFor(galleryPrompt)
	tm.Type("journal")
	tm.WaitFor("Journal Entry")
	tm.ClickText("Ctrl+E Edit a Copy")
	tm.WaitFor("Make the Folder")
	tm.ClickText("Make the Folder")
	tm.WaitFor("New notes from it use your copy now")
	copied := filepath.Join(dir, "templates", "Journal Entry.md")
	expectFile(t, copied, builtinSource(t, "notes/journal"))
	tm.WaitFor("name: Journal Entry")
	noMdo(t, dir)

	qa2RunCommand(tm, "New from Template…")
	s := tm.WaitFor("yours · a dated page")
	if strings.Count(s.Text(), "a dated page for the day") != 2 || strings.Count(s.Text(), "Journal Entry  ") != 1 {
		t.Fatalf("your copy should replace the built-in in the list:\n%s", s.Text())
	}
	tm.Press("esc")
	quit(t, tm)
}

func TestUJGalleryFitsEightyByTwentyFourWithoutColour(t *testing.T) {
	t.Parallel()
	dir := vaultWith(t, map[string]string{"a.md": "alpha\n"})
	tm := start(t, launch{dir: dir, args: []string{"a.md"}, cols: 80, rows: 24, config: autosaveOff, env: []string{"NO_COLOR=1"}})
	tm.WaitFor("alpha")
	qa2RunCommand(tm, "New from Template…")
	s := tm.WaitFor(galleryPrompt)
	for _, want := range []string{"Notes", "Meeting Notes", "Ctrl+E Edit a Copy", "Comes with the app"} {
		if !s.Contains(want) {
			t.Fatalf("the gallery at 80×24 lacks %q:\n%s", want, s.Text())
		}
	}
	tm.Press("down")
	tm.WaitFor("goal, the steps")
	s = tm.WaitFor("Status: planning")
	_, row, _ := s.Find("Project")
	x, _, _ := s.Find("Project")
	tm.DoubleClick(x, row)
	tm.WaitFor("New from Template · Project")
	tm.Type("Hut Repairs")
	tm.Press("enter")
	tm.WaitFor("Created Hut Repairs.md")
	expectFile(t, filepath.Join(dir, "Hut Repairs.md"), "# Hut Repairs\n\nStarted: "+today()+"\nStatus: planning\n\n## Goal\n\n\n\n## Steps\n\n- [ ] \n\n## Risks\n\n## Links\n")
	quit(t, tm)
}

func TestUJOldTemplateWithAFolderLineWorksAsBefore(t *testing.T) {
	t.Parallel()
	letter := "---\nfolder: Letters\n---\n# {{title}}\n\nDear {{name}},\n"
	dir := vaultWith(t, map[string]string{"a.md": "alpha\n", "templates/Letter.md": letter})
	tm := start(t, launch{dir: dir, args: []string{"a.md"}, cols: 120, rows: 36, config: autosaveOff})
	tm.WaitFor("alpha")
	qa2RunCommand(tm, "New from Template…")
	tm.WaitFor("templates/Letter.md")
	tm.Press("enter")
	tm.WaitFor("New from Template · Letter")
	tm.Type("Thanks")
	tm.Press("enter")
	tm.WaitFor("Name")
	tm.Type("Sam")
	tm.Press("enter")
	tm.WaitFor("Created Letters/Thanks.md")
	expectFile(t, filepath.Join(dir, "Letters", "Thanks.md"), "# Thanks\n\nDear Sam,\n")

	qa2RunCommand(tm, "New from Template…")
	s := tm.WaitFor("yours")
	if !s.Contains("Letter") {
		t.Fatalf("the old template is not in the gallery:\n%s", s.Text())
	}
	galleryChoose(tm, "letter", "Letter")
	tm.WaitFor("New from Template · Letter")
	tm.Type("Welcome")
	tm.Press("enter")
	tm.WaitFor("(Tab: Sam)")
	tm.Type("Ana")
	tm.Press("enter")
	tm.WaitFor("Created Letters/Welcome.md")
	expectFile(t, filepath.Join(dir, "Letters", "Welcome.md"), "# Welcome\n\nDear Ana,\n")
	expectFile(t, filepath.Join(dir, "templates", "Letter.md"), letter)
	quit(t, tm)
}

func TestUJCtrlShiftNOpensTheGalleryWithTheKittyKeyboard(t *testing.T) {
	t.Parallel()
	dir := vaultWith(t, map[string]string{"a.md": "alpha\n"})
	tm := start(t, launch{dir: dir, args: []string{"a.md"}, cols: 120, rows: 36, config: autosaveOff, keyboard: rig.KeyboardKitty})
	tm.WaitFor("alpha")
	tm.Press("alt+f")
	menuTitleOpen(t, tm, "File")
	if key := menuSubmenuShortcuts(t, tm, "New")["From Template…"]; key != "Ctrl+Shift+N" {
		t.Fatalf("File ▸ New ▸ From Template… shows %q", key)
	}
	tm.Press("esc")
	tm.Press("esc")
	menuClosed(tm)
	tm.Press("ctrl+shift+n")
	tm.WaitFor(galleryPrompt)
	tm.Press("esc")
	tm.WaitGone(galleryPrompt)
	quit(t, tm)
}

func TestUJFileNewSpreadsheetAsksForASize(t *testing.T) {
	t.Parallel()
	dir := vaultWith(t, map[string]string{"a.md": "alpha\n"})
	tm := start(t, launch{dir: dir, args: []string{"a.md"}, cols: 120, rows: 36, config: autosaveOff})
	tm.WaitFor("alpha")
	tm.Press("alt+f")
	menuTitleOpen(t, tm, "File")
	menuSelected(tm, "New")
	tm.Press("right")
	menuSelected(tm, "Note")
	menuGoTo(t, tm, "Spreadsheet…")
	tm.Press("enter")
	tm.WaitFor("Size (columns x rows)")
	tm.Press("ctrl+a")
	tm.Type("3x4")
	tm.Press("enter")
	tm.WaitFor("Cell A1")
	tm.WaitFor("4 rows × 3 columns")
	tm.WaitFor("Untitled-1")
	quitDiscardingAll(t, tm)
}

func TestUJAFolderThatLooksLikeTemplatesIsOfferedAndNotNowStillOpensTheGallery(t *testing.T) {
	t.Parallel()
	files := map[string]string{"a.md": "alpha\n", "Formulare/Antrag.md": "# {{titel}}\n\nVon {{name}}\n", "Formulare/Bericht.md": "# {{titel}}\n\n{{date}}\n"}
	dir := vaultWith(t, files)
	tm := start(t, launch{dir: dir, args: []string{"a.md"}, cols: 120, rows: 36, config: autosaveOff})
	tm.WaitFor("alpha")
	qa2RunCommand(tm, "New from Template…")
	tm.WaitFor("Use Formulare/ as your templates?")
	tm.ClickText("Not Now")
	s := tm.WaitFor(galleryPrompt)
	if s.Contains("Antrag") {
		t.Fatalf("Not Now still listed the folder's notes:\n%s", s.Text())
	}
	tm.Press("esc")
	tm.WaitGone(galleryPrompt)
	qa2RunCommand(tm, "New from Template…")
	s = tm.WaitFor(galleryPrompt)
	if s.Contains("Use Formulare/") {
		t.Fatalf("asked again after Not Now:\n%s", s.Text())
	}
	tm.Press("esc")
	quit(t, tm)
	noMdo(t, dir)

	other := vaultWith(t, files)
	tm = start(t, launch{dir: other, args: []string{"a.md"}, cols: 140, rows: 36, config: autosaveOff})
	tm.WaitFor("alpha")
	qa2RunCommand(tm, "Save as Template…")
	tm.WaitFor("Use Formulare/ as your templates?")
	tm.Press("enter")
	tm.WaitFor("saved in Formulare/")
	tm.Press("enter")
	tm.WaitFor("Saved template Formulare/a.md")
	expectFile(t, filepath.Join(other, "Formulare", "a.md"), "alpha\n")
	qa2RunCommand(tm, "New from Template…")
	tm.WaitFor(galleryPrompt)
	tm.WaitFor("Antrag")
	tm.Press("esc")
	quit(t, tm)
}
