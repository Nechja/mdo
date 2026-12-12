package ui

import (
	"fmt"
	"runtime"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"

	"mdoffice/internal/core/settings"
)

func liveHeapBytes() uint64 {
	runtime.GC()
	runtime.GC()
	var ms runtime.MemStats
	runtime.ReadMemStats(&ms)
	return ms.HeapAlloc
}

func TestMemOpenCloseTabsNoRetention(t *testing.T) {
	// Generate 40 distinct 200KB markdown files (~8MB total) and open/close each.
	// If closed tabs/documents/caches are retained, live heap will grow by ~8MB+.
	const (
		docCount = 40
		docLines = 2500
	)
	files := make(map[string]string, docCount)
	body := benchMarkdownDoc(docLines)
	for i := range docCount {
		files[fmt.Sprintf("doc-%02d.md", i)] = fmt.Sprintf("# Doc %d\n\n%s", i, body)
	}

	m := newBenchModel(t, files)

	// Warm up a couple of open/close cycles so reusable buffers/pools settle.
	for i := range 3 {
		if _, err := m.openPath(m.absPath(fmt.Sprintf("doc-%02d.md", i))); err != nil {
			t.Fatal(err)
		}
		m.render()
		m.closeTabNow(m.active)
	}
	m.sessionWriter.wait()

	before := liveHeapBytes()

	for i := 3; i < docCount; i++ {
		if _, err := m.openPath(m.absPath(fmt.Sprintf("doc-%02d.md", i))); err != nil {
			t.Fatal(err)
		}
		m.render()
		m.closeTabNow(m.active)
	}
	m.sessionWriter.wait()

	after := liveHeapBytes()
	// 37 docs * ~160KB = ~6MB of raw text (plus caches). Retained growth must stay small.
	const maxGrowth = 4 << 20
	if after > before && after-before > maxGrowth {
		t.Fatalf("live heap grew by %.2f MB after opening/closing %d large tabs (before=%.2f MB, after=%.2f MB)",
			float64(after-before)/(1<<20), docCount-3, float64(before)/(1<<20), float64(after)/(1<<20))
	}
}

func TestMemTypingAndScrollingBoundedHeap(t *testing.T) {
	m := newBenchModel(t, map[string]string{"note.md": benchMarkdownDoc(1000)})
	if _, err := m.openPath(m.absPath("note.md")); err != nil {
		t.Fatal(err)
	}
	m.render()

	// Warm up.
	for range 20 {
		m.Update(tea.KeyPressMsg{Code: 'x', Text: "x"})
		m.Update(tea.KeyPressMsg{Code: tea.KeyBackspace})
		m.render()
	}

	before := liveHeapBytes()

	for i := range 250 {
		m.Update(tea.KeyPressMsg{Code: 'a', Text: "a"})
		m.Update(tea.KeyPressMsg{Code: tea.KeyBackspace})
		if i%2 == 0 {
			m.Update(tea.KeyPressMsg{Code: tea.KeyDown})
		} else {
			m.Update(tea.KeyPressMsg{Code: tea.KeyUp})
		}
		m.render()
	}

	after := liveHeapBytes()
	const maxGrowth = 4 << 20
	if after > before && after-before > maxGrowth {
		t.Fatalf("live heap grew by %.2f MB during typing/scrolling churn (before=%.2f MB, after=%.2f MB)",
			float64(after-before)/(1<<20), float64(before)/(1<<20), float64(after)/(1<<20))
	}
}

func TestMemAnimatedThemeNoLeak(t *testing.T) {
	m := newBenchModel(t, map[string]string{"note.md": benchMarkdownDoc(200)})
	if err := m.updateSettings(func(s *settings.Settings) { s.UI.ReducedMotion = false }); err != nil {
		t.Fatal(err)
	}
	if _, err := m.openPath(m.absPath("note.md")); err != nil {
		t.Fatal(err)
	}

	themes := []string{"aurora-pulse-dark", "spilled-beer-dark", "here-come-the-cats-dark"}
	for _, id := range themes {
		if err := m.setTheme(id, false); err != nil {
			t.Fatal(err)
		}
		m.render()
	}

	before := liveHeapBytes()
	start := time.Now()
	for _, id := range themes {
		if err := m.setTheme(id, false); err != nil {
			t.Fatal(err)
		}
		for step := range 120 {
			m.themeAnimStart = start.Add(-time.Duration(step*40) * time.Millisecond)
			m.render()
		}
	}

	after := liveHeapBytes()
	const maxGrowth = 3 << 20
	if after > before && after-before > maxGrowth {
		t.Fatalf("live heap grew by %.2f MB across 360 animated theme frames (before=%.2f MB, after=%.2f MB)",
			float64(after-before)/(1<<20), float64(before)/(1<<20), float64(after)/(1<<20))
	}
}

func TestGoroutineLeakSessionLifecycle(t *testing.T) {
	// Settle any prior background work before taking baseline.
	runtime.GC()
	time.Sleep(20 * time.Millisecond)
	baseline := runtime.NumGoroutine()

	for range 5 {
		m := newBenchModel(t, map[string]string{
			"a.md": "# Alpha\n\n" + strings.Repeat("hello world\n", 50),
			"b.md": "# Beta\n\n" + strings.Repeat("other line\n", 50),
		})
		if _, err := m.openPath(m.absPath("a.md")); err != nil {
			t.Fatal(err)
		}
		if _, err := m.openPath(m.absPath("b.md")); err != nil {
			t.Fatal(err)
		}
		m.Update(tea.KeyPressMsg{Code: 'x', Text: "x"})
		m.render()
		m.closeTabNow(m.active)
		m.sessionWriter.wait()
		m.opts.Workspace.FlushRecovery()
	}

	// Give short-lived runtime/worker goroutines a brief window to exit.
	deadline := time.Now().Add(500 * time.Millisecond)
	for time.Now().Before(deadline) {
		runtime.GC()
		if runtime.NumGoroutine() <= baseline+2 {
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	got := runtime.NumGoroutine()
	if got > baseline+2 {
		t.Fatalf("goroutine leak detected: baseline=%d, after 5 session lifecycles=%d (delta=+%d)",
			baseline, got, got-baseline)
	}
}

func TestAllocBudgetIdleRender(t *testing.T) {
	m := newBenchModel(t, map[string]string{"note.md": benchMarkdownDoc(300)})
	if _, err := m.openPath(m.absPath("note.md")); err != nil {
		t.Fatal(err)
	}
	// Warm up both alternating frames and caches.
	for range 5 {
		m.render()
	}

	allocs := testing.AllocsPerRun(50, func() {
		_ = m.render()
	})
	// Guard against accidental per-frame allocation explosions on idle redraws.
	const maxIdleAllocs = 250
	if allocs > maxIdleAllocs {
		t.Fatalf("idle m.render() allocated %.0f objects/frame, exceeding budget of %d", allocs, maxIdleAllocs)
	}
	t.Logf("idle m.render() allocations/frame: %.1f", allocs)
}
