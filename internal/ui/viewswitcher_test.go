package ui

import (
	"path/filepath"
	"strings"
	"testing"

	"mdoffice/internal/core/buffer"
	"mdoffice/internal/icons"
	"mdoffice/internal/plugin"
	"mdoffice/internal/ui/draw"
)

type stubView struct{ probeComponent }

func (*stubView) DocumentChanged(buffer.Change) {}

type switcherPlugin struct {
	host        plugin.Host
	detected    bool
	detectCalls int
	openCalled  int
}

func (p *switcherPlugin) Manifest() plugin.Manifest {
	return plugin.Manifest{ID: "switcher", Name: "Switcher"}
}

func (p *switcherPlugin) Activate(h plugin.Host) {
	p.host = h
	h.AddCommand(plugin.Command{
		ID: "switcher.open", Title: "Open Sheet",
		Run: func() {
			p.openCalled++
			if d := h.ActiveDocument(); d != nil {
				_ = h.OpenView(d, "switcher.sheet", 0)
			}
		},
	})
	h.AddView(plugin.ViewSpec{
		ID: "switcher.sheet", Name: "Mathlines", Icon: icons.Sheet,
		OpenCommand: "switcher.open",
		Available:   func(d plugin.Document, _ int) bool { return d.Markdown().IsMarkdown() },
		Detected: func(plugin.Document) bool {
			p.detectCalls++
			return p.detected
		},
		Open: func(plugin.Document, int) plugin.DocumentView { return &stubView{} },
	})
	h.AddView(plugin.ViewSpec{
		ID: "switcher.deck", Name: "Deck", Icon: icons.Deck,
		Available: func(d plugin.Document, _ int) bool { return d.Markdown().IsMarkdown() },
		Open:      func(plugin.Document, int) plugin.DocumentView { return &stubView{} },
	})
}

func rowText(f *draw.Frame, y, width int) string {
	var b strings.Builder
	for x := 0; x < width; x++ {
		if cell := f.CellAt(x, y); cell.Text != "" {
			b.WriteString(cell.Text)
		} else {
			b.WriteByte(' ')
		}
	}
	return b.String()
}

func TestViewSwitcherAlwaysShowsOnBlankMarkdownAndHighlightsDetected(t *testing.T) {
	p := &switcherPlugin{}
	h := newHarness(t, map[string]string{"blank.md": ""}, p)
	h.m.width, h.m.height = 120, 30
	d, err := h.m.openPath(filepath.Join(h.root, "blank.md"))
	if err != nil {
		t.Fatal(err)
	}
	f := h.m.render()
	tabY := h.m.layout.tabBar.Y
	line := rowText(f, tabY, 120)
	if !strings.Contains(line, "Write") {
		t.Fatalf("expected Write in tab bar: %q", line)
	}
	if strings.Contains(line, "Mathlines") {
		t.Fatalf("undetected view should show icon only on blank doc: %q", line)
	}
	if !strings.Contains(line, h.m.icons.Glyph(icons.Sheet)) {
		t.Fatalf("expected Mathlines icon on blank doc: %q", line)
	}
	stripBg := f.CellAt(60, tabY).Style.BG
	if got := f.CellAt(119, tabY).Style.BG; got != stripBg {
		t.Fatalf("rightmost tab bar cell lost strip background: %v != %v", got, stripBg)
	}

	calls := p.detectCalls
	h.m.render()
	if p.detectCalls != calls {
		t.Fatalf("Detected was re-evaluated on unchanged frame: %d -> %d", calls, p.detectCalls)
	}

	p.detected = true
	d.Buffer().InsertText("| a |\n| - |\n")
	f = h.m.render()
	line = rowText(f, tabY, 120)
	if !strings.Contains(line, "Mathlines") {
		t.Fatalf("expected detected Mathlines label in tab bar after edit: %q", line)
	}

	slots, w := h.m.viewSwitcher(120)
	sx := 120 - w - 1
	if got := h.m.tabAtScreenX(sx); got != -1 {
		t.Fatalf("tabAtScreenX over switcher = %d, want -1", got)
	}
	sheetX := sx + slots[0].w + 1
	f.CommitZones(&h.m.zones)
	h.m.zones.Dispatch(draw.MouseEvent{X: sheetX, Y: tabY, Action: draw.MousePress, Button: draw.ButtonLeft})
	if h.m.currentTab().viewID != "switcher.sheet" || p.openCalled != 1 {
		t.Fatalf("clicking Mathlines did not open it: viewID=%q openCalled=%d", h.m.currentTab().viewID, p.openCalled)
	}

	f = h.m.render()
	f.CommitZones(&h.m.zones)
	slots, w = h.m.viewSwitcher(120)
	writeX := 120 - w - 1 + 1
	h.m.zones.Dispatch(draw.MouseEvent{X: writeX, Y: tabY, Action: draw.MousePress, Button: draw.ButtonLeft})
	if h.m.currentTab().viewID != "" {
		t.Fatalf("clicking Write did not return to Write: viewID=%q", h.m.currentTab().viewID)
	}
}

func TestViewSwitcherCollapsesWhenNarrowAndHidesOnNonMarkdown(t *testing.T) {
	p := &switcherPlugin{detected: true}
	h := newHarness(t, map[string]string{"a.md": "# Hi\n", "main.go": "package main\n"}, p)
	if _, err := h.m.openPath(filepath.Join(h.root, "a.md")); err != nil {
		t.Fatal(err)
	}
	slots, w := h.m.viewSwitcher(40)
	if w == 0 || len(slots) != 3 {
		t.Fatalf("expected compact switcher at width 40: slots=%d w=%d", len(slots), w)
	}
	for _, s := range slots {
		if strings.Contains(s.label, s.name) {
			t.Fatalf("expected icon-only slot at width 40, got %q", s.label)
		}
	}
	if _, w := h.m.viewSwitcher(20); w != 0 {
		t.Fatalf("expected switcher hidden at width 20, got w=%d", w)
	}
	if _, err := h.m.openPath(filepath.Join(h.root, "main.go")); err != nil {
		t.Fatal(err)
	}
	if _, w := h.m.viewSwitcher(120); w != 0 {
		t.Fatalf("expected switcher hidden on non-markdown file, got w=%d", w)
	}
}
