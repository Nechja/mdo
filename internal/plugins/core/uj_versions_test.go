package core

import (
	"testing"
	"time"

	"mdoffice/internal/core/history"
	"mdoffice/internal/plugin"
)

func at(base time.Time, minutes int) *version {
	return &version{local: true, reason: history.Saved, EarlierVersion: plugin.EarlierVersion{At: base.Add(time.Duration(minutes) * time.Minute)}}
}

func TestUJRapidSavesGroupIntoSittings(t *testing.T) {
	base := time.Date(2026, 12, 9, 9, 0, 0, 0, time.Local)
	vs := []*version{at(base, 200), at(base, 195), at(base, 190), at(base, 60), at(base, 0)}
	vs[3].reason = history.BeforeEditing
	rows := sittings(vs)
	if len(rows) != 3 || rows[0] != vs[0] || rows[0].saves != 3 || rows[1] != vs[3] || rows[2] != vs[4] {
		t.Fatalf("rows %+v", rows)
	}
}

func TestUJWordChangeCountsAddedAndRemovedWords(t *testing.T) {
	added, removed := wordChange("We leave on Friday. Pack light.", "We leave on Sunday. Pack light and bring maps.")
	if added != 5 || removed != 2 {
		t.Fatalf("added %d removed %d", added, removed)
	}
}

func TestUJTypedDatesJumpToThatDay(t *testing.T) {
	now := time.Date(2026, 12, 9, 15, 0, 0, 0, time.Local)
	today := time.Date(2026, 12, 9, 0, 0, 0, 0, time.Local)
	for query, want := range map[string]time.Time{
		"yesterday":  today,
		"last week":  today.AddDate(0, 0, -6),
		"3 days ago": today.AddDate(0, 0, -2),
		"Monday":     today.AddDate(0, 0, -1),
	} {
		got, ok := dateCutoff(query, now)
		if !ok || !got.Equal(want) {
			t.Fatalf("%q: got %v %v want %v", query, got, ok, want)
		}
	}
	if _, ok := dateCutoff("river", now); ok {
		t.Fatal("plain words are not dates")
	}
}

func TestUJEarlierTodayIsHowTheNoteStoodWhenTodayBegan(t *testing.T) {
	now := time.Date(2026, 12, 9, 15, 0, 0, 0, time.Local)
	vs := []history.Version{
		{ID: "c", At: now.Add(-time.Hour)},
		{ID: "b", At: now.Add(-6 * time.Hour)},
		{ID: "a", At: now.Add(-4 * 24 * time.Hour)},
		{ID: "z", At: now.Add(-5 * 24 * time.Hour)},
	}
	if v, ok := startOfToday(vs, now); !ok || v.ID != "a" {
		t.Fatalf("got %+v %v", v, ok)
	}
	if v, ok := startOfToday(vs[:2], now); !ok || v.ID != "b" {
		t.Fatalf("new note today: got %+v %v", v, ok)
	}
	if _, ok := startOfToday(nil, now); ok {
		t.Fatal("no versions")
	}
}
