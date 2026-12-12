package builtin

import (
	gitcli "mdoffice/internal/adapters/git"
	"mdoffice/internal/adapters/llm"
	"mdoffice/internal/adapters/lsp"
	voiceadapter "mdoffice/internal/adapters/voice"
	"mdoffice/internal/plugin"
	codeplugin "mdoffice/internal/plugins/code"
	"mdoffice/internal/plugins/core"
	"mdoffice/internal/plugins/daily"
	"mdoffice/internal/plugins/deck"
	"mdoffice/internal/plugins/diagrams"
	"mdoffice/internal/plugins/export"
	"mdoffice/internal/plugins/find"
	"mdoffice/internal/plugins/git"
	"mdoffice/internal/plugins/grammar"
	"mdoffice/internal/plugins/images"
	"mdoffice/internal/plugins/links"
	"mdoffice/internal/plugins/mathlines"
	"mdoffice/internal/plugins/mdedit"
	"mdoffice/internal/plugins/outline"
	"mdoffice/internal/plugins/pixels"
	"mdoffice/internal/plugins/settingsui"
	"mdoffice/internal/plugins/spell"
	"mdoffice/internal/plugins/themestudio"
	"mdoffice/internal/plugins/updates"
	voiceplugin "mdoffice/internal/plugins/voice"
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
		grammar.New(llm.NewPort()),
		mathlines.New(),
		deck.New(),
		pixels.New(),
		diagrams.New(),
		images.New(),
		themestudio.New(),
		settingsui.New(),
		export.New(),
		updates.New(),
		git.New(gitcli.NewPort()),
		codeplugin.New(lsp.New(lsp.Options{})),
		voiceplugin.New(voiceadapter.NewPort()),
	}
}
