package theme

import "testing"

func TestChromeAccentFollowsTheTintInsteadOfTheFirstStripe(t *testing.T) {
	for _, id := range []string{"rainbow-dark", "rainbow-light", "intersex-light", "nonbinary-light", "lesbian-dark", "genderfluid-light"} {
		th := NewRegistry().GetOrDefault(id)
		_, _, tint := th.spec.Tint.OKLCH()
		for _, role := range []Role{BorderFocused, DialogBorder, SidebarDirectory, LineNumberActive, LinkHover} {
			_, _, hue := th.Style(role).FG.OKLCH()
			if gap := hueGap(hue, tint); gap > chromeHueReach {
				t.Errorf("%s: %s is %.0f° away from the theme tint, chrome should share its hue", id, role, gap)
			}
		}
		_, _, focus := th.Style(ButtonFocused).BG.OKLCH()
		_, _, danger := th.Style(ButtonDanger).BG.OKLCH()
		if hueGap(focus, danger) < 30 {
			t.Errorf("%s: the focused button (%s) reads like the danger button (%s)", id, th.Style(ButtonFocused).BG, th.Style(ButtonDanger).BG)
		}
	}
}

func TestHeadingsStillWalkTheStripesFromTheFirstOne(t *testing.T) {
	th := NewRegistry().GetOrDefault("rainbow-dark")
	for i, stripe := range th.Stripes() {
		_, _, want := stripe.OKLCH()
		_, _, got := th.Style(HeadingRole(i + 1)).FG.OKLCH()
		if hueGap(got, want) > 20 {
			t.Errorf("heading %d has hue %.0f, stripe %s has hue %.0f", i+1, got, stripe, want)
		}
	}
}

func TestHighContrastFindMatchKeepsEveryAccentAtBodyContrast(t *testing.T) {
	reg := NewRegistry()
	for _, id := range []string{"high-contrast", "high-contrast-light", "high-contrast-warm-dark", "high-contrast-warm-light", "red-green-safe-dark", "red-green-safe-light", "tritanopia-safe-dark", "tritanopia-safe-light"} {
		th := reg.GetOrDefault(id)
		if !th.HighContrast {
			t.Errorf("%s: expected HighContrast=true", id)
		}
		bg := th.Style(FindMatch).BG
		for i, accent := range th.Accents() {
			if ratio := Contrast(accent, bg); ratio < th.MinContrast(TierBody) {
				t.Errorf("%s: accent %d %s on a find match %s is %.2f:1, high contrast promises %.0f:1", id, i, accent, bg, ratio, th.MinContrast(TierBody))
			}
		}
		if Distance(bg, th.Style(EditorBG).BG) < 0.1 || Distance(bg, th.Style(Selection).BG) < 0.05 {
			t.Errorf("%s: find match %s must stay apart from the editor %s and the selection %s", id, bg, th.Style(EditorBG).BG, th.Style(Selection).BG)
		}
	}
}

func TestGreyStripesCarryAHintOfTheFlagTintWithoutBecomingChrome(t *testing.T) {
	for _, id := range []string{"asexual-dark", "asexual-light", "agender-dark", "agender-light", "nonbinary-dark"} {
		th := NewRegistry().GetOrDefault(id)
		tinted := 0
		for _, accent := range th.Accents() {
			if _, ch, _ := accent.OKLCH(); ch >= 0.015 && ch < 0.04 {
				tinted++
			}
		}
		if tinted == 0 {
			t.Errorf("%s: no neutral accent carries the flag tint, the greys read as plain grey", id)
		}
		if _, ch, _ := th.Style(BorderFocused).FG.OKLCH(); ch < 0.04 {
			t.Errorf("%s: a grey took over the chrome accent (%s)", id, th.Style(BorderFocused).FG)
		}
	}
}

func TestTabSurfacesHaveCleanElevationHierarchyAndNoTextUnderline(t *testing.T) {
	for _, th := range Builtins() {
		bar := th.Style(TabBar)
		inactive := th.Style(TabInactive)
		hover := th.Style(TabHover)
		active := th.Style(TabActive)
		menu := th.Style(MenuBar)

		if bar.BG == menu.BG {
			t.Errorf("%s: TabBar.BG (%s) equals MenuBar.BG", th.ID, bar.BG)
		}
		if inactive.BG == bar.BG {
			t.Errorf("%s: TabInactive.BG (%s) equals TabBar.BG", th.ID, inactive.BG)
		}
		if inactive.BG == active.BG {
			t.Errorf("%s: TabInactive.BG (%s) equals TabActive.BG", th.ID, inactive.BG)
		}
		if active.Underline != UnderlineNone {
			t.Errorf("%s: TabActive.Underline = %v, want UnderlineNone", th.ID, active.Underline)
		}
		if !active.UnderlineColor.IsSet() {
			t.Errorf("%s: TabActive.UnderlineColor must stay set as accent color", th.ID)
		}
		if !active.Bold {
			t.Errorf("%s: TabActive.Bold = false, want true", th.ID)
		}

		barL, _, _ := bar.BG.OKLCH()
		inactL, _, _ := inactive.BG.OKLCH()
		hoverL, _, _ := hover.BG.OKLCH()
		actL, _, _ := active.BG.OKLCH()
		if !(barL < inactL && inactL < hoverL && hoverL < actL) {
			t.Errorf("%s: expected monotonic tab surface lightness bar < inactive < hover < active, got %.3f, %.3f, %.3f, %.3f",
				th.ID, barL, inactL, hoverL, actL)
		}
	}
}

func TestTableRolesMeetContrastOnAllEditorSurfaces(t *testing.T) {
	surfaces := []Role{EditorBG, CurrentLine, Selection}
	bodyRoles := []Role{MDTableHeader, MDMath, DiagError, DiagWarning, Text, TextMuted}
	dimRoles := []Role{MDTablePipe, MDTableDelimiter}

	for _, th := range Builtins() {
		bodyMin := th.MinContrast(TierBody)
		dimMin := th.MinContrast(TierDim)
		for _, surf := range surfaces {
			bg := th.Style(surf).BG
			for _, role := range bodyRoles {
				fg := th.Style(role).FG
				if ratio := Contrast(fg, bg); ratio < bodyMin {
					t.Errorf("%s: %s (%s) on %s (%s) = %.2f:1, want >= %.1f:1", th.ID, role, fg, surf, bg, ratio, bodyMin)
				}
			}
			for _, role := range dimRoles {
				fg := th.Style(role).FG
				if ratio := Contrast(fg, bg); ratio < dimMin {
					t.Errorf("%s: %s (%s) on %s (%s) = %.2f:1, want >= %.1f:1", th.ID, role, fg, surf, bg, ratio, dimMin)
				}
			}
		}
	}
}
