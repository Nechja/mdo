package links

import (
	"mdoffice/internal/icons"
	"mdoffice/internal/plugin"
)

type backlinkCounts struct {
	path       string
	generation int
	count      int
	known      bool
}

func (p *Plugin) backlinkCount(file string) int {
	c := &p.counts
	if !c.known || c.path != file || c.generation != p.sync.generation {
		*c = backlinkCounts{path: file, generation: p.sync.generation, count: len(p.h.Vault().Backlinks(file)), known: true}
	}
	return c.count
}

func (p *Plugin) registerStatus() {
	p.h.AddStatusSegment(plugin.StatusSegment{
		ID: ID + ".backlinks", Side: plugin.SideRight, Priority: plugin.StatusPriorityLinks, Reserve: p.backlinkReserve(),
		Text:    p.backlinkStatus(func(count int) bool { return count > 0 }),
		OnClick: p.toggleBacklinks,
	})
	p.h.AddStatusSegment(plugin.StatusSegment{
		ID: ID + ".no-backlinks", Side: plugin.SideRight, Priority: plugin.StatusPriorityEmptyCounter, Position: plugin.StatusPriorityLinks,
		Reserve: p.backlinkReserve(),
		Text:    p.backlinkStatus(func(count int) bool { return count == 0 }),
		OnClick: p.toggleBacklinks,
	})
}

func (p *Plugin) backlinkReserve() string {
	return p.h.Icons().Glyph(icons.Link) + " " + plural(0, "backlink")
}

func (p *Plugin) backlinkStatus(shown func(count int) bool) func() string {
	return func() string {
		d, ok := p.activeNote()
		if !ok || p.h.ActiveViewID(d) != "" {
			return ""
		}
		count := p.backlinkCount(d.Path())
		if !shown(count) {
			return ""
		}
		return p.h.Icons().Glyph(icons.Link) + " " + plural(count, "backlink")
	}
}
