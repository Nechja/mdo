package ui

import (
	"path"
	"path/filepath"
	"slices"
	"strings"

	"mdoffice/internal/core/settings"
	"mdoffice/internal/icons"
	"mdoffice/internal/plugin"
)

const (
	folderSetupCommand = "settingsui.folder"
	backUpNowCommand   = "git.back-up-now"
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
	if ok && m.offerFolderSetUp() {
		out = append(out, welcomeAction{icon: m.icons.Glyph(icons.Settings), label: cmd.Title, hint: "Del hides", run: run, dismiss: m.hideFolderSetUp})
	}
	return out
}

func (m *Model) offerFolderSetUp() bool {
	if m.folderSetUp() || slices.Contains(m.session.FolderSetupHidden, m.folderKey()) {
		return false
	}
	return !m.codeFolder() || m.commandActive(backUpNowCommand)
}

func (m *Model) codeFolder() bool {
	root := m.workspace.Root()
	for _, name := range append([]string{".git"}, projectMarkers...) {
		if _, err := m.opts.FS.Stat(path.Join(root, name)); err == nil {
			return true
		}
	}
	return false
}

func (m *Model) folderKey() string { return filepath.Clean(m.workspace.Root()) }

func (m *Model) hideFolderSetUp() {
	m.session.FolderSetupHidden = append(m.session.FolderSetupHidden, m.folderKey())
	m.saveSessionSoon()
	m.toast(plugin.ToastInfo, "Folder set-up hidden here · it stays in the Command Palette")
}
