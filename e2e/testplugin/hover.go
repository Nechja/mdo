package testplugin

import (
	"mdoffice/internal/core/buffer"
	"mdoffice/internal/plugin"
)

func (p *Plugin) registerHover() {
	p.h.AddHoverProvider(func(d plugin.Document, pos buffer.Pos) (plugin.Hover, bool) {
		m, ok := misspellingAt(d, pos)
		if !ok {
			return plugin.Hover{}, false
		}
		return plugin.Hover{
			Range: m.textRange(),
			Title: "Spelling",
			Lines: []string{"“" + misspelledWord + "” is not a word.", "Did you mean “" + m.suggestion + "”?"},
		}, true
	})
	p.documentCommand("hover-first-heading", "Show a Hover at the Top of the Document", func(d plugin.Document) {
		p.h.ShowHover(d, buffer.Pos{}, plugin.Hover{Title: "Pinned", Lines: []string{"Shown by ShowHover"}})
	})
}
