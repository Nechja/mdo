package settingsui_test

import (
	"testing"

	"mdoffice/internal/adapters/clipboard"
	"mdoffice/internal/adapters/config"
	"mdoffice/internal/adapters/history"
	"mdoffice/internal/adapters/osfs"
	"mdoffice/internal/app"
	"mdoffice/internal/core/settings"
	"mdoffice/internal/core/theme"
	"mdoffice/internal/plugin"
	plugcore "mdoffice/internal/plugins/core"
	plugfind "mdoffice/internal/plugins/find"
	pluglinks "mdoffice/internal/plugins/links"
	plugmdedit "mdoffice/internal/plugins/mdedit"
	plugoutline "mdoffice/internal/plugins/outline"
	"mdoffice/internal/plugins/settingsui"
	"mdoffice/internal/ui"
	"mdoffice/internal/ui/keys"
)

type captureHost struct {
	host plugin.Host
}

func (c *captureHost) Manifest() plugin.Manifest { return plugin.Manifest{ID: "probe"} }
func (c *captureHost) Activate(h plugin.Host)    { c.host = h }

func TestEveryKeymapPresetCommandIsRegistered(t *testing.T) {
	root := t.TempDir()
	state := t.TempDir()
	cfg := settings.Default()
	fsys := osfs.New(root)
	store := config.New(config.Paths{ConfigDir: state, StateDir: state})
	ws := app.NewWorkspace(app.Options{
		FS:       fsys,
		Root:     root,
		StateDir: state,
		History:  history.New(fsys, state),
		Settings: func() settings.Settings { return cfg },
	})
	probe := &captureHost{}
	ui.New(ui.Options{
		Workspace: ws,
		Store:     store,
		Settings:  cfg,
		Themes:    theme.NewRegistry(),
		Clipboard: clipboard.NewMemory(),
		FS:        fsys,
		StateDir:  state,
		Version:   "test",
		Plugins: []plugin.Plugin{
			plugcore.New(),
			plugfind.New(),
			pluglinks.New(),
			plugmdedit.New(),
			plugoutline.New(),
			settingsui.New(),
			probe,
		},
	})
	known := map[string]bool{}
	for _, cmd := range probe.host.Commands() {
		known[cmd.ID] = true
	}
	for _, preset := range settings.Keymaps {
		for cmdID := range keys.PresetBindings(preset) {
			if !known[cmdID] {
				t.Errorf("preset %q references unknown command ID %q", preset, cmdID)
			}
		}
	}
}
