package widget

import (
	"testing"

	"mdoffice/internal/plugin"
)

func TestUJAShownWarningKeepsTheActionKeyOverALaterNote(t *testing.T) {
	ts := NewToasts()
	ran := ""
	ts.PushActionFrom(ToastOrigin{Source: "mathlines"}, plugin.ToastWarn, "B5 leaves out row 4", "Extend to include row 4", "Alt+Shift+A", func() { ran = "extend" }, at(0))
	ts.PushActionFrom(ToastOrigin{Source: "shell"}, plugin.ToastInfo, "Reloaded Budget.md", "View Changes", "Alt+Shift+A", func() { ran = "view" }, at(10))
	if !ts.RunLatestAction(at(20)) || ran != "extend" {
		t.Fatalf("the warning owns the key while it is shown: ran %q", ran)
	}
	ts.PushActionFrom(ToastOrigin{Source: "shell"}, plugin.ToastInfo, "Reloaded Budget.md again", "View Changes", "Alt+Shift+A", func() { ran = "view" }, at(30))
	if !ts.RunLatestAction(at(40)) || ran != "view" {
		t.Fatalf("once the warning is dismissed the newest note owns the key: ran %q", ran)
	}
	ts.PushActionFrom(ToastOrigin{Source: "mathlines"}, plugin.ToastWarn, "C5 leaves out row 4", "Extend", "Alt+Shift+A", func() { ran = "extend C" }, at(50))
	ts.PushActionFrom(ToastOrigin{Source: "shell"}, plugin.ToastInfo, "Saved", "Open", "Alt+Shift+A", func() { ran = "open" }, at(10100))
	if !ts.RunLatestAction(at(10110)) || ran != "open" {
		t.Fatalf("a warning that has left gives the key to the newer note: ran %q", ran)
	}
}

func TestUJAnUndoToastTakesTheActionKeyFromAWarning(t *testing.T) {
	ts := NewToasts()
	ran := ""
	ts.PushActionFrom(ToastOrigin{Source: "mathlines"}, plugin.ToastWarn, "B5 leaves out row 4", "Extend", "Alt+Shift+A", func() { ran = "extend" }, at(0))
	ts.PushUndoFrom(ToastOrigin{Source: "links"}, plugin.ToastSuccess, "Renamed 3 links", "Undo", "Alt+Shift+A", func() { ran = "undo" }, at(10))
	if !ts.RunLatestAction(at(20)) || ran != "undo" {
		t.Fatalf("ran %q", ran)
	}
}
