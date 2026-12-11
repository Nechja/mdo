package core

import (
	"mdoffice/internal/core/markdown"
	"mdoffice/internal/plugin"
)

type languageSetter interface {
	SetLanguage(lang string)
}

func (p *Plugin) registerLanguage() {
	p.documentCommand("view.language", "Change Language Mode…", "View", p.pickLanguage)
}

func languageItems(current string) []plugin.PickItem {
	langs := append([]string{markdown.LanguageMarkdown, markdown.LanguageText}, markdown.Languages()...)
	items := make([]plugin.PickItem, 0, len(langs))
	for _, lang := range langs {
		item := plugin.PickItem{Label: markdown.LanguageLabel(lang), Data: lang, Current: lang == current}
		if lang == markdown.LanguageMarkdown || lang == markdown.LanguageText {
			item.Boost = 1
		}
		items = append(items, item)
	}
	return items
}

func (p *Plugin) pickLanguage(d plugin.Document) {
	p.h.Pick(plugin.PickOptions{
		Title: "Language Mode", Placeholder: "Select a language for " + d.Name(), Items: languageItems(d.Markdown().Language()),
		OnAccept: func(item plugin.PickItem) {
			lang := item.Data.(string)
			if s, ok := d.(languageSetter); ok {
				s.SetLanguage(lang)
			} else {
				d.Markdown().SetLanguage(lang)
			}
			p.syncCodeView(d)
			p.h.Redraw()
		},
	})
}
