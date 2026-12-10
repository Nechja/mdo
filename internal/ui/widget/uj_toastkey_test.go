package widget

import (
	"strings"
	"testing"

	"mdoffice/internal/plugin"
	"mdoffice/internal/ui/draw"
)

func TestUJTheKeyHintFollowsTheToastTheKeyWillRun(t *testing.T) {
	cases := []struct {
		name   string
		push   func(ts *Toasts, ran *string)
		height int
		keyed  string
	}{
		{"two sheet warnings", func(ts *Toasts, ran *string) {
			ts.PushActionFrom(ToastOrigin{Source: "mathlines"}, plugin.ToastWarn, "B9 adds up B2:B7 and leaves out row 8", "Extend", "Alt+Shift+A", func() { *ran = "Extend" }, at(0))
			ts.PushActionFrom(ToastOrigin{Source: "mathlines"}, plugin.ToastWarn, "D9 also adds up the summary in row 8", "Leave Row 8 Out", "Alt+Shift+A", func() { *ran = "Leave Row 8 Out" }, at(50))
		}, 14, "Leave Row 8 Out"},
		{"an undo outranks a newer warning", func(ts *Toasts, ran *string) {
			ts.PushUndoFrom(ToastOrigin{Source: "files"}, plugin.ToastSuccess, "Renamed 3 notes", "Undo", "Alt+Shift+A", func() { *ran = "Undo" }, at(0))
			ts.PushActionFrom(ToastOrigin{Source: "mathlines"}, plugin.ToastWarn, "Total leaves out a column", "Extend", "Alt+Shift+A", func() { *ran = "Extend" }, at(50))
		}, 14, "Undo"},
		{"an older toast pushed off the screen never owns the key", func(ts *Toasts, ran *string) {
			ts.PushActionFrom(ToastOrigin{Source: "mathlines"}, plugin.ToastWarn, "Short", "Extend", "Alt+Shift+A", func() { *ran = "Extend" }, at(0))
			ts.PushActionFrom(ToastOrigin{Source: "shell"}, plugin.ToastWarn, "Reloaded a note that changed outside while you were away from it for a while", "View", "Alt+Shift+A", func() { *ran = "View" }, at(50))
		}, 4, "View"},
	}
	for _, c := range cases {
		ts := NewToasts()
		ran := ""
		c.push(ts, &ran)
		f := newFrame(70, c.height)
		ts.Draw(f.Canvas(), at(1000), true, draw.Rect{})
		text := f.PlainText()
		if strings.Count(text, "Alt+Shift+A") != 1 || !strings.Contains(text, c.keyed+"  Alt+Shift+A") {
			t.Errorf("%s: hint on the wrong toast:\n%s", c.name, text)
			continue
		}
		if !ts.RunLatestAction(at(1100)) || ran != c.keyed {
			t.Errorf("%s: the key ran %q, the hint is on %q", c.name, ran, c.keyed)
		}
	}
}
