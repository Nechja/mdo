package ui

import (
	"strings"
	"testing"

	"mdoffice/internal/plugin"
)

var _ plugin.SystemEnv = (*host)(nil)

func TestHostScreenText(t *testing.T) {
	h := newHarness(t, map[string]string{
		"note.md": "Hello voice screen reader\nSecond visible line\n",
	})
	host := h.m.hostFor(shellOwner)

	h.m.width, h.m.height = 0, 0
	h.m.output.frames = framePair{}
	if got := host.ScreenText(); got != "" {
		t.Fatalf("zero-size ScreenText = %q, want empty", got)
	}

	h.resize(100, 30)
	if _, err := host.OpenDocument("note.md"); err != nil {
		t.Fatal(err)
	}
	_ = h.m.View()

	got := host.ScreenText()
	if got == "" {
		t.Fatal("ScreenText returned empty after View")
	}
	if strings.Contains(got, "\x1b") {
		t.Fatalf("ScreenText contains ANSI escape sequence: %q", got)
	}
	if !strings.Contains(got, "Hello voice screen reader") {
		t.Fatalf("ScreenText missing visible document content:\n%s", got)
	}
	if !strings.Contains(got, "Second visible line") {
		t.Fatalf("ScreenText missing second line:\n%s", got)
	}
	for i, line := range strings.Split(got, "\n") {
		if strings.HasSuffix(line, " ") {
			t.Fatalf("line %d has trailing space: %q", i, line)
		}
	}
}

func TestHostScreenSnapshot(t *testing.T) {
	h := newHarness(t, map[string]string{
		"note.md": "# Intro\n\nHello structured snapshot\n",
	})
	host := h.m.hostFor(shellOwner)
	h.resize(120, 36)
	if _, err := host.OpenDocument("note.md"); err != nil {
		t.Fatal(err)
	}
	host.Toast(plugin.ToastError, "Export failed")
	_ = h.m.View()

	snap := host.ScreenSnapshot()
	if snap.Focus.Kind != "editor" || snap.ActiveNote == nil || snap.ActiveNote.Name != "note.md" {
		t.Fatalf("unexpected focus/note: %+v", snap)
	}
	if snap.ActiveNote.Heading != "Intro" {
		t.Fatalf("Heading = %q, want Intro", snap.ActiveNote.Heading)
	}
	if len(snap.Toasts) == 0 || snap.Toasts[len(snap.Toasts)-1].Level != "error" {
		t.Fatalf("expected error toast in snapshot, got %+v", snap.Toasts)
	}
	foundEditor := false
	for _, r := range snap.Regions {
		if r.Kind == "editor" && strings.Contains(r.Text, "Hello structured snapshot") {
			foundEditor = true
		}
	}
	if !foundEditor {
		t.Fatalf("editor region missing note text: %+v", snap.Regions)
	}
}
