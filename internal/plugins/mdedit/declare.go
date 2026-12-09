package mdedit

import "mdoffice/internal/plugin"

func (p *Plugin) declareOptions() {
	p.h.DeclareOptions(plugin.OptionSpec{Key: autoPairOption, Label: "Auto-pair brackets and quotes", Kind: plugin.OptionBool, Default: true,
		Description: "Type the closing bracket, quote or markup marker along with the opening one."})
}
