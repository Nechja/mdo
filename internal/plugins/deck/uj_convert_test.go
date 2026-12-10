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

func TestSlidesFromNoteTurnsSayLinesIntoSpeakerNotes(t *testing.T) {
	note := "# Soil\n\n## Question\n\nDoes moisture matter?\n\nSay: this came from the 2025 drought.\nsay: pause here\n\n```\nSay: code stays\n```\n"
	got, _ := slidesFromNote(strings.Split(note, "\n"), "soil")
	want := "# Soil\n\n---\n\n## Question\n\nDoes moisture matter?\n\n<!-- notes: this came from the 2025 drought. -->\n<!-- notes: pause here -->\n\n```\nSay: code stays\n```\n"
	if got != want {
		t.Fatalf("got:\n%s", got)
	}
}
