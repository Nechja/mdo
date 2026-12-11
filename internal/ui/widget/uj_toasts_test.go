package widget

import (
	"strings"
	"testing"

	"mdoffice/internal/plugin"
	"mdoffice/internal/ui/draw"
)

func TestUJANewerToastFromTheSameSourceReplacesTheOlder(t *testing.T) {
	ts := NewToasts()
	from := ToastOrigin{Source: "mathlines"}
	ts.PushFrom(from, plugin.ToastInfo, "first note", at(0))
	ts.PushFrom(ToastOrigin{Source: "git"}, plugin.ToastInfo, "pushed", at(0))
	ts.PushFrom(from, plugin.ToastInfo, "second note", at(10))
	if ts.Len() != 2 || ts.items[0].text != "pushed" || ts.items[1].text != "second note" {
		t.Fatalf("got %d toasts: %q, %q", ts.Len(), ts.items[0].text, ts.items[len(ts.items)-1].text)
	}
}

func TestUJInformationalActionToastsLeaveSoonerThanFailures(t *testing.T) {
	ts := NewToasts()
	ran := 0
	ts.PushActionFrom(ToastOrigin{Source: "export"}, plugin.ToastSuccess, "Exported to Note.html", "Open · Copy Path", "Alt+Shift+A", func() { ran++ }, at(0))
	if !ts.HasAction(at(3500)) || !ts.RunLatestAction(at(3500)) || ran != 1 {
		t.Fatalf("the action is reachable while shown: ran %d", ran)
	}
	ts.PushActionFrom(ToastOrigin{Source: "export"}, plugin.ToastSuccess, "Exported again", "Open", "Alt+Shift+A", func() { ran++ }, at(5000))
	if ts.Advance(at(10200)) {
		t.Fatal("a success toast with an action is gone after about four seconds")
	}
	ts.PushActionFrom(ToastOrigin{Source: "git"}, plugin.ToastError, "Push failed", "Retry", "Alt+Shift+A", func() {}, at(0))
	if !ts.Advance(at(9000)) {
		t.Fatal("a failure with an action stays longer")
	}
}

func TestUJOnlyTheToastTheKeyRunsShowsTheKey(t *testing.T) {
	ts := NewToasts()
	ts.PushActionFrom(ToastOrigin{Source: "a"}, plugin.ToastWarn, "older", "Fix", "Alt+Shift+A", func() {}, at(0))
	ts.PushActionFrom(ToastOrigin{Source: "b"}, plugin.ToastWarn, "newer", "Undo", "Alt+Shift+A", func() {}, at(0))
	f := newFrame(60, 12)
	ts.Draw(f.Canvas(), at(1000), true, draw.Rect{})
	text := f.PlainText()
	if strings.Count(text, "Alt+Shift+A") != 1 || !strings.Contains(text, "Undo  Alt+Shift+A") || !strings.Contains(text, "Fix") {
		t.Fatalf("keys:\n%s", text)
	}
}

func TestUJAnActionToastInOneRowStillShowsItsAction(t *testing.T) {
	ts := NewToasts()
	ts.PushAction(plugin.ToastWarn, "Could not autosave", "Save As…", "Alt+Shift+A", func() {}, at(0))
	f := newFrame(60, 3)
	ts.Draw(f.Canvas(), at(1000), true, draw.Rect{})
	if !strings.Contains(f.PlainText(), "Save As…  Alt+Shift+A") {
		t.Fatalf("the action is dropped when room is tight:\n%s", f.PlainText())
	}
}

func TestUJToastsStayOffTheMenuBar(t *testing.T) {
	ts := NewToasts()
	ts.Push(plugin.ToastError, strings.Repeat("lorem ipsum ", 40), at(0))
	f := newFrame(60, 4)
	ts.Draw(f.Canvas(), at(1000), true, draw.Rect{W: 60, H: 1})
	if first := strings.Split(f.PlainText(), "\n")[0]; strings.TrimSpace(first) != "" {
		t.Fatalf("a toast covers the menu bar row: %q", first)
	}
}

func TestUJToastsAboutANoteLeaveWhenAnotherTabIsShown(t *testing.T) {
	ts := NewToasts()
	here, there := new(int), new(int)
	ts.PushFrom(ToastOrigin{Source: "mathlines", Place: here}, plugin.ToastInfo, "Back to editing text", at(0))
	ts.PushFrom(ToastOrigin{Source: "export"}, plugin.ToastInfo, "Copied", at(0))
	ts.DismissAwayFrom(here, at(100))
	if !ts.items[0].expires.After(at(100)) {
		t.Fatal("staying on the note keeps its toast")
	}
	ts.DismissAwayFrom(there, at(200))
	if ts.items[0].expires.After(at(200)) || !ts.items[1].expires.After(at(200)) {
		t.Fatal("only the toast about the note leaves")
	}
}

func TestUJAnUndoForABulkChangeStaysAsLongAsAWarning(t *testing.T) {
	ts := NewToasts()
	ts.PushUndoFrom(ToastOrigin{Source: "links"}, plugin.ToastSuccess, "Replaced 12 times in 4 notes", "Undo Replace in 4 notes", "Alt+Shift+A", func() {}, at(0))
	if !ts.Advance(at(9000)) {
		t.Fatal("the undo toast left before there was time to read it")
	}
	if !ts.HasAction(at(9000)) {
		t.Fatal("the undo is still reachable")
	}
}

func TestUJLaterToastsDoNotPushAnUndoOffScreen(t *testing.T) {
	ts := NewToasts()
	from := ToastOrigin{Source: "links"}
	ts.PushUndoFrom(from, plugin.ToastSuccess, "Replaced in 4 notes", "Undo Replace in 4 notes", "Alt+Shift+A", func() {}, at(0))
	ts.PushFrom(from, plugin.ToastSuccess, "Copied", at(100))
	ts.PushFrom(ToastOrigin{Source: "git"}, plugin.ToastInfo, "one", at(200))
	ts.PushFrom(ToastOrigin{Source: "spell"}, plugin.ToastInfo, "two", at(300))
	for _, item := range ts.items {
		if item.undoes {
			return
		}
	}
	t.Fatal("the undo toast was dropped to make room")
}

func TestUJAPlainNoteNeverPushesAnOfferOffScreen(t *testing.T) {
	ts := NewToasts()
	ts.PushActionFrom(ToastOrigin{Source: "export"}, plugin.ToastInfo, "Exported Note.html", "Open", "Alt+Shift+A", func() {}, at(0))
	ts.PushFrom(ToastOrigin{Source: "mathlines"}, plugin.ToastInfo, "Back to editing text", at(100))
	ts.PushFrom(ToastOrigin{Source: "git"}, plugin.ToastSuccess, "Pushed", at(200))
	if !ts.HasAction(at(300)) {
		t.Fatal("the offer was dropped to make room for plain notes")
	}
	ts.PushActionFrom(ToastOrigin{Source: "links"}, plugin.ToastInfo, "Renamed", "Also replace", "Alt+Shift+A", func() {}, at(400))
	offers := 0
	for _, item := range ts.items {
		if item.run != nil {
			offers++
		}
	}
	if offers != 1 {
		t.Fatalf("a newer offer may replace an older one, %d offers left", offers)
	}
}

func TestUJSuccessToastsLeaveBeforeWarningsAndOffers(t *testing.T) {
	ts := NewToasts()
	ts.PushActionFrom(ToastOrigin{Source: "export"}, plugin.ToastSuccess, "Exported Note.html", "Open · Copy Path", "Alt+Shift+A", func() {}, at(0))
	ts.PushFrom(ToastOrigin{Source: "git"}, plugin.ToastWarn, "Could not reach the server", at(0))
	ts.PushActionFrom(ToastOrigin{Source: "mathlines"}, plugin.ToastWarn, "Row 3 was added outside MDO", "Fix Formulas", "Alt+Shift+A", func() {}, at(0))
	ts.Advance(at(4200))
	var left []string
	for _, item := range ts.items {
		left = append(left, item.text)
	}
	if strings.Join(left, "|") != "Could not reach the server|Row 3 was added outside MDO" {
		t.Fatalf("after four seconds only the success toast has gone: %q", left)
	}
}
