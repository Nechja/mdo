package core

import (
	"slices"
	"strings"
	"testing"
	"time"

	"mdoffice/internal/plugin"
)

var (
	findInProject = plugin.Command{ID: "code.find-in-project", Title: "Find in Project…", Category: "Search", Keywords: []string{"grep", "find in files", "search in files"}}
	pullCommand   = plugin.Command{ID: "git.pull", Title: "Pull", Category: "Git", Keywords: []string{"sync", "get latest", "download"}}
	pushCommand   = plugin.Command{ID: "git.push", Title: "Push", Category: "Git", Keywords: []string{"sync", "publish", "upload"}}
	logCommand    = plugin.Command{ID: "git.log", Title: "Repository History…", Category: "Git", Keywords: []string{"log", "commits"}}
	branchCommand = plugin.Command{ID: "git.compare-branch", Title: "Compare with Branch…", Category: "Git", Keywords: []string{"review", "pr"}}
	toggleTask    = plugin.Command{ID: "mdedit.toggle-task", Title: "Toggle Task Checkbox", Category: "Format", Keywords: []string{"todo", "checkbox", "done"}}
	syntaxMode    = plugin.Command{ID: "view.language", Title: "Change Syntax Mode…", Category: "View"}
	newFile       = plugin.Command{ID: "file.new", Title: "New File", Category: "File", Keywords: []string{"note", "document"}}
	preferences   = plugin.Command{ID: "settingsui.open", Title: "Preferences…", Category: "File", Keywords: []string{"settings"}}
	insertTotal   = plugin.Command{ID: "mathlines.insert-total-row", Title: "Insert Total Row", Category: "Mathlines", Keywords: []string{"sum", "total", "sum column"}}
	compareEarly  = plugin.Command{ID: comparePrevious, Title: "Compare with Previous Version…", Category: "Edit", Keywords: []string{"versions", "restore"}}
	goToLine      = plugin.Command{ID: "go.line", Title: "Go to Line…", Category: "Go"}
)

func devCommands() []paletteEntry {
	return paletteFixture(findInProject, pullCommand, pushCommand, logCommand, branchCommand, toggleTask, syntaxMode,
		newFile, preferences, insertTotal, compareEarly, goToLine, shortcuts, sortRows, timeline)
}

func paletteTop(t *testing.T, entries []paletteEntry, typed string, context paletteContext) []string {
	t.Helper()
	query := paletteQuery(typed)
	return ranked(paletteItems(entries, query, context), query)
}

func TestUJPaletteIgnoresCaseAndAccents(t *testing.T) {
	entries := devCommands()
	for _, typed := range []string{"PR", "Pr", "REVIEW"} {
		if rows := paletteTop(t, entries, typed, paletteContext{}); len(rows) == 0 || rows[0] != "Git: Compare with Branch…" {
			t.Errorf("%q: %q", typed, rows)
		}
	}
	for _, typed := range []string{"préférences", "PRÉFÉRENCES", "Preferences", "réglages"} {
		entries := paletteFixture(withWords(preferences, intlKeywords[preferences.ID]...), newFile, toggleTask)
		if rows := paletteTop(t, entries, typed, paletteContext{}); len(rows) == 0 || rows[0] != "File: Preferences…" {
			t.Errorf("%q: %q", typed, rows)
		}
	}
}

func withWords(c plugin.Command, words ...string) plugin.Command {
	c.Keywords = append(slices.Clone(c.Keywords), words...)
	return c
}

func TestUJPaletteGitPrefixIsDropped(t *testing.T) {
	for typed, top := range map[string]string{
		"git pull": "Git: Pull", "Git Push": "Git: Push", "git log": "Git: Repository History…", "git grep": "Search: Find in Project…",
	} {
		if rows := paletteTop(t, devCommands(), typed, paletteContext{}); len(rows) == 0 || rows[0] != top {
			t.Errorf("%q: %q", typed, rows)
		}
	}
	if got := paletteQuery("git"); got != "git" {
		t.Errorf("git alone stays: %q", got)
	}
	if got := paletteQuery("gitignore"); got != "gitignore" {
		t.Errorf("only the word git is dropped: %q", got)
	}
}

func TestUJPaletteMultiWordQueriesMatchWordByWord(t *testing.T) {
	for typed, top := range map[string]string{
		"find in files":   "Search: Find in Project…",
		"search in files": "Search: Find in Project…",
		"files find":      "Search: Find in Project…",
		"get latest":      "Git: Pull",
		"sum column":      "Mathlines: Insert Total Row",
		"column sum":      "Mathlines: Insert Total Row",
		"new note":        "File: New File",
	} {
		if rows := paletteTop(t, devCommands(), typed, paletteContext{}); len(rows) == 0 || rows[0] != top {
			t.Errorf("%q: %q", typed, rows)
		}
	}
}

func TestUJPaletteScatteredLettersAcrossWordsAreNotAMatch(t *testing.T) {
	rows := paletteTop(t, devCommands(), "tax", paletteContext{})
	if slices.Contains(rows, "Format: Toggle Task Checkbox") {
		t.Errorf("tax is not toggle task: %q", rows)
	}
	if !slices.Contains(rows, "View: Change Syntax Mode…") {
		t.Errorf("a word that contains the letters still matches: %q", rows)
	}
	for _, typed := range []string{"gtl", "gotoline", "goline", "gtline"} {
		if rows := paletteTop(t, devCommands(), typed, paletteContext{}); len(rows) == 0 || rows[0] != "Go: Go to Line…" {
			t.Errorf("%q: word starts still work: %q", typed, rows)
		}
	}
	if rows := paletteTop(t, devCommands(), "tacheck", paletteContext{}); !slices.Contains(rows, "Format: Toggle Task Checkbox") {
		t.Errorf("tacheck chains the starts of task and checkbox: %q", rows)
	}
	if rows := paletteTop(t, devCommands(), "sort", paletteContext{}); !slices.Contains(rows, "Help: Keyboard Shortcuts") {
		t.Errorf("letters inside one word still work: %q", rows)
	}
}

func TestUJPaletteDateWordsAfterAVerbStillOfferVersions(t *testing.T) {
	c := paletteContext{now: time.Date(2026, 12, 9, 15, 0, 0, 0, time.Local)}
	titles := []string{"Compare with Previous Version…", "Open Today's Note"}
	for _, query := range []string{"compare last week", "compare yesterday", "compare with 3 days ago", "previous version monday"} {
		if got := c.intendedCommands(paletteQuery(query), titles); !slices.Equal(got, []string{comparePrevious}) {
			t.Errorf("%q: %q", query, got)
		}
		if !c.dated(paletteQuery(query)) {
			t.Errorf("%q should open the picker at that date", query)
		}
	}
	if got := c.intendedCommands("compare notes", titles); got != nil {
		t.Errorf("compare notes is not a date: %q", got)
	}
}

func TestUJPaletteTemplatesMatchWithOrWithoutNew(t *testing.T) {
	set := []templateText{
		{name: "Invoice", heading: "Invoice {{number}}", body: "# Invoice\n\nHours:\n"},
		{name: "Rechnung", heading: "Rechnung", body: "# Rechnung\n"},
		{name: "Lab Protocol", heading: "Protocol", body: "# Protocol\n\nReagents:\n"},
	}
	for query, want := range map[string]string{
		"new invoice": "Invoice", "invoice": "Invoice", "New Invoices": "Invoice",
		"new lab protocol": "Lab Protocol", "neue rechnung": "Rechnung", "nouveau protocol": "Lab Protocol",
	} {
		var got []string
		for _, tt := range set {
			if _, ok := tt.fit(templateTerms(paletteQuery(query))); ok {
				got = append(got, tt.name)
			}
		}
		if !slices.Equal(got, []string{want}) {
			t.Errorf("%q: %q", query, got)
		}
	}
	if terms := templateTerms("new"); !slices.Equal(terms, []string{"new"}) {
		t.Errorf("new alone is kept: %q", terms)
	}
}

func TestUJPaletteLanguageKeywordsNameRealCommands(t *testing.T) {
	for id, words := range intlKeywords {
		if !strings.Contains(id, ".") || len(words) == 0 {
			t.Errorf("%s: %q", id, words)
		}
	}
	core := paletteFixture(withWords(newFile, intlKeywords["file.new"]...), withWords(preferences, intlKeywords["settingsui.open"]...), goToLine, toggleTask)
	for _, typed := range []string{"nouvelle note", "neue Notiz", "nueva nota", "Einstellungen", "paramètres", "ajustes"} {
		if rows := paletteTop(t, core, typed, paletteContext{}); len(rows) == 0 || !slices.Contains([]string{"File: New File", "File: Preferences…"}, rows[0]) {
			t.Errorf("%q: %q", typed, rows)
		}
	}
}
