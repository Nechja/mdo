package draw

import (
	"fmt"
	"strings"
	"testing"

	"mdoffice/internal/core/theme"
)

func TestTintedNearWhiteTextStaysNeutralInSixteenColours(t *testing.T) {
	for _, hex := range []string{"#e4e8f0", "#f0e8e4", "#e8f0e4", "#d8dce6"} {
		fg := FromThemeColor(theme.MustHex(hex))
		got, _ := DownsamplePair(Depth16, fg, RGB(0x1a, 0x1b, 0x26))
		if got != indexColor(15) && got != indexColor(7) {
			t.Errorf("%s on near-black became %v, want white or light grey", hex, got)
		}
	}
}

func TestDarkTintedSurfacesStayDarkGrey(t *testing.T) {
	for _, hex := range []string{"#1a1b26", "#24283b", "#2a2b36"} {
		c := FromThemeColor(theme.MustHex(hex))
		for _, depth := range []Depth{Depth16, Depth256} {
			got := indexColor(nearestIndex(depth, c))
			if !isNeutral(got) || toTheme(got).Luminance() > 0.05 {
				t.Errorf("depth %d: surface %s became %v, want a dark neutral", depth, hex, got)
			}
		}
	}
}

func TestVividTextKeepsItsHueInSixteenColours(t *testing.T) {
	cases := map[string]int{"#a6e3a1": 10, "#f38ba8": 9, "#f9e2af": 11}
	for hex, want := range cases {
		got, _ := DownsamplePair(Depth16, FromThemeColor(theme.MustHex(hex)), RGB(0x1a, 0x1b, 0x26))
		if got != indexColor(want) {
			t.Errorf("%s became %v, want ANSI %d %v", hex, got, want, indexColor(want))
		}
	}
}

func TestEveryThemePairingKeepsItsContrastTier(t *testing.T) {
	for _, th := range theme.Builtins() {
		for _, depth := range []Depth{Depth256, Depth16} {
			var failures []string
			for _, p := range theme.Pairings() {
				if p.Underline || p.Tier == theme.TierFaint {
					continue
				}
				fg, bg := FromThemeColor(th.Style(p.Role).FG), FromThemeColor(th.Style(p.On).BG)
				if !fg.Set || !bg.Set {
					continue
				}
				want := min(contrast(fg, bg), [...]float64{bodyClarity, dimClarity}[p.Tier])
				qf, qb := DownsamplePair(depth, fg, bg)
				if got := contrast(qf, qb); got < want-1e-9 {
					failures = append(failures, fmt.Sprintf("%v on %v: %v on %v = %.2f, want %.2f", p.Role, p.On, qf, qb, got, want))
				}
			}
			if len(failures) > 0 {
				t.Errorf("%s at depth %d:\n%s", th.ID, depth, strings.Join(failures, "\n"))
			}
		}
	}
}

func TestHighlightsNeverShareASurfaceIndex(t *testing.T) {
	surfaces := []Color{RGB(0x1a, 0x1b, 0x26), RGB(0x16, 0x16, 0x1e)}
	highlight := RGB(0x22, 0x24, 0x30)
	for _, depth := range []Depth{Depth256, Depth16} {
		o := NewOutput(OutputOptions{Depth: depth, Surfaces: surfaces, Highlights: []Color{highlight}})
		got := o.style(Style{FG: RGB(0xe4, 0xe8, 0xf0), BG: highlight}, false).BG
		for _, s := range surfaces {
			if plain := o.style(Style{FG: RGB(0xe4, 0xe8, 0xf0), BG: s}, false).BG; plain == got {
				t.Errorf("depth %d: highlight shares index %d with surface %v", depth, got.R, s)
			}
		}
	}
}

func TestIndexedOutputSequences(t *testing.T) {
	f := testFrame(3, 1)
	c := f.Canvas()
	c.Set(0, 0, "a", 1, Style{FG: RGB(0xff, 0xff, 0xff), BG: RGB(0, 0, 0)})
	c.Set(1, 0, "b", 1, Style{FG: RGB(0xff, 0, 0), BG: RGB(0, 0, 0)})
	c.Set(2, 0, "c", 1, Style{FG: RGB(0x87, 0xaf, 0xd7), BG: RGB(0, 0, 0)})
	f.SetOutput(NewOutput(OutputOptions{Depth: Depth16}))
	if got := f.String(); !strings.Contains(got, ";97;40ma") || !strings.Contains(got, ";91;40mb") {
		t.Errorf("16-colour output = %q", got)
	}
	f.SetOutput(NewOutput(OutputOptions{Depth: Depth256}))
	if got := f.String(); !strings.Contains(got, ";38;5;231;48;5;16ma") || !strings.Contains(got, ";38;5;110;48;5;16mc") {
		t.Errorf("256-colour output = %q", got)
	}
}
