package widget

import (
	"strings"
	"testing"
	"time"

	"mdoffice/internal/plugin"
	"mdoffice/internal/ui/draw"
)

func TestUJTheNewestShownToastOwnsTheActionKey(t *testing.T) {
	ts := NewToasts()
	ran := ""
	ts.PushActionFrom(ToastOrigin{Source: "mathlines"}, plugin.ToastWarn, "B5 leaves out row 4", "Extend to include row 4", "Alt+Shift+A", func() { ran = "extend" }, at(0))
	ts.PushActionFrom(ToastOrigin{Source: "shell"}, plugin.ToastInfo, "Reloaded Budget.md", "View Changes", "Alt+Shift+A", func() { ran = "view" }, at(10))
	if !ts.RunLatestAction(at(20)) || ran != "view" {
		t.Fatalf("the newer toast owns the key: ran %q", ran)
	}
}

func TestUJAWarningActionIsUnreachableOnceItsToastIsGone(t *testing.T) {
	for _, gone := range []struct {
		name string
		at   time.Time
		end  func(ts *Toasts)
	}{
		{"expired", at(10_001), func(*Toasts) {}},
		{"dismissed", at(1_000), func(ts *Toasts) { ts.items[0].expires = at(900) }},
		{"a minute later", at(70_000), func(*Toasts) {}},
	} {
		ts := NewToasts()
		ran := false
		ts.PushActionFrom(ToastOrigin{Source: "mathlines"}, plugin.ToastWarn, "B5 leaves out row 4", "Extend", "Alt+Shift+A", func() { ran = true }, at(0))
		gone.end(ts)
		if ts.HasAction(gone.at) || ts.RunLatestAction(gone.at) || ran {
			t.Fatalf("%s: the key still reaches a warning that is no longer shown", gone.name)
		}
	}
}

func TestUJAnyActionIsUnreachableOnceItsToastIsGone(t *testing.T) {
	ts := NewToasts()
	ran := false
	ts.PushActionFrom(ToastOrigin{Source: "export"}, plugin.ToastSuccess, "Exported to Note.html", "Open", "Alt+Shift+A", func() { ran = true }, at(0))
	if ts.RunLatestAction(at(60_000)) || ran {
		t.Fatal("the key reaches only a toast that is still shown")
	}
}

func TestUJAGoneNewerToastHandsTheKeyBackToAShownOlderOne(t *testing.T) {
	ts := NewToasts()
	ran := ""
	ts.PushActionFrom(ToastOrigin{Source: "mathlines"}, plugin.ToastWarn, "B5 leaves out row 4", "Extend", "Alt+Shift+A", func() { ran = "extend" }, at(0))
	ts.PushActionFrom(ToastOrigin{Source: "shell"}, plugin.ToastInfo, "Saved", "Open", "Alt+Shift+A", func() { ran = "open" }, at(100))
	if !ts.RunLatestAction(at(6_000)) || ran != "extend" {
		t.Fatalf("once the note leaves, the still-shown warning owns the key: ran %q", ran)
	}
}

func TestUJAPermissionToastNeverAnswersTheActionKey(t *testing.T) {
	ts := NewToasts()
	trusted := false
	ts.PushClickOnlyFrom(ToastOrigin{Source: "code"}, plugin.ToastWarn, "Language servers can run code from this project. Trust shop?", "Trust", func() { trusted = true }, at(0))
	if ts.HasAction(at(10)) || ts.RunLatestAction(at(10)) || trusted {
		t.Fatal("the key grants trust")
	}
	ran := ""
	ts.PushActionFrom(ToastOrigin{Source: "export"}, plugin.ToastInfo, "Exported", "Open", "Alt+Shift+A", func() { ran = "open" }, at(20))
	ts.items[1].expires = at(25)
	if ts.RunLatestAction(at(30)) || trusted {
		t.Fatalf("the key falls back to the trust toast: trusted %v ran %q", trusted, ran)
	}
	f := newFrame(80, 12)
	ts.Draw(f.Canvas(), at(1000), true, draw.Rect{})
	if text := f.PlainText(); !strings.Contains(text, "Trust") || strings.Contains(text, "Alt+Shift+A") {
		t.Fatalf("the trust toast shows its action without a key:\n%s", text)
	}
}

func TestUJAShownBulkUndoKeepsTheKeyOverNewerToasts(t *testing.T) {
	ts := NewToasts()
	ran := ""
	ts.PushUndoFrom(ToastOrigin{Source: "links"}, plugin.ToastSuccess, "Replaced 12 times in 4 notes", "Undo Replace in 4 notes", "Alt+Shift+A", func() { ran = "undo" }, at(0))
	ts.PushActionFrom(ToastOrigin{Source: "mathlines"}, plugin.ToastWarn, "B5 leaves out row 4", "Extend", "Alt+Shift+A", func() { ran = "extend" }, at(100))
	if !ts.RunLatestAction(at(200)) || ran != "undo" {
		t.Fatalf("ran %q", ran)
	}
}

func TestUJABulkUndoStaysHalfAMinute(t *testing.T) {
	ts := NewToasts()
	ts.PushUndoFrom(ToastOrigin{Source: "links"}, plugin.ToastSuccess, "Replaced 12 times in 4 notes", "Undo Replace in 4 notes", "Alt+Shift+A", func() {}, at(0))
	if !ts.Advance(at(29_000)) || !ts.HasAction(at(29_000)) {
		t.Fatal("the bulk undo left before half a minute")
	}
	if ts.HasAction(at(31_000)) {
		t.Fatal("the bulk undo is reachable after it left")
	}
}

func TestUJTheKeySkipsAnActionToastThatFoundNoRoomOnScreen(t *testing.T) {
	ts := NewToasts()
	ran := ""
	ts.PushUndoFrom(ToastOrigin{Source: "links"}, plugin.ToastSuccess, "Replaced in 4 notes", "Undo", "Alt+Shift+A", func() { ran = "undo" }, at(0))
	ts.PushActionFrom(ToastOrigin{Source: "b"}, plugin.ToastWarn, "newer", "Extend", "Alt+Shift+A", func() { ran = "extend" }, at(10))
	f := newFrame(60, 4)
	ts.Draw(f.Canvas(), at(100), true, draw.Rect{})
	if text := f.PlainText(); strings.Contains(text, "Replaced") || !strings.Contains(text, "Extend  Alt+Shift+A") {
		t.Fatalf("only the newer toast fits:\n%s", text)
	}
	if !ts.RunLatestAction(at(200)) || ran != "extend" {
		t.Fatalf("the key ran a toast nobody could see: ran %q", ran)
	}
}
