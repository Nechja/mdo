package settingsui

import (
	"mdoffice/internal/core/settings"
	"mdoffice/internal/plugin"
)

const (
	ID          = "settingsui"
	openCommand = "settingsui.open"
	keysCommand = "settingsui.keyboard"
)

type Plugin struct {
	h      plugin.Host
	dialog *dialog
	handle plugin.OverlayHandle

	guideHandle plugin.OverlayHandle
}

func New() *Plugin { return &Plugin{} }

func (p *Plugin) Manifest() plugin.Manifest {
	return plugin.Manifest{ID: ID, Name: "Preferences", Description: "A Preferences dialog for every setting, key binding and plugin"}
}

func (p *Plugin) Activate(h plugin.Host) {
	p.h = h
	h.AddCommand(plugin.Command{
		ID: openCommand, Title: "Preferences…", Category: "File",
		Keys:     []string{"shift+f9", "ctrl+,"},
		Keywords: []string{"settings", "options", "configure"},
		Run:      p.open,
	})
	h.AddCommand(plugin.Command{
		ID: keysCommand, Title: "Customize Keyboard Shortcuts…", Category: "File",
		Keywords: []string{"keybindings", "rebind", "hotkeys"},
		Run:      p.openKeyboard,
	})
	h.AddCommand(plugin.Command{
		ID: folderCommand, Title: "Set Up This Folder…", Category: "File",
		Keywords: []string{"vault", "daily notes", "templates", "folder settings", ".mdo"},
		Enabled:  func() bool { return canSetUp(h) },
		Run:      p.setUpFromWelcome,
	})
	h.AddCommand(plugin.Command{
		ID: folderSettingsCommand, Title: "Folder Settings…", Category: "File",
		Keywords: []string{"vault", "daily notes", "templates", "set up", ".mdo"},
		Enabled:  func() bool { return !canSetUp(h) },
		Run:      p.openFolder,
	})
	h.AddCommand(plugin.Command{ID: folderQuickCommand, Title: "Set Up This Folder", Category: "File", Hidden: true, Run: p.setUpFromWelcome})
	h.AddCommand(plugin.Command{ID: folderPageCommand, Title: "This Folder", Category: "File", Hidden: true, Run: p.openFolder})
	for id, kind := range map[string]string{keepNotesCommand: settings.FolderKindNotes, keepCodeCommand: settings.FolderKindCode} {
		h.AddCommand(plugin.Command{ID: id, Title: "Keep This Folder's Kind", Category: "File", Hidden: true,
			Enabled: func() bool { return canMarkKind(h) },
			Run: func() {
				if err := markKind(h, kind); err != nil {
					h.Toast(plugin.ToastError, "Could not save the choice: "+plugin.ErrorReason(err))
				}
			}})
	}
	for _, f := range discoverFields() {
		p.addSettingCommand(f.key, f.label, pageOwners[f.page])
	}
	for _, declared := range h.DeclaredOptions() {
		for _, spec := range declared.Options {
			if key := "plugins." + declared.Plugin + "." + spec.Key; settings.FolderKeyFor(key) != "" {
				p.addSettingCommand(key, spec.Label, declared.Plugin)
			}
		}
	}
	h.AddMenuItems(plugin.MenuPreferences, 10, plugin.CommandItem(openCommand))
	h.AddCommand(plugin.Command{
		ID: guideCommand, Title: "Setup Guide…", Category: "Help",
		Keywords: []string{"onboarding", "setup", "set up", "getting started", "first run", "notes folder", "start folder"},
		Run:      func() { p.openGuide(false) },
	})
	h.AddCommand(plugin.Command{ID: guideFirstCommand, Title: "Setup Guide", Category: "Help", Hidden: true, Run: func() { p.openGuide(true) }})
	h.AddMenuItems(plugin.MenuHelp, 10, plugin.CommandItem(guideCommand))
}

const settingCommandPrefix = "settingsui.setting."

func (p *Plugin) addSettingCommand(key, label, owner string) {
	p.h.AddCommand(plugin.Command{ID: settingCommandPrefix + key, Title: label + "…", Category: "Preferences", Keywords: []string{"setting", key},
		Enabled: func() bool { return owner == "" || pluginActive(p.h, owner) },
		Run:     func() { p.openSetting(key) }})
}

func pluginActive(h plugin.Host, id string) bool {
	for _, status := range h.PluginStatuses() {
		if status.Manifest.ID == id {
			return status.Active
		}
	}
	return false
}

func (p *Plugin) openSetting(key string) {
	p.open()
	if p.dialog != nil {
		p.dialog.revealSetting(key)
	}
}

func (p *Plugin) open() {
	if p.handle != nil && p.handle.Open() {
		return
	}
	d := newDialog(p.h)
	p.dialog = d
	themeAtOpen := p.h.Theme().ID
	p.handle = p.h.OpenOverlay(plugin.Overlay{
		Component: d, Title: "Preferences", Modal: true, NoDim: true, DismissOutside: true, Measure: measureDialog,
		OnClose: func() {
			p.dialog, p.handle = nil, nil
			p.keepThemeChosenWhileOpen(themeAtOpen)
		},
	})
	d.close = p.handle.Close
}

func (p *Plugin) keepThemeChosenWhileOpen(atOpen string) {
	live := p.h.Theme().ID
	if live == atOpen || live == p.h.Settings().Theme {
		return
	}
	if err := p.h.SetTheme(live, true); err != nil {
		p.h.Toast(plugin.ToastError, "Preferences: "+err.Error())
	}
}

func (p *Plugin) openKeyboard() {
	p.open()
	if p.dialog != nil {
		p.dialog.showPage(pageKeyboard)
	}
}

func measureDialog(maxW, maxH int) (w, h int) {
	return min(maxW, 96), min(maxH, 28)
}
