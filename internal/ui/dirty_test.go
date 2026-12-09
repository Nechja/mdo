package ui

import (
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"

	"mdoffice/internal/plugin"
)

type debouncingPlugin struct {
	host    plugin.Host
	trigger func()
}

func (p *debouncingPlugin) Manifest() plugin.Manifest {
	return plugin.Manifest{ID: "debouncer", Name: "Debouncer"}
}

func (p *debouncingPlugin) Activate(h plugin.Host) {
	p.host = h
	p.trigger = h.Debounce(time.Hour, func() {})
}

func TestTheViewIsOnlyRebuiltWhenSomethingChanged(t *testing.T) {
	p := &debouncingPlugin{}
	h := newHarness(t, map[string]string{"a.md": "# A\n"}, p)
	h.m.Update(pollMsg{})
	if h.m.dirty {
		t.Fatal("an empty poll marked the view dirty")
	}
	p.trigger()
	h.m.Update(timerMsg{id: h.m.scheduler.seq})
	if h.m.dirty {
		t.Fatal("a debounce that only re-armed itself marked the view dirty")
	}
	h.m.Update(tea.KeyPressMsg{Code: 'x', Text: "x"})
	if !h.m.dirty {
		t.Fatal("typing did not mark the view dirty")
	}
	h.m.View()
	if h.m.dirty {
		t.Fatal("rendering did not clear the dirty flag")
	}
	p.host.Redraw()
	h.m.Update(h.m.posts.take(false))
	if !h.m.dirty {
		t.Fatal("a plugin's Redraw did not mark the view dirty")
	}
}

type throttlingPlugin struct {
	trigger func()
	runs    int
}

func (p *throttlingPlugin) Manifest() plugin.Manifest {
	return plugin.Manifest{ID: "throttler", Name: "Throttler"}
}

func (p *throttlingPlugin) Activate(h plugin.Host) {
	p.trigger = h.Throttle(time.Hour, func() { p.runs++ })
}

func TestAThrottleFiresOnItsFirstDeadlineHoweverOftenItIsTriggered(t *testing.T) {
	p := &throttlingPlugin{}
	h := newHarness(t, nil, p)
	for range 100 {
		p.trigger()
	}
	ids := h.timersOf("throttler")
	if len(ids) != 1 {
		t.Fatalf("%d timers armed", len(ids))
	}
	p.trigger()
	h.m.Update(timerMsg{id: ids[0]})
	if p.runs != 1 || len(h.timersOf("throttler")) != 0 {
		t.Fatalf("runs %d, timers %v", p.runs, h.timersOf("throttler"))
	}
	p.trigger()
	if len(h.timersOf("throttler")) != 1 {
		t.Fatal("a trigger after firing did not arm again")
	}
}
