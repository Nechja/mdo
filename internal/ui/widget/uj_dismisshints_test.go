package widget

import (
	"testing"
	"time"

	"mdoffice/internal/plugin"
)

func TestUJDismissHintsLeavesProblemsActionsAndOtherPluginsAlone(t *testing.T) {
	now := time.Date(2026, 12, 10, 9, 0, 0, 0, time.UTC)
	var ts Toasts
	ts.PushFrom(ToastOrigin{Source: "sheets"}, plugin.ToastInfo, "Alt+A opens this table as a sheet", now)
	ts.PushFrom(ToastOrigin{Source: "sheets"}, plugin.ToastWarn, "A formula refers to itself", now)
	ts.PushActionFrom(ToastOrigin{Source: "sheets"}, plugin.ToastInfo, "Sorted", "Undo", "", func() {}, now)
	ts.PushFrom(ToastOrigin{Source: "git"}, plugin.ToastInfo, "Pulled 2 notes", now)
	ts.DismissHintsFrom("sheets", now)
	for _, item := range ts.items {
		gone := item.leaving(now)
		if want := item.text == "Alt+A opens this table as a sheet"; gone != want {
			t.Errorf("%q leaving = %v, want %v", item.text, gone, want)
		}
	}
}
