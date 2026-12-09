package deck

import (
	"strings"
	"testing"
)

func TestSlidesFromNoteSplitsAtSecondLevelHeadings(t *testing.T) {
	note := "---\ntags: x\n---\n# Plan\n\nWhy we meet.\n\n## Goals\n\n- ship\n\n```sh\n## not a slide\n```\n\n---\n\n## Risks\n\nTime\n"
	got, count := slidesFromNote(strings.Split(note, "\n"), "plan")
	want := "# Plan\n\nWhy we meet.\n\n---\n\n## Goals\n\n- ship\n\n```sh\n## not a slide\n```\n\n---\n\n## Risks\n\nTime\n"
	if got != want || count != 3 {
		t.Fatalf("got %d slides:\n%s", count, got)
	}
}

func TestSlidesFromNoteWithoutTitleUsesTheFileName(t *testing.T) {
	got, count := slidesFromNote(strings.Split("## One\n\na\n\n## Two\n", "\n"), "notes")
	if want := "# notes\n\n---\n\n## One\n\na\n\n---\n\n## Two\n"; got != want || count != 3 {
		t.Fatalf("got %d slides:\n%q", count, got)
	}
}
