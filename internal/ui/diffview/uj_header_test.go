package diffview

import (
	"strings"
	"testing"

	"mdoffice/internal/plugin"
)

func TestUJHeaderPutsTheFileNameFirstAndNeverCutsIt(t *testing.T) {
	v := New(Options{Title: "notes/projects/2026/quarterly-planning-review.md", Before: "Last commit", After: "Working copy", Old: []string{"a"}, New: []string{"b"}, Line: -1, OnOpenLine: func(int) {}, OnOpenTab: func() {}, OnCopy: func(string) {}, Path: "x"})
	for _, w := range []int{60, 100, 200} {
		got := header(v, w)
		if !strings.HasPrefix(strings.TrimSpace(got), "quarterly-planning-review.md") {
			t.Fatalf("width %d: name is not first or was cut:\n%s", w, got)
		}
	}
	if got := header(v, 300); !strings.Contains(got, "quarterly-planning-review.md · Last commit → Working copy · notes/projects/2026") {
		t.Fatalf("wide header:\n%s", got)
	}
}

func TestUJNarrowDiffDoesNotAdvertiseSideBySide(t *testing.T) {
	v := New(Options{Title: "a.md", Old: []string{"a"}, New: []string{"b"}, Line: -1})
	if got := header(v, 90); strings.Contains(got, "t side by side") {
		t.Fatalf("t cannot work this narrow:\n%s", got)
	}
	if got := header(v, 140); !strings.Contains(got, "t side by side") {
		t.Fatalf("wide:\n%s", got)
	}
}

func TestUJStepPastTheLastFileSaysTheReviewEnded(t *testing.T) {
	steps := 0
	v := New(Options{Title: "z.md", Old: []string{"a"}, New: []string{"b"}, Line: -1, AtEnd: true, Position: "file 3 of 3", OnStep: func(int) { steps++ }})
	v.HandleKey(plugin.KeyEvent{Key: "]"})
	if got := header(v, 160); steps != 0 || !strings.Contains(got, "End of review · ] starts over") {
		t.Fatalf("steps %d header:\n%s", steps, got)
	}
	v.HandleKey(plugin.KeyEvent{Key: "]"})
	if steps != 1 {
		t.Fatalf("second ] did not start over")
	}
}
