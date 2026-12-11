package core

import (
	"testing"

	"mdoffice/internal/plugin"
)

var checkUpdates = plugin.Command{ID: "updates.check", Title: "Check for Updates…", Category: "Help", Keywords: []string{"update", "upgrade", "new version", "latest", "release"}}

func TestUJPaletteFindsCheckForUpdatesInEveryLanguageWithoutStealingNew(t *testing.T) {
	entries := paletteFixture(withWords(checkUpdates, intlKeywords[checkUpdates.ID]...), withWords(newFile, intlKeywords[newFile.ID]...),
		pullCommand, pushCommand, compareEarly, withWords(preferences, intlKeywords[preferences.ID]...), shortcuts, toggleTask)
	for _, typed := range []string{"update", "updates", "upgrade", "new version", "latest", "latest version", "check for updates",
		"mise à jour", "mettre a jour", "aktualisieren", "neueste Version", "actualizar", "actualización", "última versión"} {
		if rows := paletteTop(t, entries, typed, paletteContext{}); len(rows) == 0 || rows[0] != "Help: Check for Updates…" {
			t.Errorf("%q: %q", typed, rows)
		}
	}
	for _, typed := range []string{"new file", "new note", "nouvelle note", "neue Notiz", "nueva nota"} {
		if rows := paletteTop(t, entries, typed, paletteContext{}); len(rows) == 0 || rows[0] != "File: New File" {
			t.Errorf("%q: %q", typed, rows)
		}
	}
	for typed, want := range map[string]string{"git pull": "Git: Pull", "previous version": "Edit: Compare with Previous Version…"} {
		if rows := paletteTop(t, entries, typed, paletteContext{}); len(rows) == 0 || rows[0] != want {
			t.Errorf("%q: %q", typed, rows)
		}
	}
}
