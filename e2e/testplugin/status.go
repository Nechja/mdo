package testplugin

import (
	"fmt"

	"mdoffice/internal/core/theme"
	"mdoffice/internal/icons"
	"mdoffice/internal/plugin"
)

func (p *Plugin) registerStatus() {
	h := p.h
	h.AddStatusSegment(plugin.StatusSegment{
		ID: ID + ".clicks", Side: plugin.SideLeft, Priority: 50, Role: theme.StatusAccent, HasRole: true,
		Text: func() string {
			return fmt.Sprintf("%s clicks %d", h.Icons().Glyph(icons.Plugin), p.counters.statusClicks)
		},
		OnClick: func() { p.counters.statusClicks++ },
	})
	h.AddStatusSegment(plugin.StatusSegment{
		ID: ID + ".runs", Side: plugin.SideLeft, Priority: 40,
		Text: func() string {
			return fmt.Sprintf("global %d editor %d", p.counters.globalRuns, p.counters.editorRuns)
		},
	})
	h.AddStatusSegment(plugin.StatusSegment{
		ID: ID + ".quiet", Side: plugin.SideRight, Priority: 5,
		Text: func() string {
			return fmt.Sprintf("idle %d debounced %d", p.counters.idleRuns, p.counters.debounceRuns)
		},
	})
	h.AddStatusSegment(plugin.StatusSegment{
		ID: ID + ".moves", Side: plugin.SideRight, Priority: 4, Role: theme.StatusMuted, HasRole: true,
		Text: func() string { return fmt.Sprintf("moves %d", p.counters.cursorMoves) },
	})
	h.AddStatusSegment(plugin.StatusSegment{
		ID: ID + ".hidden-when-empty", Side: plugin.SideRight, Priority: 3,
		Text: func() string {
			if p.counters.checkedToggle {
				return "flag on"
			}
			return ""
		},
	})
}
