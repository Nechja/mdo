package ui

import "mdoffice/internal/plugin"

var (
	_ plugin.PluginDirectory = (*host)(nil)
	_ plugin.TerminalInfo    = (*host)(nil)
)

func (h *host) PluginStatuses() []plugin.PluginStatus {
	out := make([]plugin.PluginStatus, 0, len(h.m.opts.Plugins))
	for _, p := range h.m.opts.Plugins {
		manifest := p.Manifest()
		failed := h.Registry.Failed(manifest.ID)
		out = append(out, plugin.PluginStatus{
			Manifest: manifest,
			Active:   !failed && !h.Registry.Disabled(manifest.ID),
			Failed:   failed,
		})
	}
	return out
}

func (h *host) EnhancedKeyboard() bool { return h.m.enhancedKeys }
