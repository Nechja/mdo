package builtin

import (
	"mdoffice/internal/plugin"
	"mdoffice/internal/plugins/core"
	"mdoffice/internal/plugins/daily"
	"mdoffice/internal/plugins/deck"
	"mdoffice/internal/plugins/export"
	"mdoffice/internal/plugins/find"
	"mdoffice/internal/plugins/grammar"
	"mdoffice/internal/plugins/links"
	"mdoffice/internal/plugins/mathlines"
	"mdoffice/internal/plugins/mdedit"
	"mdoffice/internal/plugins/outline"
	"mdoffice/internal/plugins/pixels"
	"mdoffice/internal/plugins/settingsui"
	"mdoffice/internal/plugins/spell"
	"mdoffice/internal/plugins/themestudio"
	"mdoffice/internal/plugins/wordcount"
)

func Plugins() []plugin.Plugin {
	return []plugin.Plugin{
		core.New(),
		wordcount.New(),
		find.New(),
		mdedit.New(),
		outline.New(),
		links.New(),
		daily.New(),
		spell.New(),
		grammar.New(),
		mathlines.New(),
		deck.New(),
		pixels.New(),
		themestudio.New(),
		settingsui.New(),
		export.New(),
	}
}
