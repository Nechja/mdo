package datefmt

import (
	"testing"
	"time"
)

func TestUJParseReadsMonthWordsInTheLanguageAndInEnglish(t *testing.T) {
	want := time.Date(2026, time.December, 9, 0, 0, 0, 0, time.UTC)
	for _, tc := range []struct{ text, format, lang string }{
		{"9 dic 2026", "D MMM YYYY", "es"},
		{"9 Dic 2026", "D MMM YYYY", "es"},
		{"9 diciembre 2026", "D MMMM YYYY", "es"},
		{"9 de diciembre de 2026", "D [de] MMMM [de] YYYY", "es"},
		{"9. Dezember 2026", "D. MMMM YYYY", "de"},
		{"9. Dez. 2026", "D. MMM YYYY", "de"},
		{"9. Dez 2026", "D. MMM YYYY", "de"},
		{"Dec 9 2026", "MMM D YYYY", "es"},
		{"December 9, 2026", "MMMM D, YYYY", "de"},
		{"9 déc. 2026", "D MMM YYYY", "fr"},
		{"mercredi 9 décembre 2026", "dddd D MMMM YYYY", "fr"},
		{"2026-12-09", "YYYY-MM-DD", "es"},
		{"09.12.2026", "DD.MM.YYYY", "de"},
		{"2026-12-09", "2006-01-02", ""},
	} {
		got, ok := ParseIn(tc.text, tc.format, tc.lang, time.UTC)
		if !ok || !got.Equal(want) {
			t.Errorf("%s %q as %q = %v, %v", tc.lang, tc.text, tc.format, got, ok)
		}
	}
	for _, tc := range []struct{ text, format, lang string }{
		{"9 dic 2026", "D MMM YYYY", "de"},
		{"09 dic 2026", "D MMM YYYY", "es"},
		{"9 dic 2026", "D MMMM YYYY", "es"},
		{"31 feb 2026", "D MMM YYYY", "es"},
		{"jueves 9 diciembre 2026", "dddd D MMMM YYYY", "es"},
		{"9 dicx 2026", "D MMM YYYY", "es"},
		{"9 dic 2026 notes", "D MMM YYYY", "es"},
	} {
		if got, ok := ParseIn(tc.text, tc.format, tc.lang, time.UTC); ok {
			t.Errorf("%s %q as %q parsed to %v", tc.lang, tc.text, tc.format, got)
		}
	}
}

func TestUJNameStyleFindsTheLanguageOfAName(t *testing.T) {
	day := time.Date(2026, time.December, 8, 0, 0, 0, 0, time.UTC)
	for _, tc := range []struct{ text, format, lang, want string }{
		{"8 dic 2026", "D MMM YYYY", "es", "es"},
		{"Dec 8 2026", "MMM D YYYY", "es", "en"},
		{"8. Dezember 2026", "D. MMMM YYYY", "de", "de"},
		{"8 December 2026", "D MMMM YYYY", "de", "en"},
	} {
		if _, lang, ok := NameStyle(day, tc.text, tc.format, tc.lang); !ok || lang != tc.want {
			t.Errorf("%q: %s %v, want %s", tc.text, lang, ok, tc.want)
		}
	}
}
