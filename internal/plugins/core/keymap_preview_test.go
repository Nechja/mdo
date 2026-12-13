package core

import (
	"strings"
	"testing"

	"mdoffice/internal/core/settings"
	"mdoffice/internal/plugin"
)

type previewHost struct {
	plugin.Host
	cmds []plugin.Command
}

func (h previewHost) Commands() []plugin.Command { return h.cmds }

func TestKeymapPreviewListsRealBindingsForAllPresets(t *testing.T) {
	p := &Plugin{
		h: previewHost{
			cmds: []plugin.Command{
				{ID: "view.command-palette", Title: "Command Palette…", Keys: []string{"ctrl+k", "f1"}},
				{ID: "file.save", Title: "Save", Keys: []string{"ctrl+s"}},
				{ID: "editor.cursor-down", Title: "Move Down", Keys: []string{"down"}},
				{ID: "find.replace", Title: "Replace…", Keys: []string{"ctrl+r"}},
			},
		},
	}

	wants := map[string]string{
		settings.KeymapMDOBasic:   "Ctrl+K",
		settings.KeymapThePro:     "Alt+J",
		settings.KeymapPrettyCool: "Ctrl+H",
		settings.KeymapTheWizard:  "Alt+X",
	}
	for _, preset := range settings.Keymaps {
		lines := p.keymapPreview(preset)
		joined := strings.Join(lines, "\n")
		if !strings.Contains(joined, settings.KeymapLabel(preset)) {
			t.Errorf("preset %q preview missing label: %s", preset, joined)
		}
		if want := wants[preset]; !strings.Contains(joined, want) {
			t.Errorf("preset %q preview missing expected shortcut %q:\n%s", preset, want, joined)
		}
		if len(lines) < 4 {
			t.Errorf("preset %q preview too short (%d lines)", preset, len(lines))
		}
	}
}
