package mdedit

import "mdoffice/internal/plugin"

func (p *Plugin) declareOptions() {
	if declarer, ok := p.h.(plugin.OptionRegistrar); ok {
		declarer.DeclareOptions(plugin.OptionSpec{Key: autoPairOption, Label: "Auto-pair brackets and quotes", Kind: plugin.OptionBool, Default: true,
			Description: "Type the closing bracket, quote or markup marker along with the opening one."})
	}
}
