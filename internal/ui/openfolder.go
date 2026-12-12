package ui

import (
	"path/filepath"

	"mdoffice/internal/plugin"
)

func (m *Model) Relaunch() string { return m.relaunch }

func (m *Model) openFolder(dir string) {
	if dir == "" {
		return
	}
	dir = filepath.Clean(dir)
	if dir == filepath.Clean(m.workspace.Root()) {
		m.setStatus("Already open")
		return
	}
	m.unlessAnEditIsOpen(m.tabs, func() { m.switchFolderNow(dir) })
}

func (m *Model) switchFolderNow(dir string) {
	reopen := m.closeViewsBeforeLeaving(m.tabs)
	m.saveBeforeLeaving(m.tabs)
	finish := func() {
		m.relaunch = dir
		m.wrapUp()
	}
	if m.keptEveryEdit() {
		finish()
		return
	}
	m.recovery.paths = nil
	finish = func() {
		m.workspace.DiscardAllRecovery()
		m.relaunch = dir
		m.wrapUp()
	}
	dirty := m.dirtyTabs(m.tabs)
	if len(dirty) < 2 {
		m.switchNext(dirty, finish, reopen)
		return
	}
	m.confirmUnsavedMany(dirty, "switching", finish, func() { m.switchNext(dirty, finish, reopen) }, reopen)
}

func (m *Model) keptEveryEdit() bool {
	dirty := 0
	for _, d := range m.workspace.Documents() {
		if d.Modified() {
			dirty++
		}
	}
	if dirty == 0 {
		return true
	}
	m.recovery.paths = m.workspace.WriteRecovery()
	return m.workspace.RecoveryError() == nil && len(m.recovery.paths) == dirty
}

func (m *Model) switchNext(dirty []*tab, finish, cancelled func()) {
	for i, t := range dirty {
		if m.tabPosition(t) < 0 || !t.doc.Modified() {
			continue
		}
		m.activateTab(m.tabPosition(t))
		m.confirmUnsaved(t, func() { m.switchNext(dirty[i+1:], finish, cancelled) }, cancelled, nil)
		return
	}
	finish()
}

func (m *Model) recentFolders() []plugin.RecentFolder {
	return plugin.RecentFolderList(m.session.RecentVaults, m.workspace.Root(), m.homeDir(), func(dir string) bool {
		info, err := m.opts.FS.Stat(dir)
		return err == nil && info.IsDir()
	})
}

func (m *Model) homeDir() string {
	if home := m.opts.Getenv("HOME"); home != "" {
		return home
	}
	return m.opts.Getenv("USERPROFILE")
}

func (m *Model) recentFileLabel(file string) string {
	if rel := m.workspace.Rel(file); !filepath.IsAbs(rel) {
		return rel
	}
	return m.shortHome(file)
}
