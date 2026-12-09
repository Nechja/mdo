package ui

import (
	"path/filepath"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"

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

type panickyScheduler struct{ h plugin.Host }

func (p *panickyScheduler) Manifest() plugin.Manifest {
	return plugin.Manifest{ID: "panicky", Name: "Panicky"}
}

func (p *panickyScheduler) Activate(h plugin.Host) { p.h = h }

func (h *harness) drainCommands() {
	for len(h.m.cmds) > 0 {
		cmds := h.m.cmds
		h.m.cmds = nil
		for _, cmd := range cmds {
			if cmd == nil {
				continue
			}
			if msg := cmd(); msg != nil {
				h.send(msg)
			}
		}
	}
}

func TestPanicsInPostedWorkAndPluginCommandsOnlyDisableThePlugin(t *testing.T) {
	for name, schedule := range map[string]func(plugin.Host){
		"post":    func(h plugin.Host) { h.Post(func() { panic("posted") }) },
		"command": func(h plugin.Host) { h.Command(func() tea.Msg { panic("command") }, func(tea.Msg) {}) },
	} {
		t.Run(name, func(t *testing.T) {
			p := &panickyScheduler{}
			h := newHarness(t, nil, p)
			schedule(p.h)
			h.drainCommands()
			if h.m.registry.Active("panicky") {
				t.Fatal("the plugin that panicked is still active")
			}
		})
	}
}

type keyRivals struct{}

func (keyRivals) Manifest() plugin.Manifest { return plugin.Manifest{ID: "rivals", Name: "Rivals"} }

func (keyRivals) Activate(h plugin.Host) {
	h.AddCommand(plugin.Command{ID: "rivals.save-as", Title: "Save As", Category: "File", Keys: []string{"f12"}, Run: func() {}})
	h.AddCommand(plugin.Command{
		ID: "rivals.definition", Title: "Go to Definition", Category: "Code", Keys: []string{"f12"}, Scope: plugin.ScopeEditor,
		Enabled: func() bool { return false }, Run: func() {},
	})
}

func TestADisabledCommandDoesNotHideAnotherCommandsKey(t *testing.T) {
	h := newHarness(t, map[string]string{"note.md": "text\n"}, keyRivals{})
	if _, err := h.m.openPath(filepath.Join(h.root, "note.md")); err != nil {
		t.Fatal(err)
	}
	h.m.View()
	if got := h.m.shownKeys("rivals.save-as"); got != "F12" {
		t.Fatalf("Save As shows %q while the only rival for F12 is disabled", got)
	}
}

type quitWatcher struct {
	focus []bool
	done  func()
	asked int
}

func (*quitWatcher) Manifest() plugin.Manifest {
	return plugin.Manifest{ID: "watcher", Name: "Watcher"}
}

func (q *quitWatcher) Activate(h plugin.Host) {
	h.AddFocusListener(func(focused bool) { q.focus = append(q.focus, focused) })
	h.AddQuitHook(func(done func()) { q.asked++; q.done = done })
}

func TestQuitHooksDelayTheQuitUntilDoneOrTheDeadline(t *testing.T) {
	for _, finish := range []bool{true, false} {
		q := &quitWatcher{}
		h := newHarness(t, nil, q)
		h.m.finishQuit()
		if q.asked != 1 || h.m.quitting {
			t.Fatalf("finish=%v: asked %d, quitting %v before the hook finished", finish, q.asked, h.m.quitting)
		}
		if finish {
			q.done()
			h.drainCommands()
		} else {
			for _, id := range h.timersOf(shellOwner) {
				h.m.scheduler.fire(h.m, id)
			}
		}
		if !h.m.quitting {
			t.Fatalf("finish=%v: the quit never happened", finish)
		}
	}
}

func TestTheSignalQuitSkipsQuitHooks(t *testing.T) {
	q := &quitWatcher{}
	h := newHarness(t, nil, q)
	h.m.terminate()
	if q.asked != 0 || !h.m.quitting {
		t.Fatalf("a terminate ran %d quit hooks, quitting %v", q.asked, h.m.quitting)
	}
}

func TestFocusListenersHearTerminalFocusAndBlur(t *testing.T) {
	q := &quitWatcher{}
	h := newHarness(t, nil, q)
	h.send(tea.BlurMsg{})
	h.send(tea.FocusMsg{})
	if len(q.focus) != 2 || q.focus[0] || !q.focus[1] {
		t.Fatalf("focus events %v", q.focus)
	}
}

type guardedRival struct {
	enabled bool
	ran     []string
}

func (*guardedRival) Manifest() plugin.Manifest {
	return plugin.Manifest{ID: "guarded", Name: "Guarded"}
}

func (g *guardedRival) Activate(h plugin.Host) {
	h.AddCommand(plugin.Command{
		ID: "guarded.back", Title: "Back", Category: "Go", Keys: []string{"alt+left"}, Scope: plugin.ScopeEditor,
		Enabled: func() bool { return g.enabled }, Run: func() { g.ran = append(g.ran, "back") },
	})
}

func TestASameScopeKeyFallsThroughToTheNextBindingWhenTheWinnerIsDisabled(t *testing.T) {
	g := &guardedRival{}
	h := newHarness(t, map[string]string{"note.md": "alpha beta\n"}, g)
	if _, err := h.m.openPath(filepath.Join(h.root, "note.md")); err != nil {
		t.Fatal(err)
	}
	h.m.View()
	h.key(tea.KeyRight, tea.ModAlt, "")
	if len(g.ran) != 0 || h.m.activeDoc().Buffer().Cursor().Col != 5 {
		t.Fatalf("a disabled Back took alt+right's neighbour or alt+right did not move a word: ran %v cursor %+v", g.ran, h.m.activeDoc().Buffer().Cursor())
	}
	h.key(tea.KeyLeft, tea.ModAlt, "")
	if len(g.ran) != 0 || h.m.activeDoc().Buffer().Cursor().Col != 0 {
		t.Fatalf("with Back disabled alt+left should move a word left: ran %v cursor %+v", g.ran, h.m.activeDoc().Buffer().Cursor())
	}
	g.enabled = true
	h.key(tea.KeyLeft, tea.ModAlt, "")
	if len(g.ran) != 1 {
		t.Fatalf("an enabled Back did not win alt+left: ran %v", g.ran)
	}
}
