package testplugin

import (
	"fmt"
	"time"

	"mdoffice/internal/core/settings"
	"mdoffice/internal/core/theme"
	"mdoffice/internal/plugin"
	"mdoffice/internal/ui/draw"
)

var depthNames = map[draw.Depth]string{draw.DepthTrue: "true", draw.Depth256: "256", draw.Depth16: "16"}

const idleDelay = 600 * time.Millisecond

var documentEventNames = map[plugin.DocumentEventKind]string{
	plugin.DocumentOpened:    "opened",
	plugin.DocumentChanged:   "changed",
	plugin.DocumentSaved:     "saved",
	plugin.DocumentClosed:    "closed",
	plugin.DocumentActivated: "activated",
	plugin.DocumentRenamed:   "renamed",
}

func (p *Plugin) registerListeners() {
	p.h.AddDocumentListener(p.logDocumentEvent)
	p.command("clear-events", "Clear the Event Log", p.events.clear)
	p.h.AddCursorListener(func(plugin.Document) { p.counters.cursorMoves++ })
	p.h.AddIdleListener(idleDelay, func() { p.counters.idleRuns++ })
	p.h.AddThemeListener(func(t *theme.Theme) { p.events.add("theme %s", t.ID) })
	p.h.AddSettingsListener(func(s settings.Settings) { p.events.add("settings wrap=%v", s.Editor.SoftWrap) })
	p.command("color-depth", "Report the Colour Depth", func() {
		depth, mono := p.h.ColorDepth()
		p.h.SetStatusMessage(fmt.Sprintf("colour depth %s mono %v", depthNames[depth], mono))
	})
	p.h.AddVaultListener(func() { p.events.add("vault indexed %d notes", p.h.Vault().Len()) })
}

func (p *Plugin) logDocumentEvent(e plugin.DocumentEvent) {
	name := documentEventNames[e.Kind]
	if e.Kind == plugin.DocumentChanged {
		c := e.Change
		p.events.addChange("%s lines %d-%d now %d-%d", e.Doc.Name(), c.FirstLine+1, c.OldLastLine+1, c.FirstLine+1, c.NewLastLine+1)
		return
	}
	p.events.add("%s %s", name, e.Doc.Name())
}
