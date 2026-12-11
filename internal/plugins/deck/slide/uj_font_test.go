package slide

import (
	"testing"
	"unicode"
)

func TestUJBlockFontCoversLatinOneAndExtendedACapitals(t *testing.T) {
	for name, font := range map[string]*bigFont{"large": largeFont, "small": smallFont} {
		for r := rune(0xC0); r <= 0x17F; r++ {
			if !unicode.IsLetter(r) {
				continue
			}
			rows, ok := font.glyph(r)
			if !ok {
				t.Errorf("%s font has no %c (U+%04X)", name, r, r)
				continue
			}
			if len(rows) != font.height {
				t.Errorf("%s font %c has %d rows", name, r, len(rows))
			}
			for _, row := range rows {
				if len(row) != len(rows[0]) {
					t.Errorf("%s font %c is not rectangular: %q", name, r, rows)
					break
				}
			}
		}
		for _, title := range []string{"Überblick", "ÉTUDE DE CAS", "Łódź", "Straße", "Ñandú", "Ærø", "Čeština", "İstanbul", "Őrség"} {
			if !font.supports(title) {
				t.Errorf("%s font refuses %q", name, title)
			}
		}
	}
}

func TestUJAccentedCapitalsKeepTheirLetterWidthAndShowTheMark(t *testing.T) {
	for _, pair := range [][2]rune{{'Ä', 'A'}, {'É', 'E'}, {'Ç', 'C'}, {'Ž', 'Z'}, {'Ï', 'I'}, {'Ą', 'A'}} {
		for name, font := range map[string]*bigFont{"large": largeFont, "small": smallFont} {
			marked, _ := font.glyph(pair[0])
			plain, _ := font.glyph(pair[1])
			if len(marked[0]) != len(plain[0]) {
				t.Errorf("%s %c is %d wide, %c is %d", name, pair[0], len(marked[0]), pair[1], len(plain[0]))
			}
			if equalRows(marked, plain) {
				t.Errorf("%s %c looks exactly like %c", name, pair[0], pair[1])
			}
		}
	}
	a, _ := largeFont.glyph('Ä')
	e, _ := largeFont.glyph('À')
	if equalRows(a, e) {
		t.Fatal("Ä and À look the same")
	}
}

func equalRows(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}
