package ui

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"testing"
	"time"

	"mdoffice/internal/ui/draw"
)

func TestDropPluginStateCancelsOrphanedTimers(t *testing.T) {
	p := &listeningPlugin{}
	h := newHarness(t, nil, p)

	firedPlugin, firedShell := false, false
	h.m.scheduler.after(h.m, "bad-plugin", time.Second, func() { firedPlugin = true })
	h.m.scheduler.after(h.m, shellOwner, time.Second, func() { firedShell = true })

	if len(h.m.scheduler.timers) < 2 {
		t.Fatalf("expected >=2 timers scheduled, got %d", len(h.m.scheduler.timers))
	}
	h.m.dropPluginState("bad-plugin")
	for id, tm := range h.m.scheduler.timers {
		if tm.owner == "bad-plugin" {
			t.Fatalf("dropPluginState leaked timer %d for bad-plugin", id)
		}
		h.m.scheduler.fire(h.m, id)
	}
	if firedPlugin {
		t.Fatal("cancelled plugin timer must not fire after dropPluginState")
	}
	if !firedShell {
		t.Fatal("shell timer should still fire unaffected by dropPluginState")
	}
}

func TestSixelCacheClearsOnResizeAndRespectsCap(t *testing.T) {
	p := &listeningPlugin{}
	h := newHarness(t, nil, p)
	h.m.gfx.caps.Sixel = true
	h.m.gfx.caps.CellWidth, h.m.gfx.caps.CellHeight = 8, 16

	var buf bytes.Buffer
	img := image.NewRGBA(image.Rect(0, 0, 2, 2))
	img.Set(0, 0, color.RGBA{R: 255, G: 0, B: 0, A: 255})
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	payload := buf.Bytes()

	for i := uint32(1); i <= uint32(maxSixels+5); i++ {
		h.m.gfx.want = map[uint32]draw.Graphic{
			i: {ID: i, Rect: draw.Rect{X: 0, Y: 0, W: 1, H: 1}, Payload: func() []byte { return payload }},
		}
		h.m.drawSixels()
		if len(h.m.gfx.sixels) > maxSixels {
			t.Fatalf("sixel cache exceeded cap %d: got %d", maxSixels, len(h.m.gfx.sixels))
		}
	}
	if len(h.m.gfx.sixels) == 0 {
		t.Fatal("expected sixel cache to hold encoded entries")
	}
	h.m.graphicsResized()
	if len(h.m.gfx.sixels) != 0 {
		t.Fatalf("graphicsResized must clear sixel cache, still has %d entries", len(h.m.gfx.sixels))
	}
}

func TestBackgroundWriterLogsPanics(t *testing.T) {
	var caught any
	w := &backgroundWriter{onPanic: func(r any) { caught = r }}
	w.push(func() { panic("boom") })
	w.wait()
	if caught != "boom" {
		t.Fatalf("expected onPanic to catch %q, got %v", "boom", caught)
	}
}
