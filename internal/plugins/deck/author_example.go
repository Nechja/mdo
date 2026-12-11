package deck

import (
	"mdoffice/internal/core/buffer"
	"mdoffice/internal/core/templates"
	"mdoffice/internal/plugin"
)

const tourOfDeck = "learn/tour-of-deck"

var exampleDeck = func() string {
	t, _ := templates.Builtin(tourOfDeck)
	return t.Body
}()

func (p *Plugin) newExamplePresentation() {
	d := p.h.NewDocument(exampleDeck)
	p.h.RevealPosition(d, buffer.Pos{})
	p.h.FocusEditor()
}

func (p *Plugin) openCreated(d plugin.Document) string {
	p.decks[d.ID()] = true
	p.h.FocusEditor()
	if keys := p.h.CommandKeys(cmdPresent); keys != "" {
		return keys + " presents the slides"
	}
	return ""
}
