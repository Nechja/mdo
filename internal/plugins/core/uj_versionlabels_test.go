package core

import (
	"strings"
	"testing"
	"time"
)

func TestUJSittingRowReadsFromFirstSaveToLast(t *testing.T) {
	now := time.Date(2026, 12, 9, 16, 0, 0, 0, time.Local)
	v := at(now, -26)
	v.saves, v.start = 3, now.Add(-4*time.Hour-16*time.Minute)
	got := v.label(now)
	if !strings.HasPrefix(got, "Today 11:44–15:34 · 3 saves") || strings.Contains(got, "since") {
		t.Fatalf("sitting label %q", got)
	}
	v.start = now.Add(-24 * time.Hour)
	if got := v.label(now); !strings.HasPrefix(got, "Yesterday 16:00 – Today 15:34") {
		t.Fatalf("sitting across days %q", got)
	}
}

func TestUJWordHintsSayWhatKindOfChange(t *testing.T) {
	for _, c := range []struct {
		older, newer string
		saves        int
		want         string
	}{
		{"a b", "a b c", 1, "+1 / −0 words"},
		{"a b", "a  b", 1, "spacing only"},
		{"a b", "a b", 1, "same text"},
		{"a b", "a c d", 3, "+2 / −1 words over 3 saves"},
	} {
		if got := wordsHint(c.older, c.newer, c.saves); got != c.want {
			t.Errorf("%q → %q: got %q want %q", c.older, c.newer, got, c.want)
		}
	}
}

func TestUJOldestRowHasNoAgoHintAmongWordCounts(t *testing.T) {
	now := time.Now()
	rows := []*version{at(now, -5), at(now, -60)}
	for _, v := range rows {
		v.loaded, v.text = true, "a b"
	}
	rows[0].text = "a b c"
	countWords(rows)
	if rows[0].words != "+1 / −0 words" || rows[1].words != "" {
		t.Fatalf("hints %q %q", rows[0].words, rows[1].words)
	}
}
