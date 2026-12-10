package ui

import (
	"strings"

	"mdoffice/internal/core/settings"
	"mdoffice/internal/plugin"
)

var folderLabels = map[string]string{
	settings.FolderNotes:     "Folder for new notes",
	settings.FolderTemplates: "Templates folder",
	settings.FolderExports:   "Exports folder",
	settings.FolderDaily:     "Daily notes folder",
	settings.FolderDailyNote: "Daily note template",
}

func (m *Model) configuredFolders() settings.Folder {
	folders := settings.FolderOf(m.settings)
	for _, declared := range m.registry.DeclaredOptions() {
		for _, spec := range declared.Options {
			key := settings.FolderKeyFor("plugins." + declared.Plugin + "." + spec.Key)
			if _, set := folders[key]; key == "" || set {
				continue
			}
			if def, ok := spec.Default.(string); ok {
				folders[key] = def
			}
		}
	}
	if folders[settings.FolderTemplates] == "" {
		folders[settings.FolderTemplates] = settings.DefaultTemplatesFolder
	}
	folders[settings.FolderExports] = m.settings.Notes.ExportsDir()
	return folders
}

func movedTo(value, from, to string, anyCase bool) (string, bool) {
	same := func(a, b string) bool { return a == b || anyCase && strings.EqualFold(a, b) }
	switch {
	case value == "" || from == "":
		return "", false
	case same(value, from):
		return to, true
	case len(value) > len(from) && value[len(from)] == '/' && same(value[:len(from)], from):
		return to + value[len(from):], true
	}
	return "", false
}

func hiddenOrOutside(rel string) bool {
	if strings.HasPrefix(rel, "/") || rel == "" {
		return true
	}
	for _, part := range strings.Split(rel, "/") {
		if strings.HasPrefix(part, ".") {
			return true
		}
	}
	return false
}

func (m *Model) followRenamedFolder(oldPath, newPath string) {
	from, to := m.workspace.Rel(oldPath), m.workspace.Rel(newPath)
	if hiddenOrOutside(from) || hiddenOrOutside(to) {
		return
	}
	moved := settings.Folder{}
	var said []string
	for _, key := range settings.FolderKeys() {
		value, ok := m.configuredFolders()[key]
		if !ok || key == settings.FolderDailyDate {
			continue
		}
		if next, hit := movedTo(value, from, to, key == settings.FolderTemplates); hit {
			moved[key] = next
			if label := folderLabels[key]; label != "" && next != "" {
				said = append(said, label+" is now "+next)
			}
		}
	}
	if len(moved) == 0 {
		return
	}
	if err := m.updateSettings(func(s *settings.Settings) { *s = moved.Apply(*s) }); err != nil {
		m.toast(plugin.ToastError, "Could not update the folder settings: "+err.Error())
		return
	}
	m.toast(plugin.ToastInfo, strings.Join(said, " · "))
}
