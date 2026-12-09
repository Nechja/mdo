package testplugin

import (
	"strings"

	"mdoffice/internal/core/buffer"
	"mdoffice/internal/plugin"
)

const (
	listMarker            = "- "
	listContinuationOrder = 100
	enterObserverOrder    = 10
)

func (p *Plugin) registerKeyInterceptors() {
	p.h.AddKeyInterceptor(enterObserverOrder, p.observeEnter)
	p.h.AddKeyInterceptor(listContinuationOrder, p.continueList)
}

func (p *Plugin) continueList(d plugin.Document, e plugin.KeyEvent) bool {
	if e.Key != "enter" {
		return false
	}
	b := d.Buffer()
	cur := b.Cursor()
	line := b.Line(cur.Line)
	if b.HasSelection() || !strings.HasPrefix(line, listMarker) || cur.Col != len(line) {
		return false
	}
	if line == listMarker {
		p.report("End list", d.Apply([]buffer.Edit{{Range: buffer.Range{Start: buffer.Pos{Line: cur.Line}, End: cur}}}))
		p.events.add("list ended")
		return true
	}
	b.InsertText("\n" + listMarker)
	p.events.add("list continued")
	return true
}

func (p *Plugin) observeEnter(d plugin.Document, e plugin.KeyEvent) bool {
	if e.Key == "enter" {
		p.events.add("unhandled enter reached the low-priority interceptor")
	}
	return false
}
