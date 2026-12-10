package notetmpl

import (
	"testing"
	"time"
)

func TestUJTemplateDatesSpeakTheLocaleLanguage(t *testing.T) {
	now := time.Date(2026, time.December, 9, 14, 30, 0, 0, time.UTC)
	for lang, want := range map[string]string{
		"fr": "9 décembre 2026 · mercredi · Mercredi 9 décembre",
		"it": "9 dicembre 2026 · mercoledì · Mercoledì 9 dicembre",
		"nl": "9 december 2026 · woensdag · Woensdag 9 december",
		"":   "9 December 2026 · Wednesday · Wednesday 9 December",
	} {
		got, _ := Fill("{{date:D MMMM YYYY}} · {{date:dddd}} · {{date}}", Values{Now: now, DateFormat: "dddd D MMMM", Capital: true, Language: lang})
		if got != want {
			t.Errorf("%q: got %q want %q", lang, got, want)
		}
	}
}
