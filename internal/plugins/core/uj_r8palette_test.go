package core

import (
	"slices"
	"testing"

	"mdoffice/internal/plugin"
)

var (
	r8Commit      = plugin.Command{ID: "git.commit", Title: "Commit…", Category: "Git", Keywords: []string{"check in", "save changes", "commit all"}}
	r8Amend       = plugin.Command{ID: "git.commit-amend", Title: "Commit (Amend)…", Category: "Git", Keywords: []string{"amend", "squash", "fix last commit", "reword"}}
	r8ShowCommit  = plugin.Command{ID: "git.blame-show-commit", Title: "Show This Commit", Category: "Git", Keywords: []string{"blame", "commit", "who changed", "patch"}, Scope: plugin.ScopeEditor}
	r8RepoLog     = plugin.Command{ID: "git.log", Title: "Repository History…", Category: "Git", Keywords: []string{"log", "commits", "history"}}
	r8Pull        = plugin.Command{ID: "git.pull", Title: "Pull", Category: "Git", Keywords: []string{"sync", "get latest", "pull changes"}}
	r8Sync        = plugin.Command{ID: "git.sync", Title: "Sync", Category: "Git", Keywords: []string{"pull", "push", "get latest"}}
	r8Rename      = plugin.Command{ID: "file.rename", Title: "Rename File…", Category: "File", Keywords: []string{"move"}}
	r8Move        = plugin.Command{ID: "file.move", Title: "Move File…", Category: "File", Keywords: []string{"rename", "relocate"}}
	r8Export      = plugin.Command{ID: "export.open", Title: "Export…", Category: "File", Keywords: []string{"export", "slides", "save as", "handout"}}
	r8ExportPDF   = plugin.Command{ID: "export.pdf", Title: "Export as PDF", Category: "File", Keywords: []string{"print", "printer", "paper"}}
	r8ExportHTML  = plugin.Command{ID: "export.html", Title: "Export as HTML", Category: "File", Keywords: []string{"web page", "html"}}
	r8Outline     = plugin.Command{ID: "outline.toggle", Title: "Show Outline", Category: "View", Keywords: []string{"headings", "toc"}}
	r8OpenFile    = plugin.Command{ID: "file.open", Title: "Open…", Category: "File"}
	r8Token       = plugin.Command{ID: "x.token", Title: "Insert Token", Category: "Insert"}
	r8Hidden      = plugin.Command{ID: "x.hidden", Title: "Show Hidden Files", Category: "View"}
	r8Screen      = plugin.Command{ID: "x.screen", Title: "Full Screen", Category: "View"}
	r8Garden      = plugin.Command{ID: "x.garden", Title: "Garden Notes", Category: "View"}
	r8Templates   = plugin.Command{ID: "x.tmpl", Title: "New from Template…", Category: "File", Keywords: []string{"vorlage"}}
	r8Undo        = plugin.Command{ID: "editor.undo", Title: "Undo", Category: "Editor"}
	r8Redo        = plugin.Command{ID: "editor.redo", Title: "Redo", Category: "Editor"}
	r8UndoChanges = plugin.Command{ID: "git.discard-file", Title: "Discard Changes in File…", Category: "Git", Keywords: []string{"undo changes", "revert"}}
)

func r8palTop(t *testing.T, entries []paletteEntry, typed string) []string {
	t.Helper()
	return paletteTop(t, entries, typed, paletteContext{})
}

func TestUJR8PaletteLeadingVerbWins(t *testing.T) {
	entries := paletteFixture(r8ShowCommit, r8RepoLog, r8Amend, r8Commit, r8Pull, r8Sync, r8Rename, r8Move, r8Outline)
	for typed, top := range map[string]string{
		"commit":     "Git: Commit…",
		"Commit":     "Git: Commit…",
		"pull":       "Git: Pull",
		"sync":       "Git: Sync",
		"commit all": "Git: Commit…",
	} {
		if rows := r8palTop(t, entries, typed); len(rows) == 0 || rows[0] != top {
			t.Errorf("%q: %q, want %q first", typed, rows, top)
		}
	}
	if rows := r8palTop(t, entries, "commit"); !slices.Contains(rows, "Git: Show This Commit") {
		t.Errorf("other commit commands are still offered: %q", rows)
	}
	if rows := r8palTop(t, entries, "blame"); len(rows) == 0 || rows[0] != "Git: Show This Commit" {
		t.Errorf("a keyword still leads where no title starts with it: %q", rows)
	}
}

func TestUJR8PalettePrintMeansPDF(t *testing.T) {
	entries := paletteFixture(r8ExportHTML, withWords(r8Export, intlKeywords[r8Export.ID]...), withWords(r8ExportPDF, intlKeywords[r8ExportPDF.ID]...))
	for _, typed := range []string{"print", "Print", "printer", "imprimir", "drucken", "imprimer"} {
		if rows := r8palTop(t, entries, typed); len(rows) == 0 || rows[0] != "File: Export as PDF" {
			t.Errorf("%q: %q", typed, rows)
		}
	}
	if rows := r8palTop(t, entries, "export"); len(rows) == 0 || rows[0] != "File: Export…" {
		t.Errorf("export still opens the chooser first: %q", rows)
	}
}

func TestUJR8PaletteGermanPluralsAndSharpS(t *testing.T) {
	entries := paletteFixture(withWords(r8Templates, "vorlage"), r8Outline, r8OpenFile, r8Token, r8Hidden, r8Screen, r8Garden,
		plugin.Command{ID: "x.close", Title: "Close", Category: "File", Keywords: []string{"schließen"}},
		plugin.Command{ID: "x.foot", Title: "Insert Footnote", Category: "Insert", Keywords: []string{"fußnote"}},
		plugin.Command{ID: "x.task", Title: "Show Tasks", Category: "View", Keywords: []string{"aufgabe"}},
		plugin.Command{ID: "x.slides", Title: "New Presentation", Category: "Deck", Keywords: []string{"folie"}})
	for typed, top := range map[string]string{
		"vorlagen":   "File: New from Template…",
		"Vorlagen":   "File: New from Template…",
		"schliessen": "File: Close",
		"schließen":  "File: Close",
		"fussnote":   "Insert: Insert Footnote",
		"Fußnoten":   "Insert: Insert Footnote",
		"aufgaben":   "View: Show Tasks",
		"folien":     "Deck: New Presentation",
		"open":       "File: Open…",
		"token":      "Insert: Insert Token",
		"hidden":     "View: Show Hidden Files",
		"screen":     "View: Full Screen",
		"garden":     "View: Garden Notes",
	} {
		if rows := r8palTop(t, entries, typed); len(rows) == 0 || rows[0] != top {
			t.Errorf("%q: %q, want %q first", typed, rows, top)
		}
	}
	for _, pair := range [][2]string{{"open", "op"}, {"token", "tok"}, {"hidden", "hide"}, {"screen", "scream"}, {"garden", "guard"}} {
		if meansAll(pair[0], []string{pair[1]}) {
			t.Errorf("%q must not mean %q", pair[0], pair[1])
		}
	}
}

func TestUJR8PaletteDisabledShowGreyedWithReason(t *testing.T) {
	entries := paletteFixture(r8UndoChanges, r8Redo)
	entries = append(entries, paletteEntry{command: r8Undo, section: "Commands", reason: "Nothing to undo"})
	items := paletteItems(entries, paletteQuery("undo"), paletteContext{})
	rows := ranked(items, paletteQuery("undo"))
	if len(rows) < 2 || rows[0] != "Git: Discard Changes in File…" || !slices.Contains(rows, "Editor: Undo") {
		t.Fatalf("enabled commands lead, the greyed one still shows: %q", rows)
	}
	for _, item := range items {
		if item.Label == "Editor: Undo" {
			if !item.Dimmed || item.Hint != "Nothing to undo" {
				t.Errorf("greyed with the reason: %+v", item)
			}
			if reason, ok := item.Data.(unavailableCommand); !ok || string(reason) != "Nothing to undo" {
				t.Errorf("choosing it explains, it does not run: %#v", item.Data)
			}
		}
	}
	for _, item := range paletteItems(entries, "", paletteContext{}) {
		if item.Label == "Editor: Undo" {
			t.Errorf("with nothing typed, unavailable commands stay out of the list")
		}
	}
}
