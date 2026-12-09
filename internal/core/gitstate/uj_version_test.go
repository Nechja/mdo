package gitstate

import (
	"testing"
	"time"
)

func TestVersionTimeReadsLikeACalendar(t *testing.T) {
	now := time.Date(2026, 12, 9, 10, 0, 0, 0, time.UTC)
	cases := map[time.Time]string{
		time.Date(2026, 12, 9, 8, 5, 0, 0, time.UTC):  "Today 08:05",
		time.Date(2026, 12, 8, 14, 5, 0, 0, time.UTC): "Yesterday 14:05",
		time.Date(2026, 12, 5, 9, 30, 0, 0, time.UTC): "Saturday 09:30",
		time.Date(2026, 10, 1, 9, 30, 0, 0, time.UTC): "1 Oct 09:30",
		time.Date(2025, 10, 1, 9, 30, 0, 0, time.UTC): "1 Oct 2025 09:30",
	}
	for then, want := range cases {
		if got := VersionTime(now, then); got != want {
			t.Errorf("VersionTime(%v) = %q, want %q", then, got, want)
		}
	}
	if VersionNote(Commit{Subject: "vault backup: 2026-12-09 10:00 (a.md)"}) != "Backed up" || VersionNote(Commit{Subject: "Fix intro"}) != "Fix intro" {
		t.Error("VersionNote")
	}
}
