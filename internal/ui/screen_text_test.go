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
