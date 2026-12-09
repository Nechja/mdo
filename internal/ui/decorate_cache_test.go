package ui

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"mdoffice/internal/plugin"
)

type markingPlugin struct {
	host  plugin.Host
	mark  string
	calls int
}

func (p *markingPlugin) Manifest() plugin.Manifest {
	return plugin.Manifest{ID: "marking", Name: "Marking"}
}

func (p *markingPlugin) Activate(h plugin.Host) {
	p.host = h
	p.mark = "alpha"
	h.AddDecorator(func(d plugin.Document, line int) plugin.LineDecorations {
		p.calls++
		if line != 0 {
			return plugin.LineDecorations{}
		}
		return plugin.LineDecorations{EndOfLine: []plugin.Annotation{{Text: p.mark}}}
	})
}

func TestIdleFramesReuseDecorationsAndPluginCallbacksRefreshThem(t *testing.T) {
	p := &markingPlugin{}
	h := newHarness(t, nil, p)
	p.host.NewDocument("first line\nsecond line\n")
	h.m.View()
	if !strings.Contains(h.screen(), "alpha") {
		t.Fatalf("decoration missing:\n%s", h.screen())
	}
	reused := false
	for range 3 {
		before := p.calls
		h.screen()
		h.screen()
		if p.calls == before {
			reused = true
			break
		}
	}
	if !reused {
		t.Fatal("idle frames keep re-running the decorator")
	}
	h.m.registry.Guard("marking", func() { p.mark = "beta" })
	if got := h.screen(); !strings.Contains(got, "beta") || strings.Contains(got, "alpha") {
		t.Fatalf("a plugin callback must refresh decorations:\n%s", got)
	}
	p.mark = "gamma"
	h.m.registry.InvalidateDecorations()
	if got := h.screen(); !strings.Contains(got, "gamma") {
		t.Fatalf("explicit invalidation must refresh decorations:\n%s", got)
	}
	p.mark = "delta"
	h.send(tea.MouseClickMsg{X: 1, Y: 1, Button: tea.MouseLeft})
	if got := h.screen(); !strings.Contains(got, "delta") {
		t.Fatalf("a mouse event must refresh decorations:\n%s", got)
	}
	p.mark = "epsilon"
	h.typeText("x")
	if got := h.screen(); !strings.Contains(got, "epsilon") {
		t.Fatalf("an edit must refresh decorations:\n%s", got)
	}
}

func TestRenderReusesFramesAndMatchesAFreshFrame(t *testing.T) {
	h := newHarness(t, nil)
	h.m.newDocument("hello\nworld\n")
	first := h.m.render()
	want := first.String()
	second := h.m.render()
	if second == first {
		t.Fatal("consecutive renders must not share a frame")
	}
	if got := h.m.render(); got != first {
		t.Fatal("frames are not reused")
	} else if got.String() != want {
		t.Fatalf("reused frame renders differently\ngot  %q\nwant %q", got.String(), want)
	}
}
