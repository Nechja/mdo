package ui

import (
	"time"

	tea "charm.land/bubbletea/v2"

	"mdoffice/internal/core/theme"
	"mdoffice/internal/icons"
	"mdoffice/internal/ui/draw"
)

type themeAnimState struct {
	ticking bool
	start   time.Time
}

func (m *Model) themeAnimated() bool {
	return m.focused && !m.settings.UI.ReducedMotion && m.activeTheme().HasAnimation()
}

func (m *Model) themePhase() float64 {
	th := m.activeTheme()
	if !th.HasAnimation() || m.settings.UI.ReducedMotion {
		return 0
	}
	return th.AnimationPhase(m.now().Sub(m.themeAnim.start).Milliseconds())
}

func (m *Model) themeAnimFrame() (*theme.Theme, float64, bool) {
	th := m.activeTheme()
	if !th.HasAnimation() || m.settings.UI.ReducedMotion {
		return th, 0, false
	}
	return th, m.themePhase(), true
}

func (m *Model) startThemeAnim() tea.Cmd {
	if !m.themeAnimated() {
		return nil
	}
	m.themeAnim.ticking = true
	return tea.Tick(themeAnimInterval, func(time.Time) tea.Msg { return themeAnimMsg{} })
}

func (m *Model) ensureThemeAnimTick() {
	if m.themeAnim.ticking || !m.themeAnimated() {
		return
	}
	m.themeAnim.ticking = true
	m.queue(tea.Tick(themeAnimInterval, func(time.Time) tea.Msg { return themeAnimMsg{} }))
}

func bugGlyph(c draw.Canvas, step int) string {
	if c.Icon(icons.BorderVertical) == "|" {
		if step%2 == 0 {
			return "m"
		}
		return "w"
	}
	if step%2 == 0 {
		return "⁖"
	}
	return "•"
}

func bubbleGlyph(c draw.Canvas, stage int) string {
	idx := ((stage % 4) + 4) % 4
	if c.Icon(icons.BorderVertical) == "|" {
		return [4]string{".", "o", "O", "*"}[idx]
	}
	return [4]string{"·", "°", "o", "."}[idx]
}

func catGlyph(step int) string {
	if step%2 == 0 {
		return "=^.^="
	}
	return "=^o^="
}

func (m *Model) drawAmbientStrip(c draw.Canvas, from, span int, bg draw.Color) {
	th, phase, ok := m.themeAnimFrame()
	if !ok {
		return
	}
	switch th.Animation.Kind {
	case theme.AnimBugs:
		if span < 6 {
			return
		}
		count := 1
		if span >= 20 {
			count = 2
		}
		for i, bug := range theme.BugPositions(phase, span, count) {
			fg := draw.FromThemeColor(th.AnimatedAccent(phase, i, bg.Color, 3.0))
			c.Set(from+bug.Pos, 0, bugGlyph(c, bug.Step), 1, draw.Style{FG: fg, BG: bg})
		}
	case theme.AnimBeer:
		if span < 6 {
			return
		}
		count := min(max(span/8, 2), 6)
		for i, b := range theme.BeerBubbles(phase, span, count) {
			fg := draw.FromThemeColor(th.AnimatedAccent(phase, i+b.Stage, bg.Color, 3.0))
			c.Set(from+b.Pos, 0, bubbleGlyph(c, b.Stage), 1, draw.Style{FG: fg, BG: bg})
		}
	case theme.AnimCats:
		const catWidth = 5
		if span < 10 {
			return
		}
		count := 1
		if span >= 24 {
			count = 2
		}
		for _, cat := range theme.CatParade(phase, span, catWidth, count) {
			fg := draw.FromThemeColor(th.AnimatedAccent(phase, cat.Accent, bg.Color, 4.5))
			c.Text(from+cat.Pos, 0, catGlyph(cat.Step), draw.Style{FG: fg, BG: bg})
		}
	}
}

func (m *Model) sweepMenuBarRGB(c draw.Canvas, titleW int, barBG draw.Color) {
	th, phase, ok := m.themeAnimFrame()
	if !ok || th.Animation.Kind != theme.AnimRGB {
		return
	}
	for x := 0; x < titleW; x++ {
		cell := c.Get(x, 0)
		if cell.Text == "" || cell.Text == " " || cell.Style.BG != barBG {
			continue
		}
		st := cell.Style
		st.FG = draw.FromThemeColor(th.AnimatedAccent(phase, x/3, st.BG.Color, 4.5))
		c.Set(x, 0, cell.Text, int(cell.Width), st)
	}
}

func (m *Model) sweepStatusBarRGB(c draw.Canvas, barBG draw.Color) {
	th, phase, ok := m.themeAnimFrame()
	if !ok || th.Animation.Kind != theme.AnimRGB {
		return
	}
	for col := 0; col < c.Width(); col++ {
		cell := c.Get(col, 0)
		if cell.Style.BG != barBG {
			continue
		}
		st := cell.Style
		accent := th.AnimatedAccent(phase, col/4, barBG.Color, 3.0)
		st.BG = draw.FromThemeColor(th.GlowSurface(barBG.Color, accent, phase))
		if cell.Text != "" && cell.Text != " " {
			st.FG = draw.FromThemeColor(th.AnimatedAccent(phase, col/4, st.BG.Color, 4.5))
		}
		c.Set(col, 0, cell.Text, int(cell.Width), st)
	}
}
