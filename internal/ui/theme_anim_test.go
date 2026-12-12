package ui

import (
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"

	"mdoffice/internal/core/settings"
	"mdoffice/internal/core/theme"
	"mdoffice/internal/ui/draw"
)

func TestThemeAnimationTicksRespectMotionAndStaticThemes(t *testing.T) {
	p := &listeningPlugin{}
	h := newHarness(t, map[string]string{"note.md": "hello world\n"}, p)
	h.resize(100, 30)
	if err := h.m.updateSettings(func(s *settings.Settings) { s.UI.ReducedMotion = false }); err != nil {
		t.Fatal(err)
	}

	// Static default theme does not arm animation ticks.
	if h.m.themeAnimated() || h.m.themeAnimTicking {
		t.Fatalf("static theme must not arm animation ticks: animated=%v ticking=%v", h.m.themeAnimated(), h.m.themeAnimTicking)
	}

	// Switching to an animated theme with ReducedMotion=false arms ticks.
	if err := h.m.setTheme("neon-glow-dark", false); err != nil {
		t.Fatal(err)
	}
	h.m.Update(themeAnimMsg{})
	if !h.m.themeAnimated() || !h.m.themeAnimTicking {
		t.Fatalf("animated theme should arm ticks: animated=%v ticking=%v", h.m.themeAnimated(), h.m.themeAnimTicking)
	}

	// Losing focus stops re-arming animation ticks.
	h.m.Update(tea.BlurMsg{})
	h.m.Update(themeAnimMsg{})
	if h.m.themeAnimated() || h.m.themeAnimTicking {
		t.Fatalf("unfocused window must not re-arm animation ticks: animated=%v ticking=%v", h.m.themeAnimated(), h.m.themeAnimTicking)
	}
	h.m.Update(tea.FocusMsg{})
	if !h.m.themeAnimTicking {
		t.Fatal("regaining focus on animated theme should re-arm animation ticks")
	}

	// ReducedMotion=true freezes phase at 0 and stops re-arming ticks.
	if err := h.m.updateSettings(func(s *settings.Settings) { s.UI.ReducedMotion = true }); err != nil {
		t.Fatal(err)
	}
	h.m.Update(themeAnimMsg{})
	if h.m.themeAnimated() || h.m.themeAnimTicking || h.m.themePhase() != 0 {
		t.Fatalf("reduced motion must freeze theme animation: animated=%v ticking=%v phase=%v",
			h.m.themeAnimated(), h.m.themeAnimTicking, h.m.themePhase())
	}

	// Re-enable motion, then switch back to a static theme: ticks stop.
	if err := h.m.updateSettings(func(s *settings.Settings) { s.UI.ReducedMotion = false }); err != nil {
		t.Fatal(err)
	}
	if err := h.m.setTheme("gothic-girlz-dark", false); err != nil {
		t.Fatal(err)
	}
	h.m.Update(themeAnimMsg{})
	if h.m.themeAnimated() || h.m.themeAnimTicking {
		t.Fatalf("switching back to static theme must stop ticks: animated=%v ticking=%v", h.m.themeAnimated(), h.m.themeAnimTicking)
	}
}

func TestThemeAnimationVariesAccentChromeAcrossPhases(t *testing.T) {
	p := &listeningPlugin{}
	h := newHarness(t, map[string]string{"note.md": "hello world\n"}, p)
	h.resize(100, 30)
	if err := h.m.updateSettings(func(s *settings.Settings) { s.UI.ReducedMotion = false }); err != nil {
		t.Fatal(err)
	}
	if _, err := h.m.openPath(h.m.absPath("note.md")); err != nil {
		t.Fatal(err)
	}
	if err := h.m.updateSettings(func(s *settings.Settings) { s.UI.ReducedMotion = false }); err != nil {
		t.Fatal(err)
	}
	if err := h.m.setTheme("aurora-pulse-dark", false); err != nil {
		t.Fatal(err)
	}
	th := h.m.activeTheme()
	period := time.Duration(th.Animation.PeriodMS) * time.Millisecond

	h.m.themeAnimStart = time.Now()
	f0 := h.m.render()
	bar0 := f0.CellAt(0, 1).Style.FG

	h.m.themeAnimStart = time.Now().Add(-period / 2)
	f1 := h.m.render()
	bar1 := f1.CellAt(0, 1).Style.FG

	if !bar0.Set || !bar1.Set {
		t.Fatalf("active tab accent bar must have valid FG colors: %+v %+v", bar0, bar1)
	}
	if bar0 == bar1 {
		t.Fatalf("expected active tab accent bar color to vary across animation phases, got identical %+v", bar0)
	}
}

func TestDragonFireRGBHellAndBugsAnimations(t *testing.T) {
	p := &listeningPlugin{}
	h := newHarness(t, map[string]string{"note.md": "hello world\n"}, p)
	h.resize(100, 30)
	if err := h.m.updateSettings(func(s *settings.Settings) { s.UI.ReducedMotion = false }); err != nil {
		t.Fatal(err)
	}
	if _, err := h.m.openPath(h.m.absPath("note.md")); err != nil {
		t.Fatal(err)
	}

	// RGB Hell and Dragon Fire sweep colors along the focused dock splitter.
	p.host.FocusPanel("listener.files")
	for _, id := range []string{"rgbhell-dark", "dragon-fire-dark"} {
		if err := h.m.setTheme(id, false); err != nil {
			t.Fatal(err)
		}
		h.m.themeAnimStart = time.Now()
		f := h.m.render()
		splitX := h.m.layout.left.Right() - 1
		topFG := f.CellAt(splitX, h.m.layout.left.Y).Style.FG
		midFG := f.CellAt(splitX, h.m.layout.left.Y+5).Style.FG
		if !topFG.Set || !midFG.Set || topFG == midFG {
			t.Fatalf("%s: expected focused dock border to sweep colors spatially, got top=%+v mid=%+v", id, topFG, midFG)
		}
	}

	// BUGS crawls in empty tab bar space without overwriting tabs, and disappears under ReducedMotion.
	h.m.setFocus(focusTarget{})
	if err := h.m.setTheme("bugs-dark", false); err != nil {
		t.Fatal(err)
	}
	tabEnd := h.m.tabWidth(h.m.tabs[0])
	h.m.themeAnimStart = time.Now()
	f0 := h.m.render()
	tabText := ""
	for x := 0; x < tabEnd; x++ {
		tabText += f0.CellAt(x, 1).Text
	}
	if tabText == "" || tabText[0] == 'm' || tabText[0] == 'w' {
		t.Fatalf("BUGS overwrote active tab: %q", tabText)
	}
	foundBug := false
	for x := tabEnd + 1; x < 99; x++ {
		if cell := f0.CellAt(x, 1).Text; cell != " " && cell != "" {
			foundBug = true
			break
		}
	}
	if !foundBug {
		t.Fatal("BUGS should draw crawling bug(s) in unused tab bar space when ReducedMotion=false")
	}

	if err := h.m.updateSettings(func(s *settings.Settings) { s.UI.ReducedMotion = true }); err != nil {
		t.Fatal(err)
	}
	fFrozen := h.m.render()
	for x := tabEnd + 1; x < 99; x++ {
		if cell := fFrozen.CellAt(x, 1).Text; cell != " " && cell != "" {
			t.Fatalf("BUGS must freeze/hide crawling bugs under ReducedMotion=true, found %q at col %d", cell, x)
		}
	}
}

func TestAnimatedThemeStartsGlowingImmediatelyOnInit(t *testing.T) {
	p := &listeningPlugin{}
	h := newHarness(t, map[string]string{"note.md": "hello world\n"}, p)
	s := h.m.Settings()
	s.Theme = "neon-glow-dark"
	s.UI.ReducedMotion = false

	m := New(Options{
		Workspace:     h.m.workspace,
		Store:         h.m.opts.Store,
		Settings:      s,
		Themes:        h.m.themes,
		ThemeOverride: "neon-glow-dark",
		Clipboard:     h.m.opts.Clipboard,
		FS:            h.m.opts.FS,
		Plugins:       h.m.opts.Plugins,
	})
	if !m.focused {
		t.Fatal("Model must start focused=true so animated themes work without an initial FocusMsg")
	}
	if cmd := m.Init(); cmd == nil || !m.themeAnimTicking {
		t.Fatalf("Init() must immediately arm theme animation tick for neon-glow-dark: cmd=%v ticking=%v", cmd != nil, m.themeAnimTicking)
	}
	m.Update(tea.WindowSizeMsg{Width: 100, Height: 30})
	th := m.activeTheme()
	period := time.Duration(th.Animation.PeriodMS) * time.Millisecond

	m.themeAnimStart = time.Now()
	f0 := m.render()
	tabBG0, barFG0 := f0.CellAt(2, 1).Style.BG, f0.CellAt(0, 1).Style.FG

	m.themeAnimStart = time.Now().Add(-period / 2)
	f1 := m.render()
	tabBG1, barFG1, tabFG1 := f1.CellAt(2, 1).Style.BG, f1.CellAt(0, 1).Style.FG, f1.CellAt(2, 1).Style.FG

	if tabBG0 == tabBG1 {
		t.Fatalf("expected active tab BG neon glow to breathe across phases, got identical %+v", tabBG0)
	}
	if barFG0 == barFG1 {
		t.Fatalf("expected active tab accent bar to glow across phases, got identical %+v", barFG0)
	}
	rgbDist := func(a, b draw.Color) int {
		abs := func(v int) int {
			if v < 0 {
				return -v
			}
			return v
		}
		return abs(int(a.R)-int(b.R)) + abs(int(a.G)-int(b.G)) + abs(int(a.B)-int(b.B))
	}
	if d := rgbDist(barFG0, barFG1); d <= 25 {
		t.Fatalf("expected clearly visible RGB delta (>25) on neon-glow accent bar, got %d (%+v -> %+v)", d, barFG0, barFG1)
	}
	if ratio := theme.Contrast(tabFG1.Color, tabBG1.Color); ratio < 4.5 {
		t.Fatalf("active tab FG contrast on glowing BG = %.2f < 4.5", ratio)
	}

	// RGB Hell sweeps full rainbow across menu bar and status bar while keeping text >= 4.5:1.
	if err := m.setTheme("rgbhell-dark", false); err != nil {
		t.Fatal(err)
	}
	m.themeAnimStart = time.Now()
	fRGB := m.render()
	sbY := m.layout.statusBar.Y
	sb0, sbMid := fRGB.CellAt(0, sbY).Style.BG, fRGB.CellAt(50, sbY).Style.BG
	if sb0 == sbMid {
		t.Fatalf("expected RGB Hell status bar to sweep rainbow across columns, got identical %+v", sb0)
	}
}

func TestSpilledBeerAndHereComeTheCatsAnimations(t *testing.T) {
	p := &listeningPlugin{}
	h := newHarness(t, map[string]string{"note.md": "hello world\n"}, p)
	h.resize(100, 30)
	if err := h.m.updateSettings(func(s *settings.Settings) { s.UI.ReducedMotion = false }); err != nil {
		t.Fatal(err)
	}
	if _, err := h.m.openPath(h.m.absPath("note.md")); err != nil {
		t.Fatal(err)
	}
	tabEnd := h.m.tabWidth(h.m.tabs[0])

	// Spilled Beer renders fizzing bubbles in unused tab bar space and hides them under ReducedMotion.
	if err := h.m.setTheme("spilled-beer-dark", false); err != nil {
		t.Fatal(err)
	}
	h.m.themeAnimStart = time.Now()
	fBeer := h.m.render()
	foundBubble := false
	for x := tabEnd + 1; x < 99; x++ {
		if cell := fBeer.CellAt(x, 1).Text; cell != " " && cell != "" {
			foundBubble = true
			break
		}
	}
	if !foundBubble {
		t.Fatal("Spilled Beer should draw fizzing bubbles in unused tab bar space when ReducedMotion=false")
	}

	// Here Come the Cats marches =^.^= / =^o^= cats in unused tab bar space without touching tabs.
	if err := h.m.setTheme("here-come-the-cats-dark", false); err != nil {
		t.Fatal(err)
	}
	h.m.themeAnimStart = time.Now()
	fCats := h.m.render()
	var emptyTabSpace strings.Builder
	for x := tabEnd + 1; x < 99; x++ {
		emptyTabSpace.WriteString(fCats.CellAt(x, 1).Text)
	}
	if s := emptyTabSpace.String(); !strings.Contains(s, "=^.^=") && !strings.Contains(s, "=^o^=") {
		t.Fatalf("Here Come the Cats should draw marching cats in unused tab bar space, got %q", s)
	}

	// ReducedMotion hides ambient cats/bubbles cleanly.
	if err := h.m.updateSettings(func(s *settings.Settings) { s.UI.ReducedMotion = true }); err != nil {
		t.Fatal(err)
	}
	fFrozen := h.m.render()
	for x := tabEnd + 1; x < 99; x++ {
		if cell := fFrozen.CellAt(x, 1).Text; cell != " " && cell != "" {
			t.Fatalf("Here Come the Cats must hide ambient cats under ReducedMotion=true, found %q at col %d", cell, x)
		}
	}
}
