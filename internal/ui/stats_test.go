package ui

import (
	"strings"
	"testing"
	"time"

	"mdoffice/internal/core/settings"
)

func TestStatsHUDDisabledByDefaultHasZeroOverhead(t *testing.T) {
	h := newHarness(t, map[string]string{"note.md": "hello world\n"})
	if h.m.settings.UI.ShowStats {
		t.Fatal("ShowStats must default to false")
	}
	if strings.Contains(h.screen(), "Stats") && strings.Contains(h.screen(), "Gorout") {
		t.Fatalf("stats HUD should not render when disabled:\n%s", h.screen())
	}
	if h.m.perf.samples != 0 {
		t.Fatalf("expected 0 samples when ShowStats is off, got %d", h.m.perf.samples)
	}

	h.m.View()
	h.m.dirty = false
	h.m.Update(pollMsg{})
	if h.m.perf.samples != 0 {
		t.Fatalf("pollMsg must not sample memory when ShowStats is off, got %d", h.m.perf.samples)
	}
	if h.m.dirty {
		t.Fatal("pollMsg must stay quiet when ShowStats is off")
	}
}

func TestStatsHUDRendersAndRefreshesOnPoll(t *testing.T) {
	h := newHarness(t, map[string]string{"note.md": "hello world\n"})
	if _, err := h.m.openPath(h.m.absPath("note.md")); err != nil {
		t.Fatal(err)
	}
	if err := h.m.updateSettings(func(s *settings.Settings) { s.UI.ShowStats = true }); err != nil {
		t.Fatal(err)
	}

	// Render twice so render duration is populated as well.
	h.m.View()
	screen := h.screen()
	for _, want := range []string{"Stats", "[GC]", "Heap", "Peak", "Trend", "GC", "Gorout", "Render", "Tabs"} {
		if !strings.Contains(screen, want) {
			t.Fatalf("stats HUD missing %q:\n%s", want, screen)
		}
	}
	if h.m.perf.samples != 1 {
		t.Fatalf("expected 1 initial sample, got %d", h.m.perf.samples)
	}

	h.m.View()
	h.m.dirty = false
	h.m.Update(pollMsg{})
	if h.m.perf.samples != 2 {
		t.Fatalf("pollMsg should refresh stats sample, got %d", h.m.perf.samples)
	}
	if !h.m.dirty {
		t.Fatal("pollMsg should mark model dirty when ShowStats is on")
	}
}

func TestStatsHUDClickGCAndClose(t *testing.T) {
	h := newHarness(t, map[string]string{"note.md": "hello world\n"})
	if err := h.m.updateSettings(func(s *settings.Settings) { s.UI.ShowStats = true }); err != nil {
		t.Fatal(err)
	}
	h.m.View()

	r, ok := h.m.statsHUDRect()
	if !ok {
		t.Fatal("expected stats HUD rect")
	}
	before := h.m.perf.samples

	// Click [GC] button on the top border.
	closeX := r.X + r.W - 5
	gcX := closeX - 5
	h.click(gcX+1, r.Y)
	if h.m.perf.samples <= before {
		t.Fatalf("clicking [GC] did not trigger a new sample (before=%d, after=%d)", before, h.m.perf.samples)
	}

	// Click [×] close button.
	h.click(closeX+1, r.Y)
	if h.m.settings.UI.ShowStats {
		t.Fatal("clicking [×] did not turn off ShowStats")
	}
	if strings.Contains(h.screen(), "Gorout") {
		t.Fatalf("stats HUD still visible after close:\n%s", h.screen())
	}
}

func TestStatsFormattingHelpers(t *testing.T) {
	if got := formatBytesShort(512); got != "512B" {
		t.Errorf("formatBytesShort(512) = %q", got)
	}
	if got := formatBytesShort(2048); got != "2K" {
		t.Errorf("formatBytesShort(2048) = %q", got)
	}
	if got := formatBytesShort(15 * (1 << 20)); got != "15.0M" {
		t.Errorf("formatBytesShort(15MB) = %q", got)
	}
	if got := formatDurationShort(420 * time.Microsecond); got != "420µs" {
		t.Errorf("formatDurationShort(420µs) = %q", got)
	}
	if got := formatDurationShort(2500 * time.Microsecond); got != "2.50ms" {
		t.Errorf("formatDurationShort(2.5ms) = %q", got)
	}

	var p perfStats
	for i := range 5 {
		p.history[i] = uint64((i + 1) * (1 << 20))
		p.historyLen++
		p.historyPos = i + 1
	}
	if got := p.sparkline(false); got != "▁▂▄▆█" {
		t.Errorf("sparkline(unicode) = %q, want %q", got, "▁▂▄▆█")
	}
	if got := p.sparkline(true); got != "._=*%" {
		t.Errorf("sparkline(ascii) = %q, want %q", got, "._=*%")
	}
}
