package datefmt

import (
	"testing"
	"time"
)

func TestUJMomentAndGoFormats(t *testing.T) {
	day := time.Date(2026, time.March, 4, 9, 7, 0, 0, time.UTC)
	for format, want := range map[string]string{
		"YYYY-MM-DD":      "2026-03-04",
		"DD-MM-YYYY dddd": "04-03-2026 Wednesday",
		"D MMM YYYY":      "4 Mar 2026",
		"MMMM D, YYYY":    "March 4, 2026",
		"ddd HH:mm":       "Wed 09:07",
		"2006-01-02":      "2026-03-04",
		"Monday 15:04":    "Wednesday 09:07",
		"[Week of] YYYY":  "Week of 2026",
		"Day 2006-01-02":  "Day 2026-03-04",
		"D/M":             "4/3",
	} {
		if got := Format(day, format); got != want {
			t.Errorf("Format(%q) = %q, want %q", format, got, want)
		}
	}
	for format, want := range map[string]bool{"YYYY-MM-DD": true, "2006-01-02": true, "notes": false, "": false} {
		if Valid(format) != want {
			t.Errorf("Valid(%q) = %v", format, !want)
		}
	}
}
