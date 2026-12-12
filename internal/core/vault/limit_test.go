package vault

import (
	"strings"
	"testing"
)

func TestScanSkipsNotesTooLargeToOpen(t *testing.T) {
	saved := noteLimit
	noteLimit = 64
	defer func() { noteLimit = saved }()
	v, _ := build(t, map[string]string{"small.md": "# Small\n", "huge.md": "# Huge\n" + strings.Repeat("x", 100)})
	if v.Len() != 1 || v.Notes()[0].Path != "small.md" {
		t.Fatalf("indexed %d notes: %+v", v.Len(), v.Notes())
	}
}

func TestUpdateSkipsAndEvictsOversizedNotes(t *testing.T) {
	saved := noteLimit
	noteLimit = 64
	defer func() { noteLimit = saved }()
	v, _ := build(t, map[string]string{"small.md": "# Small\n"})

	// Inserting a new oversized note is rejected.
	v.Update("huge.md", "# Huge\n"+strings.Repeat("x", 100))
	if _, ok := v.Note("huge.md"); ok {
		t.Fatal("oversized note should not be indexed via Update")
	}

	// Stale stamp on UpdateAt must not evict an existing note.
	stamp := v.Stamp("small.md")
	if _, ok := v.UpdateAt("small.md", strings.Repeat("x", 100), stamp+99); ok {
		t.Fatal("UpdateAt with stale stamp should return false")
	}
	if _, ok := v.Note("small.md"); !ok {
		t.Fatal("stale UpdateAt should not have evicted small.md")
	}

	// Matching stamp evicts the now-oversized note cleanly.
	v.Update("small.md", strings.Repeat("x", 100))
	if _, ok := v.Note("small.md"); ok {
		t.Fatal("oversized Update should evict existing note")
	}
}
