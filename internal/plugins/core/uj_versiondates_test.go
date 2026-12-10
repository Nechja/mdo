package core

import (
	"testing"
	"time"
)

func TestUJVersionPickerUnderstandsHoursAndTimesOfDay(t *testing.T) {
	now := time.Date(2026, 12, 9, 15, 30, 0, 0, time.Local)
	today := time.Date(2026, 12, 9, 0, 0, 0, 0, time.Local)
	for query, want := range map[string]time.Time{
		"2 hours ago":    now.Add(-2 * time.Hour),
		"an hour ago":    now.Add(-time.Hour),
		"1 hour ago":     now.Add(-time.Hour),
		"30 minutes ago": now.Add(-30 * time.Minute),
		"this morning":   today.Add(12 * time.Hour),
		"this afternoon": today.Add(18 * time.Hour),
		"11:00":          today.Add(11*time.Hour + time.Minute),
		"9:15":           today.Add(9*time.Hour + 16*time.Minute),
		"16:00":          today.AddDate(0, 0, -1).Add(16*time.Hour + time.Minute),
	} {
		got, ok := dateCutoff(query, now)
		if !ok || !got.Equal(want) {
			t.Errorf("%q: got %v %v want %v", query, got, ok, want)
		}
	}
	for _, plain := range []string{"river", "25:00", "11:75"} {
		if _, ok := dateCutoff(plain, now); ok {
			t.Errorf("%q is not a time", plain)
		}
	}
}
