package ui

import (
	"errors"
	"mdoffice/internal/core/markdown"
	"mdoffice/internal/core/settings"
	"mdoffice/internal/core/theme"
	"mdoffice/internal/icons"
	"mdoffice/internal/plugin"
	"mdoffice/internal/ui/keys"
	"reflect"
)

func (m *Model) updateSettings(change func(s *settings.Settings)) error {
	next := m.settings
	next.Keybindings = cloneBindings(m.settings.Keybindings)
	next.Plugins = clonePlugins(m.settings.Plugins)
	change(&next)
	next.Validate()
	if m.settingsSaved(next) {
		return nil
	}
	m.settings = next
	m.applySettings()
	err := m.saveSettings(next)
	if err != nil {
		m.opts.Logf("save settings: %v", err)
	}
	m.registry.NotifySettings(next)
	return err
}

func (m *Model) settingsSaved(next settings.Settings) bool {
	return !m.settingsUnsaved && reflect.DeepEqual(next, m.settings)
}

func (m *Model) saveSettings(next settings.Settings) error {
	err := m.opts.Store.SaveSettings(next)
	m.settingsUnsaved = err != nil
	return err
}

func cloneBindings(in map[string][]string) map[string][]string {
	out := make(map[string][]string, len(in))
	for k, v := range in {
		out[k] = append([]string(nil), v...)
	}
	return out
}

func clonePlugins(in map[string]settings.Plugin) map[string]settings.Plugin {
	out := make(map[string]settings.Plugin, len(in))
	for k, v := range in {
		out[k] = v
	}
	return out
}

func (m *Model) useIcons(set icons.Set) {
	m.icons = set
	keys.ShowArrowsAs(keys.ArrowNames{
		Up: set.Glyph(icons.ArrowUp), Down: set.Glyph(icons.ArrowDown),
		Left: set.Glyph(icons.ArrowLeft), Right: set.Glyph(icons.ArrowRight),
	})
}

func (m *Model) applySettings() {
	m.useIcons(icons.Resolve(m.settings.UI.Icons, m.opts.Getenv))
	m.applyDensity()
	for _, t := range m.tabs {
		if t.welcome {
			continue
		}
		t.ed.SetConfig(m.editorConfigFor(t.doc))
		opts := t.doc.Buffer().Options()
		opts.TabWidth, opts.IndentWidth, opts.UseTabs = m.settings.Editor.TabWidth, m.settings.Editor.TabWidth, !m.settings.Editor.SoftTabs || markdown.WantsHardTabs(t.doc.Markdown().Language())
		t.doc.Buffer().SetOptions(opts)
	}
	m.docks[plugin.DockLeft].visible = m.settings.Sidebar.Visible && !m.sidebarMadeRoom
	m.docks[plugin.DockLeft].size = m.settings.Sidebar.Width
	m.applyKeybindings()
	if f, ok := m.opts.FS.(outsideLinkFollower); ok && f.FollowOutsideLinks(m.settings.Vault.FollowOutsideSymlinks) {
		m.queue(m.scanVaultCmd())
	}
	m.syncHidden()
}

type outsideLinkFollower interface {
	FollowOutsideLinks(on bool) bool
	OutsideLinks() []string
}

func (m *Model) hintOutsideLinks() {
	f, ok := m.opts.FS.(outsideLinkFollower)
	if !ok || m.outsideHinted || m.settings.Vault.FollowOutsideSymlinks {
		return
	}
	if links := f.OutsideLinks(); len(links) > 0 {
		m.outsideHinted = true
		m.setStatus("Linked folder " + terminalSafe(links[0]) + " is outside the notes folder and isn't indexed (Preferences ▸ This Folder)")
	}
}

func (m *Model) setTheme(id string, persist bool) error {
	t, ok := m.themes.Get(theme.NormalizeID(id))
	if !ok {
		return errors.New("unknown theme " + id)
	}
	m.theme, m.preview = t, nil
	m.invalidateEditors()
	m.registry.NotifyTheme(t)
	if !persist {
		return nil
	}
	m.session.LastTheme = t.ID
	return m.updateSettings(func(s *settings.Settings) { s.Theme = t.ID })
}

func (m *Model) previewTheme(owner string, t *theme.Theme) {
	m.preview, m.previewOwner = t, owner
	m.invalidateEditors()
}

func (m *Model) invalidateEditors() {
	m.registry.InvalidateDecorations()
	for _, t := range m.tabs {
		if !t.welcome {
			t.ed.Invalidate()
		}
	}
}
