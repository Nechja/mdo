package ui

import (
	"path"
	"strings"

	"mdoffice/internal/core/settings"
	"mdoffice/internal/icons"
)

const (
	folderSetupCommand = "settingsui.folder"
	welcomeFolderWidth = 24
)

func (m *Model) shortHome(dir string) string {
	if home := strings.TrimSuffix(m.opts.Getenv("HOME"), "/"); home != "" && (dir == home || strings.HasPrefix(dir, home+"/")) {
		return "~" + dir[len(home):]
	}
	return dir
}

func (m *Model) folderSetUp() bool {
	info, err := m.opts.FS.Stat(path.Join(m.workspace.Root(), settings.FolderFile))
	return err == nil && !info.IsDir()
}

func (m *Model) welcomeFolder() []welcomeAction {
	cmd, ok := m.registry.Command(folderSetupCommand)
	var run func()
	if ok {
		run = func() { m.runCommand(folderSetupCommand) }
	}
	where := m.shortHome(m.workspace.Root())
	if len(where) > welcomeFolderWidth {
		where = path.Base(where)
	}
	label := "Opened " + where
	if m.opts.VaultReason != "" {
		label += " (" + m.opts.VaultReason + ")"
	}
	out := []welcomeAction{{icon: m.icons.Glyph(icons.Folder), label: label, run: run}}
	if ok && !m.folderSetUp() {
		out = append(out, welcomeAction{icon: m.icons.Glyph(icons.Settings), label: cmd.Title, run: run})
	}
	return out
}
