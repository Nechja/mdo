package testplugin

import "mdoffice/internal/plugin"

func (p *Plugin) registerClicks() {
	p.h.AddClickHandler(p.clickMisspelling)
}

func (p *Plugin) clickMisspelling(e plugin.ClickEvent) bool {
	for _, tag := range e.Tags {
		m, ok := tag.(misspelling)
		if !ok {
			continue
		}
		switch {
		case e.Ctrl:
			p.events.add("ctrl+click on misspelling at %d:%d", m.line+1, m.start+1)
			return true
		case e.Clicks == 2:
			p.fixMisspelling(e.Doc, m)
			p.events.add("double-click fixed misspelling at %d:%d", m.line+1, m.start+1)
			return true
		}
	}
	return false
}
