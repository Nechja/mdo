package ui

import (
	"path/filepath"
	"testing"
	"time"

	"mdoffice/internal/plugin"
)

type frameDebouncer struct {
	delay time.Duration
	runs  int
}

func (p *frameDebouncer) Manifest() plugin.Manifest {
	return plugin.Manifest{ID: "debouncer", Name: "Debouncer"}
}

func (p *frameDebouncer) Activate(h plugin.Host) {
	trigger := h.Debounce(p.delay, func() { p.runs++ })
	h.AddDecorator(func(plugin.Document, int) plugin.LineDecorations {
		trigger()
		return plugin.LineDecorations{}
	})
}

func (h *harness) timersOf(owner string) []int {
	var ids []int
	for id, timer := range h.m.scheduler.timers {
		if timer.owner == owner {
			ids = append(ids, id)
		}
	}
	return ids
}

func openDebouncer(t *testing.T, delay time.Duration) (*harness, *frameDebouncer) {
	t.Helper()
	p := &frameDebouncer{delay: delay}
	h := newHarness(t, map[string]string{"note.md": "one\ntwo\nthree\n"}, p)
	if _, err := h.m.openPath(filepath.Join(h.root, "note.md")); err != nil {
		t.Fatal(err)
	}
	h.m.View()
	queued := len(h.m.cmds)
	for frame := 0; frame < 50; frame++ {
		h.m.View()
	}
	if scheduled := len(h.m.cmds) - queued; scheduled != 0 {
		t.Fatalf("50 more frames scheduled %d more ticks for a debounce that is already armed", scheduled)
	}
	return h, p
}

func TestDebounceTriggeredOnEveryDecoratedLineKeepsASingleTimer(t *testing.T) {
	h, p := openDebouncer(t, time.Hour)
	pending := h.timersOf("debouncer")
	if len(pending) != 1 {
		t.Fatalf("triggering a debounce on every line of every frame left %d timers pending, want 1", len(pending))
	}
	h.send(timerMsg{id: pending[0]})
	if again := h.timersOf("debouncer"); p.runs != 0 || len(again) != 1 {
		t.Fatalf("a timer firing before the quiet period must wait for the rest of it: %d runs, %d timers", p.runs, len(again))
	}
}

func TestDebounceRunsOnceAfterTheQuietPeriodAndRearmsOnTheNextTrigger(t *testing.T) {
	h, p := openDebouncer(t, time.Nanosecond)
	pending := h.timersOf("debouncer")
	if len(pending) != 1 {
		t.Fatalf("%d timers pending, want 1", len(pending))
	}
	h.m.Update(timerMsg{id: pending[0]})
	if p.runs != 1 || len(h.timersOf("debouncer")) != 0 {
		t.Fatalf("the debounced function ran %d times and left %d timers, want one run and no timer", p.runs, len(h.timersOf("debouncer")))
	}
	h.m.View()
	if len(h.timersOf("debouncer")) != 1 {
		t.Fatal("the next trigger must arm the debounce again")
	}
}
