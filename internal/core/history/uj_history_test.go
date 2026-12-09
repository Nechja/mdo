package history

import (
	"testing"
	"time"
)

func TestUJHistoryCoalescesTypingButKeepsSafetyCopies(t *testing.T) {
	now := time.Date(2026, 12, 9, 14, 5, 0, 0, time.Local)
	first := NewVersion(now, Saved, []byte("a"))
	if Decide(&first, NewVersion(now.Add(20*time.Second), Saved, []byte("ab")), now) != Replace {
		t.Fatal("a second save within a minute did not replace the first")
	}
	if Decide(&first, NewVersion(now.Add(20*time.Second), BeforeReload, []byte("ab")), now) != Add {
		t.Fatal("skipped the copy before a reload")
	}
	if Decide(&first, NewVersion(now.Add(time.Hour), BeforeReload, []byte("a")), now) != Skip {
		t.Fatal("kept identical text twice")
	}
	if Decide(&first, NewVersion(now.Add(2*time.Minute), Saved, []byte("abc")), now) != Add {
		t.Fatal("skipped a save after a minute")
	}
	if Decide(&first, NewVersion(now.Add(20*time.Second), Saved, []byte("ab")), now.Add(time.Second)) != Add {
		t.Fatal("replaced a version from an earlier session")
	}
}

func TestUJHistoryParsesItsOwnNames(t *testing.T) {
	v := NewVersion(time.Unix(1700000000, 5), BeforeReload, []byte("x"))
	got, ok := Parse(v.ID, 1)
	if !ok || got.Reason != BeforeReload || !got.At.Equal(v.At) || got.Hash != v.Hash {
		t.Fatalf("parse %q = %+v", v.ID, got)
	}
}

func TestUJHistoryThinsOldVersions(t *testing.T) {
	now := time.Date(2026, 12, 9, 12, 30, 0, 0, time.UTC)
	var vs []Version
	for i := range 3 {
		vs = append(vs, NewVersion(now.Add(-time.Duration(i)*time.Minute), Saved, []byte{byte(i)}))
	}
	for i := range 4 {
		vs = append(vs, NewVersion(now.Add(-3*24*time.Hour-time.Duration(i)*time.Minute), Saved, []byte{byte(10 + i)}))
	}
	vs = append(vs, NewVersion(now.Add(-60*24*time.Hour), Saved, []byte("old")))
	drop := Prune(vs, now)
	if len(drop) != 4 {
		t.Fatalf("dropped %d, want 4 (3 in the same old hour, 1 past a month)", len(drop))
	}
}

func TestUJHistoryLabelsReadPlainly(t *testing.T) {
	now := time.Date(2026, 12, 9, 15, 0, 0, 0, time.Local)
	v := NewVersion(time.Date(2026, 12, 9, 9, 12, 0, 0, time.Local), BeforeReload, nil)
	if got := Label(now, v); got != "Today 09:12 · before reload from disk" {
		t.Fatalf("label %q", got)
	}
	if got := Day(now, now.Add(-24*time.Hour)); got != "Yesterday" {
		t.Fatalf("day %q", got)
	}
}

func TestUJHistoryRetentionReadsFromTheRules(t *testing.T) {
	if Summary() != "kept 30 days" {
		t.Fatalf("summary %q", Summary())
	}
	if got := Retention(); got != "Every save is kept for a day, then one an hour for 7 days and one a day for 30 days." {
		t.Fatalf("retention %q", got)
	}
}
