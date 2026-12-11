package pixels

import (
	"mdoffice/internal/core/settings"
	"mdoffice/internal/plugin"
)

const (
	optionDecorations = "write_previews"
	optionFoldSource  = "fold_source"
)

func (p *Plugin) declareOptions() {
	p.h.DeclareOptions(plugin.OptionSpec{
		Key: optionDecorations, Label: "Pictures in Write", Kind: plugin.OptionBool, Default: true,
		Description: "Render pixels blocks inline while writing.",
	}, plugin.OptionSpec{
		Key: optionFoldSource, Label: "Fold picture text in Write", Kind: plugin.OptionBool, Default: true,
		Description: "Fold pixels source behind the image (move cursor in or unfold to edit).",
	})
}

func (p *Plugin) readOptions() {
	p.decorations = true
	p.decorations = p.h.Options().Bool(optionDecorations, p.decorations)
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
