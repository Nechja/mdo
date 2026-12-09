package widget

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"mdoffice/internal/plugin"
	"mdoffice/internal/ui/draw"
)

func TestWrapTextBreaksLongPathsAtSeparators(t *testing.T) {
	got := WrapText("Could not open /home/someone/projects/markdown/notes/2026/december.md now", 20)
	want := []string{"Could not open", "/home/someone/", "projects/markdown/", "notes/2026/", "december.md now"}
	if strings.Join(got, "|") != strings.Join(want, "|") {
		t.Fatalf("got %q, want %q", got, want)
	}
}

func TestToastLinesKeepTheFileNameOfAHugePath(t *testing.T) {
	path := "/" + strings.Repeat("deeply/nested/", 30) + "the-file-you-want.md"
	lines := toastLines("Could not save "+path+": permission denied", 30, toastMaxLines, "…")
	if len(lines) > toastMaxLines {
		t.Fatalf("%d lines, want at most %d: %q", len(lines), toastMaxLines, lines)
	}
	text := strings.Join(lines, "")
	for _, want := range []string{"Could not save", "…", "the-file-you-want.md", "permission denied"} {
		if !strings.Contains(text, want) {
			t.Errorf("toast lost %q: %q", want, lines)
		}
	}
}

func TestToastLinesLeaveShortPathsAlone(t *testing.T) {
	lines := toastLines("Saved notes/today.md", 30, toastMaxLines, "…")
	if len(lines) != 1 || lines[0] != "Saved notes/today.md" {
		t.Fatalf("got %q", lines)
	}
}

func TestToastsKeepTheNewestTwoAndRefreshADuplicate(t *testing.T) {
	now := time.Unix(0, 0)
	ts := NewToasts()
	for _, text := range []string{"one", "two", "three", "four", "five"} {
		ts.Push(plugin.ToastInfo, text, now)
	}
	if ts.Len() != toastCapacity || ts.items[0].text != "four" || ts.items[1].text != "five" {
		t.Fatalf("want the newest two, got %d starting %q", ts.Len(), ts.items[0].text)
	}
	later := now.Add(time.Second)
	ts.Push(plugin.ToastInfo, "four", later)
	if ts.Len() != toastCapacity || !ts.items[0].expires.Equal(later.Add(toastLifetime(plugin.ToastInfo, "x"))) {
		t.Fatalf("a repeated toast refreshes its timer instead of stacking: %d", ts.Len())
	}
	if ts.Advance(now.Add(time.Hour)) {
		t.Fatal("expired toasts are dropped")
	}
}

func TestToastsNeverDropAWarningOrErrorToMakeRoom(t *testing.T) {
	now := time.Unix(0, 0)
	ts := NewToasts()
	ts.Push(plugin.ToastWarn, "careful", now)
	ts.Push(plugin.ToastError, "broken", now)
	ts.Push(plugin.ToastInfo, "saved", now)
	ts.Push(plugin.ToastSuccess, "done", now)
	var got []string
	for _, item := range ts.items {
		got = append(got, item.text)
	}
	if fmt.Sprint(got) != "[careful broken done]" {
		t.Fatalf("warnings and errors stay, the newest calm toast shows, older calm toasts make room: %q", got)
	}
}

func TestToastBandsSkipEveryAvoidedRow(t *testing.T) {
	got := freeBands(0, 20, []draw.Rect{{X: 0, Y: 18, W: 80, H: 1}, {}, {X: 10, Y: 5, W: 30, H: 4}})
	want := [][2]int{{0, 5}, {9, 18}, {19, 20}}
	if fmt.Sprint(got) != fmt.Sprint(want) {
		t.Fatalf("bands = %v, want %v", got, want)
	}
}
