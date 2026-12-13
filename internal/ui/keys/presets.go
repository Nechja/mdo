package keys

import (
	"slices"

	"mdoffice/internal/core/settings"
)

type PresetEntry struct {
	Command string
	Keys    []string
}

func PresetEntries(name string) []PresetEntry {
	bindings := PresetBindings(name)
	if len(bindings) == 0 {
		return nil
	}
	ids := make([]string, 0, len(bindings))
	for id := range bindings {
		ids = append(ids, id)
	}
	slices.Sort(ids)
	entries := make([]PresetEntry, len(ids))
	for i, id := range ids {
		entries[i] = PresetEntry{Command: id, Keys: bindings[id]}
	}
	return entries
}

func PresetBindings(name string) map[string][]string {
	switch settings.NormalizeKeymap(name) {
	case settings.KeymapThePro:
		return clonePreset(theProPreset)
	case settings.KeymapPrettyCool:
		return clonePreset(prettyCoolPreset)
	case settings.KeymapTheWizard:
		return clonePreset(theWizardPreset)
	default:
		return nil
	}
}

func clonePreset(src map[string][]string) map[string][]string {
	out := make(map[string][]string, len(src))
	for id, bindings := range src {
		out[id] = append([]string(nil), bindings...)
	}
	return out
}

var theProPreset = map[string][]string{
	"editor.cursor-left":       {"left", "alt+h"},
	"editor.cursor-down":       {"down", "alt+j"},
	"editor.cursor-up":         {"up", "alt+k"},
	"editor.cursor-right":      {"right", "alt+l"},
	"editor.cursor-word-right": {"ctrl+right", "alt+right", "alt+w"},
	"editor.cursor-word-left":  {"ctrl+left", "alt+left", "alt+b"},
	"editor.cursor-line-start": {"home", "alt+0"},
	"editor.cursor-line-end":   {"end", "alt+$"},
	"editor.cursor-page-down":  {"pgdown", "ctrl+d"},
	"editor.cursor-page-up":    {"pgup", "ctrl+u"},
	"editor.cursor-doc-start":  {"ctrl+home", "alt+g g"},
	"editor.cursor-doc-end":    {"ctrl+end", "alt+shift+g"},
	"editor.undo":              {"ctrl+z", "alt+u"},
	"editor.redo":              {"ctrl+r", "ctrl+y", "ctrl+shift+z"},
	"editor.delete-line":       {"ctrl+shift+k", "alt+d d"},
	"editor.duplicate-line":    {"alt+shift+down"},
	"editor.show-hover":        {"alt+shift+k"},
	"file.open":                {"ctrl+w e"},
	"file.quick-open":          {"ctrl+p"},
	"file.close":               {"ctrl+w c", "ctrl+w q"},
	"view.command-palette":     {"alt+:", "ctrl+shift+p", "f1"},
	"go.previous-tab":          {"ctrl+w h", "ctrl+pgup"},
	"go.next-tab":              {"ctrl+w l", "ctrl+pgdown"},
	"links.back":               {"ctrl+o", "alt+,"},
	"links.forward":            {"ctrl+i", "alt+."},
	"mdedit.italic":            {"alt+y"},
	"find.replace":             {"alt+r", "ctrl+shift+h"},
}

var prettyCoolPreset = map[string][]string{
	"view.command-palette":    {"ctrl+shift+p", "f1"},
	"file.quick-open":         {"ctrl+p"},
	"view.toggle-sidebar":     {"ctrl+b", "ctrl+\\"},
	"mdedit.bold":             {"ctrl+alt+b"},
	"view.zen":                {"ctrl+k z", "f11"},
	"file.close":              {"ctrl+w"},
	"file.reopen-closed-tab":  {"ctrl+shift+t"},
	"file.save":               {"ctrl+s"},
	"file.save-as":            {"ctrl+shift+s"},
	"file.save-all":           {"ctrl+k s"},
	"find.find":               {"ctrl+f"},
	"find.replace":            {"ctrl+h", "ctrl+shift+h"},
	"go.line":                 {"ctrl+g"},
	"outline.go-to-heading":   {"ctrl+shift+o"},
	"settingsui.open":         {"ctrl+,", "shift+f9"},
	"editor.delete-line":      {"ctrl+shift+k"},
	"editor.delete-word-left": {"ctrl+backspace", "alt+backspace"},
	"editor.move-line-up":     {"alt+up"},
	"editor.move-line-down":   {"alt+down"},
	"editor.duplicate-line":   {"alt+shift+down", "ctrl+shift+d"},
	"editor.toggle-comment":   {"ctrl+/"},
}

var theWizardPreset = map[string][]string{
	"file.save":                {"ctrl+x ctrl+s"},
	"file.save-as":             {"ctrl+x ctrl+w"},
	"file.save-all":            {"ctrl+x s"},
	"file.open":                {"ctrl+x ctrl+f"},
	"file.new":                 {"ctrl+x n"},
	"file.close":               {"ctrl+x k"},
	"file.quit":                {"ctrl+x ctrl+c"},
	"file.quick-open":          {"ctrl+x b"},
	"view.command-palette":     {"alt+x", "f1"},
	"view.write":               {"ctrl+x e"},
	"go.next-tab":              {"ctrl+x right", "ctrl+pgdown"},
	"go.previous-tab":          {"ctrl+x left", "ctrl+pgup"},
	"go.line":                  {"alt+g g"},
	"editor.select-all":        {"ctrl+x h"},
	"editor.cursor-right":      {"ctrl+f", "right"},
	"editor.cursor-left":       {"ctrl+b", "left"},
	"editor.cursor-down":       {"ctrl+n", "down"},
	"editor.cursor-up":         {"ctrl+p", "up"},
	"editor.cursor-line-start": {"ctrl+a", "home"},
	"editor.cursor-line-end":   {"ctrl+e", "end"},
	"editor.cursor-word-right": {"alt+f", "ctrl+right"},
	"editor.cursor-word-left":  {"alt+b", "ctrl+left"},
	"editor.cursor-page-down":  {"ctrl+v", "pgdown"},
	"editor.cursor-page-up":    {"alt+v", "pgup"},
	"editor.cursor-doc-start":  {"alt+<", "ctrl+home"},
	"editor.cursor-doc-end":    {"alt+>", "ctrl+end"},
	"editor.delete":            {"ctrl+d", "delete"},
	"editor.delete-line":       {"ctrl+k"},
	"editor.duplicate-line":    {"alt+shift+down"},
	"editor.cut":               {"ctrl+w", "shift+delete"},
	"editor.copy":              {"alt+w", "ctrl+insert"},
	"editor.paste":             {"ctrl+y", "shift+insert"},
	"editor.undo":              {"ctrl+/", "ctrl+x u", "ctrl+z"},
	"editor.redo":              {"ctrl+shift+z", "alt+/"},
	"editor.toggle-comment":    {"alt+;"},
	"mdedit.bold":              {"ctrl+alt+b"},
	"mdedit.strikethrough":     {"ctrl+alt+x"},
	"find.find":                {"ctrl+s"},
	"find.replace":             {"alt+%"},
}
