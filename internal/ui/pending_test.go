package ui

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"mdoffice/internal/core/buffer"
	"mdoffice/internal/plugin"
)

type pendingView struct {
	probeComponent
	pending bool
}

func (v *pendingView) DocumentChanged(buffer.Change) {}

func (v *pendingView) HasPendingEdit() bool { return v.pending }

type pendingPlugin struct {
	host plugin.Host
	view *pendingView
}

func (p *pendingPlugin) Manifest() plugin.Manifest {
	return plugin.Manifest{ID: "pending", Name: "Pending"}
}

func (p *pendingPlugin) Activate(h plugin.Host) {
	p.host = h
	h.AddView(plugin.ViewSpec{ID: "pending.view", Name: "Pending", Open: func(plugin.Document, int) plugin.DocumentView { return p.view }})
}

func TestAReloadAsksFirstWhenAViewHoldsAnUncommittedEdit(t *testing.T) {
	p := &pendingPlugin{view: &pendingView{}}
	h := newHarness(t, map[string]string{"a.md": "one\n"}, p)
	path := filepath.Join(h.root, "a.md")
	d, err := h.m.openPath(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := p.host.OpenView(d, "pending.view", 0); err != nil {
		t.Fatal(err)
	}
	change := func(text string) {
		later := time.Now().Add(time.Duration(len(text)) * time.Second)
		if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
		if err := os.Chtimes(path, later, later); err != nil {
			t.Fatal(err)
		}
		h.m.checkExternalChanges()
		h.m.View()
	}
	change("two\n")
	if got := d.Buffer().Text(); got != "two\n" || h.m.topOverlay() != nil {
		t.Fatalf("a clean document with no pending view edit reloads quietly: %q overlay %v", got, h.m.topOverlay())
	}
	p.view.pending = true
	change("three!\n")
	if got := d.Buffer().Text(); got != "two\n" || h.m.diskWatch.externalPrompts[d.ID()] {
		t.Fatalf("a pending view edit must hold the reload and wait to ask: %q prompts %v", got, h.m.diskWatch.externalPrompts)
	}
	p.view.pending = false
	h.m.afterUpdate()
	if !h.m.diskWatch.externalPrompts[d.ID()] {
		t.Fatal("finishing the view edit did not ask about the change on disk")
	}
}
