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
	folderQuickCommand = "settingsui.folder-quick"
	folderPageCommand  = "settingsui.folder-page"
	backUpNowCommand   = "git.back-up-now"
	welcomeFolderWidth = 24
)

func (m *Model) shortHome(dir string) string {
	if home := strings.TrimSuffix(m.opts.Getenv("HOME"), "/"); home != "" && (dir == home || strings.HasPrefix(dir, home+"/")) {
		return "~" + dir[len(home):]
	}
	return dir
}

func (m *Model) welcomeFolder() []welcomeAction {
	var run func()
	if m.commandActive(folderPageCommand) {
		run = func() { m.runCommand(folderPageCommand) }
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
	if cmd, ok := m.registry.Command(folderSetupCommand); ok && m.offerFolderSetUp() {
		out = append(out, welcomeAction{icon: m.icons.Glyph(icons.Settings), label: cmd.Title, hint: "Delete hides this",
			run: func() { m.runCommand(folderQuickCommand) }, dismiss: m.hideFolderSetUp})
	}
	return out
}

func (m *Model) offerFolderSetUp() bool {
	if !m.commandActive(folderSetupCommand) || slices.Contains(m.session.FolderSetupHidden, m.folderKey()) {
		return false
	}
	facts := m.folderFacts()
	return facts.notes && (!facts.code || m.commandActive(backUpNowCommand))
}

type folderFacts struct {
	root    string
	kind    string
	changes uint64
	known   bool
	code    bool
	notes   bool
}

func (m *Model) folderFacts() folderFacts {
	root, kind, changes := m.workspace.Root(), m.settings.Notes.FolderKind, m.workspace.FolderChanges()
	if f := m.welcome.facts; f.known && f.root == root && f.kind == kind && f.changes == changes {
		return f
	}
	m.welcome.facts = folderFacts{root: root, kind: kind, changes: changes, known: true, code: m.codeProject(root, kind), notes: m.hasNotes()}
	m.workspace.SetShowHidden(m.settings.Vault.HiddenShown(m.welcome.facts.code))
	return m.welcome.facts
}

func (m *Model) syncHidden() {
	if m.workspace == nil {
		return
	}
	root, kind := m.workspace.Root(), m.settings.Notes.FolderKind
	code := false
	if f := m.welcome.facts; f.known && f.root == root && f.kind == kind {
		code = f.code
	} else if root != "" {
		code = settings.CodeProject(settings.Project{Root: root, Kind: kind, Getenv: m.opts.Getenv, Names: m.namesIn})
	}
	m.workspace.SetShowHidden(m.settings.Vault.HiddenShown(code))
}

func (m *Model) namesIn(dir string) []string {
	if m.opts.FS == nil {
		return nil
	}
	infos, _ := m.opts.FS.ReadDir(dir)
	names := make([]string, len(infos))
	for i, info := range infos {
		names[i] = info.Name()
	}
	return names
}

func (m *Model) hasNotes() bool {
	return slices.ContainsFunc(m.workspace.Files(), func(file string) bool { return strings.EqualFold(path.Ext(file), ".md") })
}

func (m *Model) codeProject(root, kind string) bool {
	return settings.CodeProject(settings.Project{Root: root, Kind: kind, Getenv: m.opts.Getenv, Files: m.workspace.Files(), Names: m.namesIn})
}

func (m *Model) folderKey() string { return filepath.Clean(m.workspace.Root()) }

func (m *Model) hideFolderSetUp() {
	m.session.FolderSetupHidden = append(m.session.FolderSetupHidden, m.folderKey())
	m.saveSessionSoon()
	m.toast(plugin.ToastInfo, "Folder set-up hidden here · it stays in the Command Palette")
}

const (
	keepNotesCommand = "settingsui.folder-keep-notes"
	keepCodeCommand  = "settingsui.folder-keep-code"
)

func (m *Model) noticeFolderKind() {
	if m.settings.Notes.FolderKind != "" || m.workspace.Root() == "" {
		return
	}
	kind, message, keep, label := settings.FolderKindNotes, "This folder now looks like a notes folder: it has more notes and sheets than source files", keepCodeCommand, "Keep as Code"
	if m.folderFacts().code {
		kind, message, keep, label = settings.FolderKindCode, "This folder now looks like a code project: it has more source files than notes", keepNotesCommand, "Keep as Notes"
	}
	seen, known := m.session.FolderKindSeen(m.folderKey())
	if known && seen == kind {
		return
	}
	m.session.SetFolderKindSeen(m.folderKey(), kind)
	m.saveSessionSoon()
	if !known {
		return
	}
	if !m.commandActive(keep) {
		m.toast(plugin.ToastInfo, message)
		return
	}
	m.toastWithAction(plugin.ToastInfo, message, label, func() { m.runCommand(keep) })
}

func (m *Model) showFolderNotice() {
	if m.opts.FolderNotice == "" {
		return
	}
	file := path.Join(m.workspace.Root(), settings.FolderFile)
	m.toastWithAction(plugin.ToastWarn, m.opts.FolderNotice, "Open "+settings.FolderFile, func() {
		if _, err := m.openPath(file); err != nil {
			m.toast(plugin.ToastError, "Could not open "+settings.FolderFile+": "+m.pathProblem(err, settings.FolderFile))
		}
	})
}
