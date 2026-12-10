package core

import (
	"testing"
	"time"

	"mdoffice/internal/core/history"
)

func everyTenMinutes(from time.Time, count int) []*version {
	var vs []*version
	for i := count - 1; i >= 0; i-- {
		vs = append(vs, at(from, i*10))
	}
	return vs
}

func TestUJASittingEndsAfterTwoHours(t *testing.T) {
	base := time.Date(2026, 12, 9, 9, 0, 0, 0, time.Local)
	rows := sittings(everyTenMinutes(base, 30))
	if len(rows) < 3 {
		t.Fatalf("five hours of steady saves make %d rows", len(rows))
	}
	for _, row := range rows {
		if row.At.Sub(row.start) > sittingLength {
			t.Errorf("a sitting spans %v", row.At.Sub(row.start))
		}
	}
}

func TestUJASittingEndsAtMidnight(t *testing.T) {
	base := time.Date(2026, 12, 8, 23, 30, 0, 0, time.Local)
	rows := sittings(everyTenMinutes(base, 6))
	if len(rows) != 2 || rows[0].At.Day() != 9 || rows[0].start.Day() != 9 || rows[1].At.Day() != 8 {
		t.Fatalf("rows across midnight: %d", len(rows))
	}
}

func TestUJASittingStartsWhereTheStoredSaveRunBegan(t *testing.T) {
	base := time.Date(2026, 12, 9, 9, 0, 0, 0, time.Local)
	v := at(base, 0)
	v.since = base.Add(-40 * time.Second)
	rows := sittings([]*version{at(base, 5), v})
	if len(rows) != 1 || !rows[0].start.Equal(v.since) {
		t.Fatalf("sitting starts %v, want %v", rows[0].start, v.since)
	}
}

func TestUJEarlierTodayNamesTheDayWhenTheVersionIsOlder(t *testing.T) {
	now := time.Date(2026, 12, 9, 15, 0, 0, 0, time.Local)
	saturday := time.Date(2026, 12, 5, 14, 3, 0, 0, time.Local)
	if got := startOfTodayLabel(now, saturday); got != "As of Saturday 14:03" {
		t.Errorf("older version: %q", got)
	}
	if got := startOfTodayLabel(now, now.Add(-6*time.Hour)); got != "Today 09:00" {
		t.Errorf("today's version: %q", got)
	}
	vs := []history.Version{{ID: "old", At: saturday}}
	if v, ok := startOfToday(vs, now); !ok || v.ID != "old" {
		t.Errorf("nothing saved today: the note stood as it was on Saturday: %+v", v)
	}
}

func TestUJThisMorningMeansTheSameInThePaletteAndThePicker(t *testing.T) {
	now := time.Date(2026, 12, 9, 15, 0, 0, 0, time.Local)
	cutoff, ok := dateCutoff("this morning", now)
	if !ok || !(paletteContext{now: now}).dated("this morning") {
		t.Fatal("this morning is a date word in both")
	}
	if cutoff.Hour() != 12 || cutoff.Day() != 9 {
		t.Fatalf("this morning: %v", cutoff)
	}
}
