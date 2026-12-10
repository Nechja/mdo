package datefmt

import (
	"testing"
	"time"
)

func TestUJMonthAndDayNamesFollowTheLanguage(t *testing.T) {
	day := time.Date(2026, time.December, 9, 8, 5, 0, 0, time.UTC)
	for _, tc := range []struct{ lang, format, want string }{
		{"fr", "D MMMM YYYY", "9 décembre 2026"},
		{"fr", "dddd D MMM", "mercredi 9 déc."},
		{"de", "dddd, D. MMMM YYYY", "Mittwoch, 9. Dezember 2026"},
		{"es", "dddd, D [de] MMMM [de] YYYY", "miércoles, 9 de diciembre de 2026"},
		{"it", "D MMMM YYYY", "9 dicembre 2026"},
		{"pt", "dddd, D [de] MMMM", "quarta-feira, 9 de dezembro"},
		{"nl", "ddd D MMM YYYY", "wo 9 dec 2026"},
		{"en", "MMMM D, YYYY", "December 9, 2026"},
		{"", "dddd D MMMM", "Wednesday 9 December"},
		{"sv", "D MMMM YYYY", "9 December 2026"},
		{"de", "[Januar] MMMM", "Januar Dezember"},
		{"fr", "2006-01-02", "2026-12-09"},
	} {
		if got := FormatIn(day, tc.format, tc.lang); got != tc.want {
			t.Errorf("%s %q = %q, want %q", tc.lang, tc.format, got, tc.want)
		}
	}
	if LongFormat("fr", "CA") == "" || LongFormat("en", "US") == LongFormat("en", "GB") || LongFormat("ja", "JP") != "" {
		t.Fatal("long formats")
	}
}

func TestUJHeadingStyleIsReadFromAnExistingHeading(t *testing.T) {
	for _, tc := range []struct {
		day      time.Time
		heading  string
		lang     string
		next     time.Time
		wantNext string
	}{
		{time.Date(2026, 12, 8, 0, 0, 0, 0, time.UTC), "8 décembre", "fr", time.Date(2026, 12, 9, 0, 0, 0, 0, time.UTC), "9 décembre"},
		{time.Date(2026, 3, 2, 0, 0, 0, 0, time.UTC), "Lundi 2 mars 2026", "fr", time.Date(2026, 3, 3, 0, 0, 0, 0, time.UTC), "Mardi 3 mars 2026"},
		{time.Date(2025, 5, 1, 0, 0, 0, 0, time.UTC), "Donnerstag, 1. Mai 2025", "de", time.Date(2025, 5, 2, 0, 0, 0, 0, time.UTC), "Freitag, 2. Mai 2025"},
		{time.Date(2025, 7, 14, 0, 0, 0, 0, time.UTC), "14 de julio de 2025", "es", time.Date(2025, 7, 15, 0, 0, 0, 0, time.UTC), "15 de julio de 2025"},
		{time.Date(2025, 7, 14, 0, 0, 0, 0, time.UTC), "July 14, 2025", "en", time.Date(2025, 8, 1, 0, 0, 0, 0, time.UTC), "August 1, 2025"},
		{time.Date(2025, 7, 14, 0, 0, 0, 0, time.UTC), "14/07/2025", "it", time.Date(2025, 8, 1, 0, 0, 0, 0, time.UTC), "01/08/2025"},
	} {
		s, ok := StyleOf(tc.day, tc.heading, tc.lang)
		if !ok {
			t.Errorf("%q not recognised", tc.heading)
			continue
		}
		if got := s.Render(tc.next, tc.lang); got != tc.wantNext {
			t.Errorf("%q: next heading %q, want %q (style %+v)", tc.heading, got, tc.wantNext, s)
		}
	}
	if _, ok := StyleOf(time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC), "Kickoff with the team", "en"); ok {
		t.Fatal("ordinary heading taken for a date")
	}
}
