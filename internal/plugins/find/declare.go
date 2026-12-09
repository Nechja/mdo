package find

import "mdoffice/internal/plugin"

func (p *Plugin) declareOptions() {
	declarer, ok := p.h.(plugin.OptionRegistrar)
	if !ok {
		return
	}
	declarer.DeclareOptions(
		plugin.OptionSpec{Key: optionWrap, Label: "Wrap around", Kind: plugin.OptionBool, Default: true,
			Description: "Continue from the top after the last match, and from the bottom before the first."},
		plugin.OptionSpec{Key: optionSeed, Label: "Seed from cursor", Kind: plugin.OptionBool, Default: true,
			Description: "Start a search with the selection or the word under the cursor."},
		plugin.OptionSpec{Key: optionHistory, Label: "History size", Kind: plugin.OptionInt, Default: defaultHistory, Min: 1, Max: 1000,
			Description: "Searches and replacements remembered by the find bar; used from the next start."},
	)
}
