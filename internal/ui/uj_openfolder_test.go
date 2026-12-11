package ui

import (
	"os"
	"path/filepath"
	"testing"

	"mdoffice/internal/core/settings"
)

func TestSwitchingFolderKeepsUnsavedEditsInRecoveryAndLeavesDiskAlone(t *testing.T) {
	h := newHarnessWith(t, map[string]string{"plum.md": "plum\n", "fig.md": "fig\n"}, func(o *Options) { o.Settings.Autosave.Mode = settings.AutosaveOff })
	other := t.TempDir()
	for _, name := range []string{"plum.md", "fig.md"} {
		if _, err := h.m.openPath(filepath.Join(h.root, name)); err != nil {
			t.Fatal(err)
		}
		h.typeText("edit ")
	}
	h.m.newDocument("")
	h.typeText("loose words")
	h.m.openFolder(other)
	if h.m.Relaunch() != filepath.Clean(other) || len(h.m.overlays) != 0 {
		t.Fatalf("relaunch %q, overlays %d", h.m.Relaunch(), len(h.m.overlays))
	}
	h.m.workspace.FlushRecovery()
	kept := map[string]bool{}
	for _, r := range h.m.workspace.Recoveries() {
		data, err := os.ReadFile(r.File)
		if err != nil {
			t.Fatal(err)
		}
		kept[string(data)] = true
	}
	for _, want := range []string{"edit plum\n", "edit fig\n", "loose words"} {
		if !kept[want] {
			t.Fatalf("no recovery copy holding %q: %v", want, kept)
		}
	}
	for name, want := range map[string]string{"plum.md": "plum\n", "fig.md": "fig\n"} {
		if data, _ := os.ReadFile(filepath.Join(h.root, name)); string(data) != want {
			t.Fatalf("%s on disk = %q", name, data)
		}
	}
	h.m.workspace.ReleaseRecovery()
	if n := len(h.m.workspace.Recoveries()); n != 3 {
		t.Fatalf("released copies stay offered, got %d", n)
	}
}

func TestOpeningTheOpenFolderDoesNotRelaunch(t *testing.T) {
	h := newHarness(t, map[string]string{"plum.md": "plum\n"})
	h.m.openFolder(h.root + "/")
	if h.m.Relaunch() != "" || h.m.quitting {
		t.Fatalf("relaunch %q quitting %v", h.m.Relaunch(), h.m.quitting)
	}
}
