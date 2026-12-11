package e2e

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"mdoffice/e2e/rig"
)

func TestR8FitMoveFileStartsFromTheCurrentFolder(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	writeFile(t, filepath.Join(dir, "recetas", "pan dulce.md"), "# Pan dulce\n\nHarina.\n")
	writeFile(t, filepath.Join(dir, "Einkauf.md"), "# Einkauf\n")
	tm := start(t, launch{dir: dir, args: []string{"recetas/pan dulce.md"}, cols: 80, rows: 24})
	tm.WaitFor("Harina.")
	qa2RunCommand(tm, "File: Move File…")
	s := tm.WaitFor("to which folder?")
	if _, y, ok := s.Find("recetas/"); !ok || strings.Contains(s.Line(y), "from recetas/") && strings.Count(s.Text(), "recetas/") < 2 {
		t.Fatalf("the folder field does not start at recetas/:\n%s", s.Text())
	}
	tm.ExpectNoText("projects/")
	tm.Press("end")
	tm.Type("navidad")
	tm.Press("enter")
	tm.WaitFor("Moved pan dulce.md to recetas/navidad/")
	if _, err := os.Stat(filepath.Join(dir, "recetas", "navidad", "pan dulce.md")); err != nil {
		t.Fatal(err)
	}
	quit(t, tm)
}

func TestR8FitMoveFileFromTheTopFolderStartsEmpty(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	writeFile(t, filepath.Join(dir, "Einkauf.md"), "# Einkauf\n\nMehl.\n")
	writeFile(t, filepath.Join(dir, "archiv", "alt.md"), "# Alt\n")
	tm := start(t, launch{dir: dir, args: []string{"Einkauf.md"}, cols: 80, rows: 24})
	tm.WaitFor("Mehl.")
	qa2RunCommand(tm, "File: Move File…")
	tm.WaitFor("to which folder?")
	tm.Type("archiv")
	tm.Press("enter")
	tm.WaitFor("Moved Einkauf.md to archiv/")
	quit(t, tm)
}

func TestR8FitSaveAsTemplateFromANewNoteLeavesNoDirtyTab(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	writeFile(t, filepath.Join(dir, "Start.md"), "# Start\n")
	tm := start(t, launch{dir: dir, args: []string{"Start.md"}, cols: 80, rows: 24, config: autosaveOff})
	tm.WaitFor("# Start")
	tm.Press("ctrl+n")
	expectTabs(tm, "Start.md", "Untitled-1")
	tm.Type("# Wochenbericht")
	tm.Press("enter", "enter")
	tm.Type("- Erledigt:")
	qa2RunCommand(tm, "Save as Template…")
	tm.WaitFor("Template name")
	tm.Press("ctrl+a")
	tm.Type("Woche")
	tm.Press("enter")
	tm.WaitFor("Use the heading \"Wochenbericht\" as the title?")
	tm.Press("enter")
	tm.WaitFor("Saved template templates/Woche.md")
	expectFile(t, filepath.Join(dir, "templates", "Woche.md"), "# {{title}}\n\n- Erledigt:\n")
	s := tm.WaitFor("Woche.md")
	if strings.Contains(s.Line(tabRow), "Untitled") || strings.Contains(s.Line(tabRow), dirtyGlyph) {
		t.Fatalf("a dirty Untitled tab is left behind:\n%s", s.Text())
	}
	quit(t, tm)
}

func TestR8FitSaveAsTemplateFromASavedNoteKeepsTheNote(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	writeFile(t, filepath.Join(dir, "Weekly.md"), "- Done:\n")
	tm := start(t, launch{dir: dir, args: []string{"Weekly.md"}, cols: 80, rows: 24, config: autosaveOff})
	tm.WaitFor("- Done:")
	qa2RunCommand(tm, "Save as Template…")
	tm.WaitFor("Template name")
	tm.Press("enter")
	tm.WaitFor("Saved template templates/Weekly.md")
	rowContains(tm, tabRow, "Weekly.md")
	expectFile(t, filepath.Join(dir, "Weekly.md"), "- Done:\n")
	quit(t, tm)
}

func r8fitOpenThisFolderPage(tm *rig.Term) {
	tm.Press("ctrl+,")
	tm.WaitFor("Search settings, shortcuts and plugins")
	tm.ClickText("This Folder")
	tm.WaitFor("Notes or code")
}

func TestR8FitThisFolderHidesNotesRowsInCodeProjects(t *testing.T) {
	t.Parallel()
	for name, marker := range map[string]string{"go": "go.mod", "node": "package.json", "rust": "Cargo.toml"} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			dir := t.TempDir()
			writeFile(t, filepath.Join(dir, marker), "module example\n")
			writeFile(t, filepath.Join(dir, "docs", "design.md"), "# Design\n")
			tm := start(t, launch{dir: dir, args: []string{"docs/design.md"}, cols: 140, rows: 44, keyboard: rig.KeyboardKitty})
			tm.WaitFor("# Design")
			r8fitOpenThisFolderPage(tm)
			s := tm.WaitFor("Exports folder")
			for _, notesOnly := range []string{"Folder for new notes", "Note template", "Daily"} {
				if s.Contains(notesOnly) {
					t.Errorf("%q shown in a code project:\n%s", notesOnly, s.Text())
				}
			}
			tm.Press("esc")
			quit(t, tm)
		})
	}
}

func TestR8FitThisFolderKeepsNotesRowsInANotesFolder(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	writeFile(t, filepath.Join(dir, "Tagebuch.md"), "# Tagebuch\n")
	tm := start(t, launch{dir: dir, args: []string{"Tagebuch.md"}, cols: 140, rows: 44, keyboard: rig.KeyboardKitty})
	tm.WaitFor("# Tagebuch")
	r8fitOpenThisFolderPage(tm)
	tm.WaitFor("Folder for new notes")
	tm.Press("esc")
	quit(t, tm)
}

func r8fitOpenExport(tm *rig.Term) {
	qa2RunCommand(tm, "File: Export…")
	tm.WaitFor("Enter export")
}

func TestR8FitPDFWithoutABrowserIsRefusedAndTheChooserStays(t *testing.T) {
	t.Parallel()
	for _, query := range []string{"pdf", "print"} {
		t.Run(query, func(t *testing.T) {
			t.Parallel()
			dir := t.TempDir()
			writeFile(t, filepath.Join(dir, "Recibo.md"), "# Recibo\n\nTotal 120\n")
			tm := start(t, launch{dir: dir, args: []string{"Recibo.md"}, cols: 80, rows: 24, env: []string{"PATH=" + t.TempDir()}})
			tm.WaitFor("Total 120")
			r8fitOpenExport(tm)
			tm.Type(query)
			tm.WaitFor("PDF needs Chrome or Chromium")
			tm.Press("enter")
			tm.WaitFor("Pick another format")
			tm.ExpectText("Export Recibo.md")
			if entries, _ := os.ReadDir(filepath.Join(dir, "exports")); len(entries) > 0 {
				t.Fatalf("something was exported anyway: %v", entries[0].Name())
			}
			tm.Press("esc", "esc")
			tm.WaitGone("Export Recibo.md")
			quit(t, tm)
		})
	}
}

func TestR8FitStatusBarKeepsTheFileNameOfADeepPath(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	deep := "packages/storefront-web/src/components/checkout/PaymentSummary.md"
	writeFile(t, filepath.Join(dir, filepath.FromSlash(deep)), "# Payment\n")
	tm := start(t, launch{dir: dir, args: []string{deep}, cols: 80, rows: 24})
	tm.WaitFor("# Payment")
	s := tm.WaitFor("/PaymentSummary.md")
	status := s.Line(statusRow(tm))
	if !strings.Contains(status, "packages/") || !strings.Contains(status, "…/PaymentSummary.md") {
		t.Fatalf("the status bar path is not shortened in the middle: %q", status)
	}
	quit(t, tm)
}

func TestR8FitTreeShortensLongNamesInTheMiddle(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	writeFile(t, filepath.Join(dir, "2026-12-09 Besprechung mit dem Mehllieferanten.md"), "# Mehl\n")
	writeFile(t, filepath.Join(dir, "kurz.md"), "# Kurz\n")
	tm := start(t, launch{dir: dir, args: []string{"kurz.md"}, cols: 80, rows: 24})
	tm.WaitFor("# Kurz")
	tm.WaitFor("2026-12-09 Be…ranten.md")
	quit(t, tm)
}

func TestR8FitWelcomeDescriptionsFitAt80Columns(t *testing.T) {
	t.Parallel()
	tm := start(t, launch{cols: 80, rows: 24})
	s := tm.WaitFor("Color Theme…")
	for _, description := range []string{"Notes, letters and reports", "Spreadsheets with formulas", "Slide shows you can present", "Pixel art stored as plain text"} {
		if !s.Contains(description) {
			t.Errorf("%q is cut short:\n%s", description, s.Text())
		}
	}
	quit(t, tm)
}

func TestR8FitTypingOnWelcomeThenEnterMakesNoStrayNote(t *testing.T) {
	t.Parallel()
	for _, typed := range []string{"receta", "Rechnung", "xyz"} {
		t.Run(typed, func(t *testing.T) {
			t.Parallel()
			tm := start(t, launch{cols: 80, rows: 24})
			tm.WaitFor("Color Theme…")
			tm.Type(typed)
			tm.WaitFor("Nothing here is called")
			tm.Press("enter")
			tm.WaitFor("finds a file")
			s := tm.WaitStable(300e6)
			if strings.Contains(s.Line(tabRow), "Untitled") {
				t.Fatalf("Enter after typing made a note:\n%s", s.Text())
			}
			tm.Press("down")
			tm.Press("up")
			tm.Press("enter")
			expectTabs(tm, "Untitled-1")
			quit(t, tm)
		})
	}
}

func TestR8FitTypingOnWelcomeSelectsAMatchingItem(t *testing.T) {
	t.Parallel()
	tm := start(t, launch{cols: 80, rows: 24})
	tm.WaitFor("Color Theme…")
	tm.Type("pix")
	tm.Press("enter")
	tm.WaitFor("New Picture")
	quit(t, tm)
}

func TestR8FitSaveAsFollowsTheLastFolderAndItsNamingStyle(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	writeFile(t, filepath.Join(dir, "go.mod"), "module example\n")
	writeFile(t, filepath.Join(dir, "notes", "release-checklist.md"), "# Release\n")
	writeFile(t, filepath.Join(dir, "notes", "api-review.md"), "# Review\n")
	tm := start(t, launch{dir: dir, cols: 80, rows: 24, config: autosaveOff})
	tm.WaitFor("Open File…")
	tm.Press("ctrl+n")
	tm.Type("# Erste Idee")
	tm.Press("ctrl+s")
	tm.WaitFor("Save As")
	tm.Press("ctrl+a")
	tm.Type("notes/first-idea.md")
	tm.Press("enter")
	waitFileContains(t, filepath.Join(dir, "notes", "first-idea.md"), "Erste Idee")
	tm.Press("ctrl+n")
	tm.Type("# Cache Warmup Plan")
	tm.Press("ctrl+s")
	tm.WaitFor("Save As")
	tm.WaitFor("notes/cache-warmup-plan.md")
	tm.Press("enter")
	waitFileContains(t, filepath.Join(dir, "notes", "cache-warmup-plan.md"), "Cache Warmup Plan")
	quit(t, tm)
}

func TestR8FitTableWithFormulasHintsAltAOnce(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	writeFile(t, filepath.Join(dir, "Costos.md"), "# Costos\n\n| Insumo | Kg | Precio | Total |\n| --- | --: | --: | --: |\n| Harina | 2 | 30 | =B3*C3 |\n| Azúcar | 1 | 25 | =B4*C4 |\n\nFin.\n")
	tm := start(t, launch{dir: dir, args: []string{"Costos.md"}, cols: 80, rows: 24, config: autosaveOff})
	tm.WaitFor("Fin.")
	gotoLine(tm, "5")
	tm.WaitFor("opens this table as a sheet")
	quit(t, tm)
	again := start(t, launch{home: tm.Home(), dir: dir, args: []string{"Costos.md"}, cols: 80, rows: 24, config: autosaveOff})
	again.WaitFor("Fin.")
	gotoLine(again, "5")
	again.WaitFor("opens the sheet")
	again.ExpectNoText("opens this table as a sheet")
	quit(t, again)
}
