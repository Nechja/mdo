package testplugin

import (
	"strconv"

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
	p.documentCommand("long-hover", "Show a Long Hover at the Cursor", func(d plugin.Document) {
		lines := make([]string, 60)
		for i := range lines {
			lines[i] = "hover line " + strconv.Itoa(i+1)
		}
		p.h.ShowHover(d, d.Buffer().Cursor(), plugin.Hover{Title: "Long", Lines: lines})
	})
	p.documentCommand("hover-first-heading", "Show a Hover at the Top of the Document", func(d plugin.Document) {
		p.h.ShowHover(d, buffer.Pos{}, plugin.Hover{Title: "Pinned", Lines: []string{"Shown by ShowHover"}})
	})
}
