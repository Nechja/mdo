package icons

import (
	"testing"
	"unicode"

	"github.com/rivo/uniseg"
)

func TestEveryIconHasAGlyphInEverySetAndTheASCIISetIsPureASCII(t *testing.T) {
	ascii := New(KindASCII)
	for _, set := range []Set{New(KindUnicode), New(KindNerd), ascii} {
		for n := Name(0); n < nameCount; n++ {
			if set.Glyph(n) == "" {
				t.Errorf("%s set: icon %d has no glyph", set.Kind(), n)
			}
		}
	}
	for n := Name(0); n < nameCount; n++ {
		for _, r := range ascii.Glyph(n) {
			if r > unicode.MaxASCII {
				t.Errorf("ASCII glyph %q of icon %d is not ASCII", ascii.Glyph(n), n)
			}
		}
	}
	for tick := 0; tick < 8; tick++ {
		for _, r := range ascii.SpinnerFrame(tick) {
			if r > unicode.MaxASCII {
				t.Errorf("ASCII spinner frame %q is not ASCII", ascii.SpinnerFrame(tick))
			}
		}
	}
}

func TestLabelTransliteratesTypographyOnlyForTheASCIISet(t *testing.T) {
	if got := New(KindASCII).Label("Open… — 2×3 → “x” ↑↓"); got != `Open... - 2x3 -> "x" ^v` {
		t.Errorf("ASCII label = %q", got)
	}
	if got := New(KindUnicode).Label("Open…"); got != "Open…" {
		t.Errorf("unicode labels are left alone: %q", got)
	}
}

var nerdFontRanges = []struct {
	name   string
	lo, hi rune
}{
	{"Pomicons", 0xe000, 0xe00a},
	{"Powerline", 0xe0a0, 0xe0d7},
	{"Font Awesome Extension", 0xe200, 0xe2a9},
	{"Weather", 0xe300, 0xe3e3},
	{"Seti-UI", 0xe5fa, 0xe6b7},
	{"Devicons", 0xe700, 0xe7c5},
	{"Codicons", 0xea60, 0xec1e},
	{"Font Awesome", 0xf000, 0xf2e0},
	{"Font Logos", 0xf300, 0xf381},
	{"Octicons", 0xf400, 0xf533},
	{"Material Design", 0xf0001, 0xf1af0},
}

func isPrivateUse(r rune) bool {
	return (r >= 0xe000 && r <= 0xf8ff) || r >= 0xf0000
}

func TestEveryNerdGlyphIsARealNerdFontCodepointOneCellWide(t *testing.T) {
	nerd, plain := New(KindNerd), New(KindUnicode)
	private := 0
	for n := Name(0); n < nameCount; n++ {
		glyph := nerd.Glyph(n)
		runes := []rune(glyph)
		if len(runes) != 1 {
			t.Errorf("icon %d: nerd glyph %q is not a single codepoint", n, glyph)
			continue
		}
		if w := uniseg.StringWidth(glyph); w != 1 {
			t.Errorf("icon %d: nerd glyph %U is %d cells wide, layouts assume 1", n, runes[0], w)
		}
		if !isPrivateUse(runes[0]) {
			if glyph != plain.Glyph(n) {
				t.Errorf("icon %d: nerd glyph %U is neither a Nerd Font glyph nor the unicode fallback %q", n, runes[0], plain.Glyph(n))
			}
			continue
		}
		private++
		known := false
		for _, set := range nerdFontRanges {
			known = known || (runes[0] >= set.lo && runes[0] <= set.hi)
		}
		if !known {
			t.Errorf("icon %d: %U is outside every glyph set shipped by Nerd Fonts", n, runes[0])
		}
	}
	if private < 30 {
		t.Errorf("only %d nerd glyphs are private-use codepoints, the set should not silently fall back to unicode", private)
	}
}

func TestNerdSetGivesDistinctGlyphsToDistinctDocumentKinds(t *testing.T) {
	nerd := New(KindNerd)
	kinds := map[string]Name{}
	for _, n := range []Name{Write, Sheet, Deck, Pixels, Image, Code, Data, Text, Markdown, File, Folder} {
		if other, taken := kinds[nerd.Glyph(n)]; taken {
			t.Errorf("icons %d and %d share the nerd glyph %U", other, n, []rune(nerd.Glyph(n))[0])
		}
		kinds[nerd.Glyph(n)] = n
	}
}
