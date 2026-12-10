package ui

import (
	"path/filepath"
	"testing"
	"time"

	"mdoffice/internal/plugin"
	"mdoffice/internal/ui/widget"
)

func TestUJConflictBannerGoesOnceNothingIsLeftToResolve(t *testing.T) {
	h := newHarness(t, map[string]string{"scène.md": "# Scène\n\nOdile claqua la porte bruyamment.\n"})
	d, err := h.m.openPath(filepath.Join(h.root, "scène.md"))
	if err != nil {
		t.Fatal(err)
	}
	banner := func() {
		h.m.toasts.PushFrom(widget.ToastOrigin{Source: shellOwner, Place: conflictToast{d}}, plugin.ToastWarn, "You and someone else changed the same text in 1 place: pick which to keep.", h.m.now())
	}
	shown := func() int {
		h.m.toasts.Advance(h.m.now().Add(time.Second))
		return h.m.toasts.Len()
	}
	banner()
	h.m.openConflict(d, "# Scène\n\nOdile ferma la porte.\n")
	if shown() != 1 {
		t.Fatal("the banner went while a conflict was still open")
	}
	h.m.openConflict(d, d.Buffer().Text())
	if shown() != 0 {
		t.Fatal("the banner stayed with nothing left to resolve")
	}
}
