package e2e

import (
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"testing"
	"time"

	"mdoffice/e2e/rig"
)

func TestUJPaletteFoldsCaseAccentsAndGitWords(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	writeFile(t, filepath.Join(dir, "notes.md"), "# Plan\n\nHello there.\n")
	writeFile(t, filepath.Join(dir, "Templates", "Invoice.md"), "# {{title}}\n\nHours:\n")
	writeFile(t, filepath.Join(dir, "Templates", "Lab Protocol.md"), "# Protocol\n\nReagents:\n")
	tm := start(t, launch{dir: dir, args: []string{"notes.md"}, cols: 120, rows: 40})
	tm.WaitFor("Hello there.")
	for query, top := range map[string]string{
		"PREFERENCES":       "File: Preferences…",
		"préférences":       "File: Preferences…",
		"Einstellungen":     "File: Preferences…",
		"new invoice":       "New from Template: Invoice",
		"New Lab Protocol":  "New from Template: Lab Protocol",
		"find in files":     "Links: Search Notes…",
		"RENAME FILE":       "File: Rename File…",
		"git commit":        "File: New File",
		"enregistrer sous":  "File: Save As…",
		"compare with file": "Edit: Compare with Another Note…",
		"today":             "File: Open Today's Note",
		"spell":             "Tools: Check Spelling…",
		"pdf":               "File: Export as PDF…",
		"paper":             "File: Export as PDF…",
		"timesheet":         "Mathlines: New Spreadsheet…",
		"log hours":         "Mathlines: New Spreadsheet…",
		"import data":       "Mathlines: Import CSV/TSV as a Table Here…",
		"embed":             "Insert: Embed…",
		"new note":          "File: New File",
		"move to folder":    "File: Move File…",
		"backup":            "Backup: Set Up Backup…",
		"github":            "Backup: Set Up Backup…",
	} {
		rows := paletteList(t, tm, query)
		if query == "git commit" {
			if slices.Contains(rows, "File: New File") {
				t.Errorf("git commit outside a repository offers %q", rows)
			}
			continue
		}
		if len(rows) == 0 || rows[0] != top {
			t.Errorf("%q: rows %q, want %q first", query, rows, top)
		}
	}
	if rows := paletteList(t, tm, "tax"); slices.Contains(rows, "Format: Toggle Task Checkbox") {
		t.Errorf("tax offers %q", rows)
	}
	if rows := paletteList(t, tm, "pref"); slices.ContainsFunc(rows, func(r string) bool { return strings.HasPrefix(r, "Preferences: ") }) {
		t.Errorf("the category alone lists every setting: %q", rows)
	}
	quit(t, tm)
}

func TestUJPaletteOnWelcomeFindsBackupAndEarlierVersions(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	writeFile(t, filepath.Join(dir, "Home.md"), "# Home\n\nFirst words.\n")
	tm := start(t, launch{dir: dir, cols: 120, rows: 40})
	tm.WaitFor("Start")
	if rows := paletteList(t, tm, "backup"); !slices.ContainsFunc(rows, func(r string) bool { return strings.HasPrefix(r, "Backup: ") }) {
		t.Errorf("backup on Welcome: %q", rows)
	}
	if rows := paletteList(t, tm, "earlier"); !slices.Contains(rows, "Edit: Compare with Earlier Today…") {
		t.Errorf("earlier on Welcome: %q", rows)
	}
	tm.Press("f1")
	tm.WaitFor(palettePrompt)
	tm.Type("previous version")
	tm.WaitFor("Edit: Compare with Previous Version…")
	tm.Press("enter")
	tm.WaitFor("Earlier versions of which note?")
	tm.WaitFor("Home.md")
	tm.Press("enter")
	tm.WaitFor("First words.")
	quit(t, tm)
}

func codeRepo(t *testing.T) string {
	t.Helper()
	repo := t.TempDir()
	writeFile(t, filepath.Join(repo, ".git", "HEAD"), "ref: refs/heads/main\n")
	writeFile(t, filepath.Join(repo, "go.mod"), "module tool\n")
	writeFile(t, filepath.Join(repo, "main.go"), "package main\n\nfunc main() {}\n")
	writeFile(t, filepath.Join(repo, "README.md"), "# Tool\n")
	return repo
}

func listTree(t *testing.T, root string) []string {
	t.Helper()
	var out []string
	_ = filepath.Walk(root, func(p string, info os.FileInfo, err error) error {
		if err == nil {
			rel, _ := filepath.Rel(root, p)
			out = append(out, rel)
		}
		return nil
	})
	sort.Strings(out)
	return out
}

func TestUJTodaysNoteInACodeProjectNeverWritesIntoTheRepo(t *testing.T) {
	t.Parallel()
	repo := codeRepo(t)
	before := listTree(t, repo)
	tm := start(t, launch{dir: repo, args: []string{"README.md"}, cols: 120, rows: 40})
	tm.WaitFor("# Tool")
	qa2RunCommand(tm, "File: Open Today's Note")
	tm.WaitFor("Today's note is unsaved")
	tm.WaitFor("# " + time.Now().Format("2006"))
	tm.Type("standup thoughts")
	tm.WaitFor("standup thoughts")
	qa2RunCommand(tm, "File: Open Today's Note")
	tm.WaitFor("standup thoughts")
	if s := tm.WaitStable(300e6); strings.Count(s.Line(1), "Untitled-") != 1 {
		t.Errorf("a second press opened another unsaved note:\n%s", s.Text())
	}
	tm.Press("ctrl+q")
	tm.WaitFor("Don't Save")
	tm.ClickText("Don't Save")
	tm.WaitExit()
	for _, kept := range []string{".mdo", "journal"} {
		if _, err := os.Stat(filepath.Join(repo, kept)); err == nil {
			t.Errorf("%s appeared in the repository", kept)
		}
	}
	if after := listTree(t, repo); !slices.Equal(before, slices.DeleteFunc(after, func(p string) bool { return strings.HasPrefix(p, ".git") && !slices.Contains(before, p) })) {
		t.Errorf("the repository changed: %q -> %q", before, after)
	}
}

func TestUJTodaysNoteInACodeProjectGoesToTheStartFolder(t *testing.T) {
	t.Parallel()
	repo := codeRepo(t)
	notes := t.TempDir()
	before := listTree(t, repo)
	tm := start(t, launch{dir: repo, args: []string{"README.md"}, cols: 120, rows: 40, config: "[vault]\nroot = \"" + notes + "\"\n"})
	tm.WaitFor("# Tool")
	qa2RunCommand(tm, "File: Open Today's Note")
	tm.WaitFor("Created")
	tm.Type("plans")
	tm.Press("ctrl+s")
	tm.WaitForFunc("the daily note saved in the notes folder", func(*rig.Screen) bool {
		entries, _ := os.ReadDir(filepath.Join(notes, "journal"))
		return len(entries) == 1
	})
	quit(t, tm)
	spare := t.TempDir()
	untouched := start(t, launch{dir: repo, args: []string{"README.md"}, cols: 120, rows: 40, home: t.TempDir(), config: "[vault]\nroot = \"" + spare + "\"\n"})
	untouched.WaitFor("# Tool")
	qa2RunCommand(untouched, "File: Open Today's Note")
	untouched.WaitFor("Created")
	quit(t, untouched)
	if left := listTree(t, spare); len(left) != 1 {
		t.Errorf("an untouched daily note stayed behind: %q", left)
	}
	entries, _ := os.ReadDir(filepath.Join(notes, "journal"))
	if len(entries) != 1 {
		t.Errorf("the notes folder has %d daily notes", len(entries))
	}
	if after := listTree(t, repo); !slices.Equal(before, after) {
		t.Errorf("the repository changed: %q -> %q", before, after)
	}
}

func TestUJWelcomeInACodeProjectLeadsWithCodeActions(t *testing.T) {
	t.Parallel()
	repo := codeRepo(t)
	tm := start(t, launch{dir: repo, cols: 120, rows: 40})
	s := tm.WaitFor("Find in Project…")
	for _, gone := range []string{"Notes, letters and reports", "Open Today's Note", "New from Template…"} {
		if s.Contains(gone) {
			t.Errorf("a code project's Welcome offers %q:\n%s", gone, s.Text())
		}
	}
	quit(t, tm)
	notes := t.TempDir()
	writeFile(t, filepath.Join(notes, "Home.md"), "# Home\n")
	other := start(t, launch{dir: notes, cols: 120, rows: 40})
	s = other.WaitFor("Notes, letters and reports")
	if s.Contains("Find in Project…") {
		t.Errorf("a notes folder's Welcome offers code actions:\n%s", s.Text())
	}
	quit(t, other)
}

func TestUJNewFromTemplateLandsNextToTheCurrentNote(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	writeFile(t, filepath.Join(dir, "clients", "acme", "brief.md"), "# Brief\n\nScope.\n")
	writeFile(t, filepath.Join(dir, "Templates", "Invoice.md"), "# {{title}}\n\nHours:\n")
	tm := start(t, launch{dir: dir, args: []string{"clients/acme/brief.md"}, cols: 120, rows: 40})
	tm.WaitFor("Scope.")
	qa2RunCommand(tm, "File: New from Template…")
	tm.WaitFor("Templates/Invoice.md")
	tm.Press("enter")
	tm.WaitFor("New from Template · Invoice")
	tm.Type("March")
	tm.Press("enter")
	tm.WaitFor("Created clients/acme/March.md")
	tm.WaitFor("Move…")
	if _, err := os.Stat(filepath.Join(dir, "clients", "acme", "March.md")); err != nil {
		t.Fatal(err)
	}
	quit(t, tm)
}

func TestUJRenameAndMoveFileFromThePalette(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	writeFile(t, filepath.Join(dir, "draft.md"), "# Draft\n\nBody text.\n")
	writeFile(t, filepath.Join(dir, "index.md"), "See [[draft]].\n")
	tm := start(t, launch{dir: dir, args: []string{"draft.md"}, cols: 120, rows: 40})
	tm.WaitFor("Body text.")
	qa2RunCommand(tm, "File: Rename File…")
	tm.WaitFor("New name for draft.md")
	tm.Press("ctrl+a")
	tm.Type("chapter one")
	tm.Press("enter")
	tm.WaitForFunc("the file renamed and its link updated", func(*rig.Screen) bool {
		_, err := os.Stat(filepath.Join(dir, "chapter one.md"))
		return err == nil && strings.Contains(readFileQuiet(filepath.Join(dir, "index.md")), "[[chapter one]]")
	})
	qa2RunCommand(tm, "File: Move File…")
	tm.WaitFor("to which folder?")
	tm.Type("book/part 1")
	tm.Press("enter")
	tm.WaitFor("Moved chapter one.md to book/part 1/")
	if _, err := os.Stat(filepath.Join(dir, "book", "part 1", "chapter one.md")); err != nil {
		t.Fatal(err)
	}
	tm.Type("x")
	tm.Press("ctrl+s")
	tm.WaitForFunc("the moved tab saves to the new place", func(*rig.Screen) bool {
		return strings.Contains(readFileQuiet(filepath.Join(dir, "book", "part 1", "chapter one.md")), "x")
	})
	quit(t, tm)
}

func TestUJCompareWithAnotherNoteOffersLikelyNotesAndOutsideFiles(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	home := t.TempDir()
	writeFile(t, filepath.Join(dir, "billing", "invoice-2026-03.md"), "# March\n\nTotal 10\n")
	writeFile(t, filepath.Join(dir, "billing", "invoice-2026-02.md"), "# February\n\nTotal 8\n")
	writeFile(t, filepath.Join(dir, "billing", "rates.md"), "# Rates\n")
	writeFile(t, filepath.Join(dir, "aardvark.md"), "# A\n")
	writeFile(t, filepath.Join(home, "Desktop", "sent invoice.md"), "# March\n\nTotal 12\n")
	tm := start(t, launch{dir: dir, home: home, args: []string{"billing/invoice-2026-03.md"}, cols: 120, rows: 40})
	tm.WaitFor("Total 10")
	qa2RunCommand(tm, "Edit: Compare with Another Note…")
	s := tm.WaitFor("billing/rates.md")
	_, similar, _ := s.Find("billing/invoice-2026-02.md")
	_, sameFolder, _ := s.Find("billing/rates.md")
	_, other, _ := s.Find("aardvark.md")
	if !(similar < sameFolder && sameFolder < other) {
		t.Errorf("order: similar %d, same folder %d, elsewhere %d:\n%s", similar, sameFolder, other, s.Text())
	}
	tm.Type("~/Desktop/sent invoice.md")
	tm.WaitFor("Compare with ~/Desktop/sent invoice.md")
	tm.Press("enter")
	tm.WaitFor("Total 12")
	quit(t, tm)
}

func TestUJSetUpThisFolderIsTheSameFromThePalette(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	writeFile(t, filepath.Join(dir, "Templates", "Meeting.md"), "# Meeting\n")
	writeFile(t, filepath.Join(dir, "Home.md"), "# Home\n")
	tm := start(t, launch{dir: dir, args: []string{"Home.md"}, cols: 140, rows: 44})
	tm.WaitFor("# Home")
	qa2RunCommand(tm, "File: Set Up This Folder…")
	tm.WaitFor("emplates in")
	tm.Press("enter")
	tm.WaitForFunc(".mdo written", func(*rig.Screen) bool {
		return strings.Contains(readFileQuiet(filepath.Join(dir, ".mdo")), `templates_folder = "Templates"`)
	})
	quit(t, tm)
}

func TestUJPreferencesCommandFocusesItsRow(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	writeFile(t, filepath.Join(dir, "Home.md"), "# Home\n")
	tm := start(t, launch{dir: dir, args: []string{"Home.md"}, cols: 140, rows: 44})
	tm.WaitFor("# Home")
	qa2RunCommand(tm, "Preferences: Wrap column…")
	tm.WaitFor("Wrap column (0 = window edge).")
	tm.Press("enter")
	tm.Press("ctrl+a")
	tm.Type("72")
	tm.Press("enter")
	tm.WaitForFunc("config.toml gets the wrap column", func(*rig.Screen) bool {
		return strings.Contains(readFileQuiet(filepath.Join(tm.ConfigDir(), "config.toml")), "wrap_column = 72")
	})
	tm.Press("esc")
	tm.WaitGone("Search settings, shortcuts and plugins")
	qa2RunCommand(tm, "Preferences: Folder for new notes…")
	tm.WaitFor("your settings file, until this folder is set up")
	tm.Press("esc")
	tm.WaitGone("Search settings, shortcuts and plugins")
	quit(t, tm)
}

func TestUJFolderTurningIntoCodeIsAnnouncedOnce(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	for _, name := range []string{"plan.md", "results.md", "methods.md"} {
		writeFile(t, filepath.Join(dir, name), "# "+name+"\n")
	}
	writeFile(t, filepath.Join(dir, "fit.py"), "print(1)\n")
	tm := start(t, launch{dir: dir, args: []string{"plan.md"}, cols: 120, rows: 40})
	tm.WaitFor("# plan.md")
	tm.ExpectNoText("now looks like")
	for i := range 8 {
		writeFile(t, filepath.Join(dir, "scripts", "step"+string(rune('a'+i))+".py"), "print(1)\n")
	}
	tm.WaitFor("now looks like a code project")
	tm.WaitFor("Keep as Notes")
	tm.ClickText("Keep as Notes")
	tm.WaitForFunc(".mdo keeps it a notes folder", func(*rig.Screen) bool {
		return strings.Contains(readFileQuiet(filepath.Join(dir, ".mdo")), `kind = "notes"`)
	})
	quit(t, tm)
}

func TestUJNewFromTemplateUsesTheFolderSelectedInTheTree(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	writeFile(t, filepath.Join(dir, "Home.md"), "# Home\n\nStart here.\n")
	writeFile(t, filepath.Join(dir, "lab", "runs", "run-1.md"), "# Run 1\n")
	writeFile(t, filepath.Join(dir, "Templates", "Assay.md"), "# {{title}}\n\nPlate:\n")
	tm := start(t, launch{dir: dir, args: []string{"Home.md"}, cols: 120, rows: 40})
	tm.WaitFor("Start here.")
	clickTree(t, tm, "lab")
	tm.WaitFor("▸ runs")
	qa2RunCommand(tm, "File: New from Template…")
	tm.WaitFor("Templates/Assay.md")
	tm.Press("enter")
	tm.WaitFor("New from Template · Assay")
	tm.Type("Plate 7")
	tm.Press("enter")
	tm.WaitFor("Created lab/Plate 7.md")
	quit(t, tm)
}

func TestUJKeepingTheDefaultDailyFolderInACodeRepoWritesNothingThere(t *testing.T) {
	t.Parallel()
	repo := codeRepo(t)
	for _, day := range []string{"2026-11-01", "2026-11-02", "2026-11-03"} {
		writeFile(t, filepath.Join(repo, "Diary", day+".md"), "# "+day+"\n")
	}
	before := listTree(t, repo)
	tm := start(t, launch{dir: repo, args: []string{"README.md"}, cols: 140, rows: 40})
	tm.WaitFor("# Tool")
	tm.Press("alt+shift+d")
	tm.WaitFor("Keep journal/")
	tm.ClickText("Keep journal/")
	tm.WaitFor("Today's note is unsaved")
	tm.WaitFor("# " + time.Now().Format("2006"))
	tm.Press("ctrl+q")
	if code := tm.WaitExit(); code != 0 {
		t.Fatalf("an untouched today's note asked before quitting (exit %d)", code)
	}
	if after := listTree(t, repo); !slices.Equal(before, after) {
		t.Errorf("the repository changed: %q -> %q", before, after)
	}
}
