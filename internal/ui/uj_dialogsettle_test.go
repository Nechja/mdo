package ui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"

	"mdoffice/internal/plugin"
)

func confirmOptions(title, first, second string, choose func(int)) plugin.ConfirmOptions {
	return plugin.ConfirmOptions{Title: title, Message: title + "?", Buttons: []plugin.Button{{Label: first, Default: true}, {Label: second}}, OnChoice: choose}
}

func changedOnDiskDialog(t *testing.T) (*harness, string) {
	t.Helper()
	h := newHarness(t, map[string]string{"notes.md": "alpha\n"})
	file := filepath.Join(h.root, "notes.md")
	if _, err := h.m.openPath(file); err != nil {
		t.Fatal(err)
	}
	h.typeText("mine ")
	h.m.lastKey = h.m.lastKey.Add(-typingInFlightWindow - time.Millisecond)
	if err := os.WriteFile(file, []byte("theirs\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	h.send(tea.FocusMsg{})
	if !strings.Contains(h.screen(), "File changed on disk") {
		t.Fatalf("no dialog:\n%s", h.screen())
	}
	return h, file
}

func TestUJLettersAndSpaceRightAfterAnAutomaticDialogOpensGoToTheEditor(t *testing.T) {
	for _, typed := range []string{"k", "s", " ", "M", "ü"} {
		h, _ := changedOnDiskDialog(t)
		h.typeText(typed)
		if !strings.Contains(h.screen(), "File changed on disk") {
			t.Fatalf("%q pressed a button of a dialog that had just opened", typed)
		}
		if got := h.m.activeDoc().Buffer().Text(); got != "mine "+typed+"alpha\n" {
			t.Fatalf("%q did not reach the editor: %q", typed, got)
		}
	}
}

func TestUJSpaceNeverPressesAButtonInAnAutomaticDialog(t *testing.T) {
	h, _ := changedOnDiskDialog(t)
	if !strings.Contains(h.screen(), guardedTitleNote) {
		t.Fatalf("an automatic dialog does not say it is waiting:\n%s", h.screen())
	}
	o := h.m.topOverlay()
	o.opened = o.opened.Add(-automaticDialogSettle - time.Millisecond)
	if strings.Contains(h.screen(), guardedTitleNote) {
		t.Fatalf("a settled dialog still says it is waiting:\n%s", h.screen())
	}
	h.key(' ', 0, " ")
	if !strings.Contains(h.screen(), "File changed on disk") {
		t.Fatal("space pressed the default button of a dialog that opened by itself")
	}
	h.typeText("k")
	if strings.Contains(h.screen(), "File changed on disk") || !strings.Contains(h.m.status.text, "Kept your version") {
		t.Fatalf("the K shortcut stopped working once the dialog settled: %q\n%s", h.m.status.text, h.screen())
	}
}

func TestUJDialogsOpenedOnRequestStillTakeLettersAndSpace(t *testing.T) {
	h := newHarness(t, map[string]string{"a.md": "a\n"})
	chosen := -2
	h.m.confirm(shellOwner, confirmOptions("Pick", "Keep", "Other", func(i int) { chosen = i }))
	h.key(' ', 0, " ")
	if chosen != 0 {
		t.Fatalf("space on a dialog the user opened chose %d", chosen)
	}
	h.m.confirm(shellOwner, confirmOptions("Pick", "Keep", "Other", func(i int) { chosen = i }))
	h.typeText("o")
	if chosen != 1 {
		t.Fatalf("the O shortcut chose %d", chosen)
	}
}
