package diffview

import (
	"strings"
	"testing"
)

func TestUJEveryChangeActionStaysInANarrowHeader(t *testing.T) {
	acts := []Action{{Key: "u", Label: "use theirs", Run: func(Change) {}}, {Key: "k", Label: "keep yours", Run: func(Change) {}}, {Key: "a", Label: "keep both", Run: func(Change) {}}}
	v := New(Options{Title: "list.md", Before: "Theirs", After: "Yours", Old: []string{"a", "b", "c", "d", "e"}, New: []string{"A", "b", "C", "d", "E"}, Line: -1, Prose: true, Actions: acts})
	got := header(v, 100)
	for _, want := range []string{"u theirs", "k yours", "a both"} {
		if !strings.Contains(got, want) {
			t.Fatalf("header lacks %q:\n%s", want, got)
		}
	}
	if got := header(v, 200); !strings.Contains(got, "a keep both") {
		t.Fatalf("wide header shortened labels:\n%s", got)
	}
}
