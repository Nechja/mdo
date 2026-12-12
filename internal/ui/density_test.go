package ui

import (
	"strings"
	"testing"

	"mdoffice/internal/core/settings"
	"mdoffice/internal/core/theme"
	"mdoffice/internal/plugin"
	"mdoffice/internal/ui/widget"
)

func TestDensityModesLiveSwitchAcrossShellAndWidgets(t *testing.T) {
	p := &listeningPlugin{}
	h := newHarness(t, map[string]string{
		"alpha.md": "first line\nsecond line\n",
		"beta.md":  "other note\n",
	}, p)
	h.resize(120, 30)
	if _, err := h.m.openPath(h.m.absPath("beta.md")); err != nil {
		t.Fatal(err)
	}

	setMode := func(mode string) {
		if err := h.m.updateSettings(func(s *settings.Settings) { s.UI.Density = mode }); err != nil {
			t.Fatal(err)
		}
		h.m.dirty = true
		h.m.View()
	}

	// Verify monotonic ordering of tab widths and gutter extra across all 4 modes.
	tabW := map[string]int{}
	gutterExtra := map[string]int{}
	menuW := map[string]int{}
	promptW := map[string]int{}
	confirmH := map[string]int{}
	for _, mode := range settings.Densities {
		setMode(mode)
		tabW[mode] = h.m.tabWidth(h.m.tabs[0])
		gutterExtra[mode] = h.m.activeEditor().Config().GutterExtra
		h.m.syncMenuBar()
		menuW[mode] = h.m.menuBar.TitlesWidth()

		pr := widget.NewPrompt(plugin.PromptOptions{Label: "File name"}, nil)
		pr.SetDensity(h.m.density().widget)
		pw, _ := pr.Measure(100, 20)
		promptW[mode] = pw

		cf := widget.NewConfirm(plugin.ConfirmOptions{Message: "Save changes?"}, nil)
		cf.SetDensity(h.m.density().widget)
		_, ch := cf.Measure(100, 20)
		confirmH[mode] = ch
	}

	if !(tabW[settings.DensityBigusMonitor] > tabW[settings.DensityCozy] &&
		tabW[settings.DensityCozy] > tabW[settings.DensityCompact] &&
		tabW[settings.DensityCompact] > tabW[settings.DensitySoSmol]) {
		t.Fatalf("expected strictly decreasing tab widths across densities, got %v", tabW)
	}
	if gutterExtra[settings.DensityBigusMonitor] != 2 || gutterExtra[settings.DensityCozy] != 1 ||
		gutterExtra[settings.DensityCompact] != 0 || gutterExtra[settings.DensitySoSmol] != 0 {
		t.Fatalf("unexpected gutterExtra values: %v", gutterExtra)
	}
	if !(promptW[settings.DensityBigusMonitor] > promptW[settings.DensityCozy] &&
		promptW[settings.DensityCozy] > promptW[settings.DensityCompact] &&
		promptW[settings.DensityCompact] > promptW[settings.DensitySoSmol]) {
		t.Fatalf("expected strictly decreasing prompt widths, got %v", promptW)
	}
	if confirmH[settings.DensityBigusMonitor] != 5 || confirmH[settings.DensityCozy] != 5 ||
		confirmH[settings.DensityCompact] != 3 || confirmH[settings.DensitySoSmol] != 3 {
		t.Fatalf("unexpected confirm heights: %v", confirmH)
	}
	if !(menuW[settings.DensityBigusMonitor] >= menuW[settings.DensityCozy] &&
		menuW[settings.DensityCozy] >= menuW[settings.DensityCompact]) {
		t.Fatalf("unexpected menu bar widths: %v", menuW)
	}

	// Verify So Smol truncates long tab names to 16 columns and uses tabGap=0.
	setMode(settings.DensitySoSmol)
	longName := "very-long-document-title-that-exceeds-so-smol.md"
	if err := h.m.workspace.CreateFile(h.m.absPath(longName)); err != nil {
		t.Fatal(err)
	}
	if _, err := h.m.openPath(h.m.absPath(longName)); err != nil {
		t.Fatal(err)
	}
	if d := h.m.density(); d.maxTabName != 16 || d.tabGap != 0 || d.tabTrail != 0 {
		t.Fatalf("so-smol metrics = %+v", d)
	}
	h.m.dirty = true
	tabRow := strings.Split(h.screen(), "\n")[1]
	if strings.Contains(tabRow, "exceeds-so-smol") {
		t.Fatalf("so-smol should truncate long tab names, got %q", tabRow)
	}

	// Verify Bigus Monitor keeps 1-row tab height (matching text) with wide horizontal sizing and crisp ▎ accent.
	h.m.activateTab(0)
	setMode(settings.DensityBigusMonitor)
	if h.m.layout.tabBar.H != 1 {
		t.Fatalf("bigus-monitor tab bar height = %d, want 1", h.m.layout.tabBar.H)
	}
	f := h.m.render()
	cell := f.CellAt(0, 1)
	if cell.Text != "▎" && cell.Text != "|" {
		t.Fatalf("bigus-monitor active tab row 1 col 0 = %q, want accent bar", cell.Text)
	}
	if ratio := theme.Contrast(cell.Style.FG.Color, cell.Style.BG.Color); ratio < 3.0 {
		t.Fatalf("bigus-monitor active tab accent contrast = %.2f < 3.0", ratio)
	}

	// Verify Welcome tab also renders a clearly visible accent bar.
	h.resize(100, 30)
	h.m.showWelcome()
	h.m.dirty = true
	fw := h.m.render()
	tabX := 0
	for i := 0; i < h.m.active; i++ {
		tabX += h.m.tabWidth(h.m.tabs[i]) + h.m.density().tabGap
	}
	wCell := fw.CellAt(tabX, 1)
	if wCell.Text != "▎" && wCell.Text != "|" {
		t.Fatalf("welcome active tab col %d = %q, want accent bar", tabX, wCell.Text)
	}
	if ratio := theme.Contrast(wCell.Style.FG.Color, wCell.Style.BG.Color); ratio < 3.0 {
		t.Fatalf("welcome active tab accent contrast = %.2f < 3.0", ratio)
	}
}

func TestDensityModesDegradeGracefullyOnNarrowAndShortTerminals(t *testing.T) {
	p := &listeningPlugin{}
	h := newHarness(t, map[string]string{"note.md": "hello world\nsecond line\n"}, p)
	sizes := [][2]int{{24, 6}, {32, 10}, {40, 12}, {60, 16}, {120, 30}}
	for _, mode := range settings.Densities {
		if err := h.m.updateSettings(func(s *settings.Settings) { s.UI.Density = mode }); err != nil {
			t.Fatal(err)
		}
		for _, sz := range sizes {
			h.resize(sz[0], sz[1])
			h.m.dirty = true
			screen := h.screen()
			if len(strings.Split(screen, "\n")) != sz[1] {
				t.Fatalf("mode=%s size=%dx%d: unexpected row count", mode, sz[0], sz[1])
			}
			// Also exercise menu, confirm, and prompt measurement/draw at tight bounds.
			d := h.m.density().widget
			m := widget.NewMenu([]widget.MenuEntry{
				{Title: "Cut", Shortcut: "Ctrl+X", Enabled: true},
				{Title: "Copy", Shortcut: "Ctrl+C", Enabled: true},
			}, nil)
			m.SetDensity(d)
			mw, mh := m.Measure(sz[0], sz[1])
			if mw > sz[0] || mh > sz[1] {
				t.Fatalf("menu overflowed %dx%d in mode %s: %dx%d", sz[0], sz[1], mode, mw, mh)
			}
			cf := widget.NewConfirm(plugin.ConfirmOptions{Message: "Delete this file?"}, nil)
			cf.SetDensity(d)
			cw, ch := cf.Measure(sz[0], sz[1])
			if cw > sz[0] || ch > sz[1] {
				t.Fatalf("confirm overflowed %dx%d in mode %s: %dx%d", sz[0], sz[1], mode, cw, ch)
			}
			pr := widget.NewPrompt(plugin.PromptOptions{Label: "Rename file"}, nil)
			pr.SetDensity(d)
			pw, ph := pr.Measure(sz[0], sz[1])
			if pw > sz[0] || ph > sz[1] {
				t.Fatalf("prompt overflowed %dx%d in mode %s: %dx%d", sz[0], sz[1], mode, pw, ph)
			}
		}
	}
}
