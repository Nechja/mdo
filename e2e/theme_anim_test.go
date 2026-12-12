package e2e

import (
	"testing"
	"time"

	"mdoffice/e2e/rig"
	"mdoffice/internal/core/theme"
)

func TestAnimatedThemePickerAndReducedMotionDeterminism(t *testing.T) {
	t.Parallel()
	tm := start(t, launch{args: []string{"Long.md"}, cols: 120, rows: 36})
	tm.WaitFor("# Long file")

	// Open Theme Picker via status bar click and select Neon Glow from the Animated collection.
	scr := chromeStatusSettled(tm, "Rainbow Dark")
	row := statusRow(tm)
	tm.Click(chromeFindOnRow(t, scr, row, "Rainbow Dark")+3, row)
	tm.WaitFor("Pick a theme")
	tm.Type("neon glow")
	tm.WaitFor("Neon Glow  neon-glow-dark")
	tm.Press("enter")
	tm.ExpectNoText("Pick a theme")
	chromeStatusHas(tm, "Neon Glow")
	chromeWaitConfig(t, tm, `theme = "neon-glow-dark"`)

	// With default reduced_motion = true, output settles cleanly and matches base theme colors.
	s := tm.WaitStable(200 * time.Millisecond)
	tm.ExpectCellBg(themeEmptyX, themeEmptyRow, chromeBg("neon-glow-dark", theme.EditorBG))
	if !s.Contains("# Long file") {
		t.Fatalf("document text missing under Neon Glow:\n%s", s.Text())
	}
	quit(t, tm)

	// Launch Aurora Pulse with motion enabled (reduced_motion = false): renders cleanly and stays responsive.
	live := start(t, launch{
		args:   []string{"Long.md"},
		config: "theme = \"aurora-pulse-dark\"\n[ui]\nreduced_motion = false\n",
		motion: true,
		cols:   120,
		rows:   36,
	})
	live.WaitFor("# Long file")
	chromeStatusHas(live, "Aurora Pulse")
	live.ExpectCellBg(themeEmptyX, themeEmptyRow, chromeBg("aurora-pulse-dark", theme.EditorBG))
	// Body text remains rock-solid while animated chrome ticks.
	textFg := chromeFg("aurora-pulse-dark", theme.Text)
	live.ExpectStyleAt("Line 1: the quick", func(c rig.Cell) bool { return c.Fg == textFg })
	quit(t, live)

	// Launch Neon Glow via --theme with motion enabled: visibly animates active tab chrome right from startup (no FocusMsg needed).
	neon := start(t, launch{
		args:   []string{"--theme", "neon-glow-dark", "Long.md"},
		config: "[ui]\nreduced_motion = false\n",
		motion: true,
		cols:   120,
		rows:   36,
	})
	s0 := neon.WaitFor("# Long file")
	chromeStatusHas(neon, "Neon Glow")
	initialAccent := s0.Cell(0, tabRow).Fg
	initialBg := s0.Cell(tabX(t, neon, "Long.md"), tabRow).Bg
	neon.WaitForFunc("Neon Glow active tab visibly animates from startup", func(s *rig.Screen) bool {
		return s.Cell(0, tabRow).Fg != initialAccent || s.Cell(tabX(t, neon, "Long.md"), tabRow).Bg != initialBg
	}, 3*time.Second)
	quit(t, neon)
}

func TestAnimatedPlayfulThemesRenderCleanlyAndFreezeUnderReducedMotion(t *testing.T) {
	t.Parallel()
	cases := []struct {
		id   string
		name string
	}{
		{"dragon-fire-dark", "Dragon Fire"},
		{"bugs-dark", "BUGS"},
		{"rgbhell-dark", "RGB Hell"},
		{"spilled-beer-dark", "Spilled Beer"},
		{"here-come-the-cats-dark", "Here Come the Cats"},
	}
	for _, tc := range cases {
		t.Run(tc.id, func(t *testing.T) {
			t.Parallel()
			// Reduced motion: settles deterministically with base theme colors.
			frozen := start(t, launch{
				args:   []string{"Long.md"},
				config: "theme = \"" + tc.id + "\"\n[ui]\nreduced_motion = true\n",
				cols:   120,
				rows:   36,
			})
			frozen.WaitFor("# Long file")
			chromeStatusHas(frozen, tc.name)
			frozen.WaitStable(200 * time.Millisecond)
			frozen.ExpectCellBg(themeEmptyX, themeEmptyRow, chromeBg(tc.id, theme.EditorBG))
			textFg := chromeFg(tc.id, theme.Text)
			frozen.ExpectStyleAt("Line 1: the quick", func(c rig.Cell) bool { return c.Fg == textFg })
			quit(t, frozen)

			// Motion enabled: animated chrome runs cleanly while body text stays rock-solid.
			live := start(t, launch{
				args:   []string{"Long.md"},
				config: "theme = \"" + tc.id + "\"\n[ui]\nreduced_motion = false\n",
				motion: true,
				cols:   120,
				rows:   36,
			})
			live.WaitFor("# Long file")
			chromeStatusHas(live, tc.name)
			live.ExpectCellBg(themeEmptyX, themeEmptyRow, chromeBg(tc.id, theme.EditorBG))
			live.ExpectStyleAt("Line 1: the quick", func(c rig.Cell) bool { return c.Fg == textFg })
			quit(t, live)
		})
	}
}
