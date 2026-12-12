package ui

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"

	"mdoffice/internal/adapters/clipboard"
	"mdoffice/internal/adapters/config"
	"mdoffice/internal/adapters/history"
	"mdoffice/internal/adapters/osfs"
	"mdoffice/internal/app"
	"mdoffice/internal/core/settings"
	"mdoffice/internal/core/theme"
	"mdoffice/internal/plugin"
)

func newBenchModel(tb testing.TB, files map[string]string, plugins ...plugin.Plugin) *Model {
	tb.Helper()
	root := filepath.ToSlash(tb.TempDir())
	for name, content := range files {
		path := filepath.Join(root, name)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			tb.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			tb.Fatal(err)
		}
	}
	state := tb.TempDir()
	store := config.New(config.Paths{ConfigDir: state, StateDir: state})
	cfg := settings.Default()
	cfg.UI.ReducedMotion = true
	fsys := osfs.New(root)
	var m *Model
	ws := app.NewWorkspace(app.Options{
		FS:       fsys,
		Root:     root,
		StateDir: state,
		History:  history.New(fsys, state),
		Settings: func() settings.Settings {
			if m == nil {
				return cfg
			}
			return m.settings
		},
	})
	m = New(Options{
		Workspace: ws,
		Store:     store,
		Settings:  cfg,
		Themes:    theme.NewRegistry(),
		Clipboard: clipboard.NewMemory(),
		FS:        fsys,
		Plugins:   plugins,
		StateDir:  state,
		Version:   "bench",
	})
	tb.Cleanup(func() {
		m.sessionWriter.wait()
		ws.FlushRecovery()
	})
	m.Update(tea.WindowSizeMsg{Width: 120, Height: 40})
	m.View()
	return m
}

func benchMarkdownDoc(lines int) string {
	var b strings.Builder
	b.Grow(lines * 64)
	for i := range lines {
		switch i % 10 {
		case 0:
			fmt.Fprintf(&b, "## Heading %d\n", i/10+1)
		case 1:
			b.WriteString("Paragraph with **bold**, *italic*, `code`, and [[Linked Note]] syntax.\n")
		case 2:
			b.WriteString("- [ ] Action item to verify rendering and memory behavior\n")
		default:
			fmt.Fprintf(&b, "Line %04d: Regular markdown prose for benchmarking editor throughput.\n", i)
		}
	}
	return b.String()
}

func BenchmarkUIIdleRender(b *testing.B) {
	m := newBenchModel(b, map[string]string{"note.md": benchMarkdownDoc(500)})
	if _, err := m.openPath(m.absPath("note.md")); err != nil {
		b.Fatal(err)
	}
	m.render()
	b.ReportAllocs()
	for b.Loop() {
		_ = m.render()
	}
}

func BenchmarkUITypeKeystroke(b *testing.B) {
	m := newBenchModel(b, map[string]string{"note.md": benchMarkdownDoc(500)})
	if _, err := m.openPath(m.absPath("note.md")); err != nil {
		b.Fatal(err)
	}
	m.render()
	typeMsg := tea.KeyPressMsg{Code: 'a', Text: "a"}
	backMsg := tea.KeyPressMsg{Code: tea.KeyBackspace}
	b.ReportAllocs()
	for b.Loop() {
		m.Update(typeMsg)
		m.render()
		m.Update(backMsg)
		m.render()
	}
}

func BenchmarkUIScrollLargeDoc(b *testing.B) {
	m := newBenchModel(b, map[string]string{"large.md": benchMarkdownDoc(2000)})
	if _, err := m.openPath(m.absPath("large.md")); err != nil {
		b.Fatal(err)
	}
	m.render()
	down := tea.KeyPressMsg{Code: tea.KeyDown}
	up := tea.KeyPressMsg{Code: tea.KeyUp}
	step := 0
	b.ReportAllocs()
	for b.Loop() {
		if step%100 < 50 {
			m.Update(down)
		} else {
			m.Update(up)
		}
		step++
		m.render()
	}
}

func BenchmarkUIAnimatedThemeFrame(b *testing.B) {
	themes := []string{"aurora-pulse-dark", "spilled-beer-dark", "here-come-the-cats-dark"}
	for _, id := range themes {
		b.Run(id, func(b *testing.B) {
			m := newBenchModel(b, map[string]string{"note.md": benchMarkdownDoc(200)})
			if err := m.updateSettings(func(s *settings.Settings) { s.UI.ReducedMotion = false }); err != nil {
				b.Fatal(err)
			}
			if _, err := m.openPath(m.absPath("note.md")); err != nil {
				b.Fatal(err)
			}
			if err := m.setTheme(id, false); err != nil {
				b.Fatal(err)
			}
			m.render()
			start := time.Now()
			step := 0
			b.ReportAllocs()
			for b.Loop() {
				step++
				m.themeAnim.start = start.Add(-time.Duration(step*50) * time.Millisecond)
				m.render()
			}
		})
	}
}

func BenchmarkUIOpenCloseTab(b *testing.B) {
	m := newBenchModel(b, map[string]string{"note.md": benchMarkdownDoc(300)})
	path := m.absPath("note.md")
	b.ReportAllocs()
	for b.Loop() {
		if _, err := m.openPath(path); err != nil {
			b.Fatal(err)
		}
		m.render()
		if idx := m.active; idx >= 0 && idx < len(m.tabs) {
			m.closeTabNow(idx)
		}
	}
}
