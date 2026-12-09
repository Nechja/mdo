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
	th := NewRegistry().GetOrDefault("high-contrast")
	bg := th.Style(FindMatch).BG
	for i, accent := range th.Accents() {
		if ratio := Contrast(accent, bg); ratio < th.MinContrast(TierBody) {
			t.Errorf("accent %d %s on a find match %s is %.2f:1, high contrast promises %.0f:1", i, accent, bg, ratio, th.MinContrast(TierBody))
		}
	}
	if Distance(bg, th.Style(EditorBG).BG) < 0.1 || Distance(bg, th.Style(Selection).BG) < 0.05 {
		t.Errorf("find match %s must stay apart from the editor %s and the selection %s", bg, th.Style(EditorBG).BG, th.Style(Selection).BG)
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
