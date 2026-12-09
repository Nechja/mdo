package mathlines

import (
	"mdoffice/internal/core/sheet"
	"mdoffice/internal/plugin"
)

func (p *Plugin) declareOptions() {
	declarer, ok := p.h.(plugin.OptionRegistrar)
	if !ok {
		return
	}
	declarer.DeclareOptions(
		plugin.OptionSpec{Key: optionInlineValues, Label: "Inline formula values", Kind: plugin.OptionBool, Default: true,
			Description: "Show each formula's result beside it while writing."},
		plugin.OptionSpec{Key: optionMaxDecimals, Label: "Decimal places", Kind: plugin.OptionInt, Default: sheet.DefaultMaxDecimals, Min: 0, Max: 10,
			Description: "Most decimal places shown for a computed value."},
		plugin.OptionSpec{Key: optionMaxColumnWidth, Label: "Widest column", Kind: plugin.OptionInt, Default: defaultMaxColumn, Min: minColumnWidth, Max: maxManualColumn,
			Description: "Widest a grid column grows on its own, in cells."},
		plugin.OptionSpec{Key: optionTrace, Label: "Trace references", Kind: plugin.OptionBool, Default: true,
			Description: "Colour the cells a formula refers to when a grid opens."},
	)
}
