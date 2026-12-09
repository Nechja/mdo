package pixels

import (
	"mdoffice/internal/core/settings"
	"mdoffice/internal/plugin"
)

const optionDecorations = "write_previews"

func (p *Plugin) declareOptions() {
	declarer, ok := p.h.(plugin.OptionRegistrar)
	if !ok {
		return
	}
	declarer.DeclareOptions(plugin.OptionSpec{
		Key: optionDecorations, Label: "Pictures in Write", Kind: plugin.OptionBool, Default: true,
		Description: "Draw each pixels block as a picture beside its text while writing.",
	})
}

func (p *Plugin) readOptions() {
	p.decorations = true
	if v, ok := p.h.Option(optionDecorations); ok {
		if enabled, isBool := v.(bool); isBool {
			p.decorations = enabled
		}
	}
}

func (p *Plugin) watchOptions() {
	p.declareOptions()
	p.readOptions()
	p.h.AddSettingsListener(func(settings.Settings) {
		was := p.decorations
		p.readOptions()
		if was != p.decorations {
			p.h.Redraw()
		}
	})
}
