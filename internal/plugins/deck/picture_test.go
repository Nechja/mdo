package deck

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"testing"
	"time"

	"mdoffice/internal/adapters/memfs"
	"mdoffice/internal/core/theme"
	"mdoffice/internal/icons"
	"mdoffice/internal/ports"
)

type fileHost struct {
	laterHost
	fs ports.FS
}

func (h *fileHost) FS() ports.FS      { return h.fs }
func (h *fileHost) VaultRoot() string { return "/vault" }

func pictureDeck(t *testing.T) (*Plugin, *fileHost, *docState) {
	files := memfs.New()
	if err := files.MkdirAll("/vault"); err != nil {
		t.Fatal(err)
	}
	m := image.NewNRGBA(image.Rect(0, 0, 8, 8))
	for i := range m.Pix {
		m.Pix[i] = 200
	}
	m.SetNRGBA(0, 0, color.NRGBA{255, 0, 0, 255})
	var b bytes.Buffer
	if err := png.Encode(&b, m); err != nil {
		t.Fatal(err)
	}
	if err := files.WriteFile("/vault/pinned.png", b.Bytes()); err != nil {
		t.Fatal(err)
	}
	h := &fileHost{laterHost: laterHost{thumbHost: thumbHost{th: theme.NewRegistry().GetOrDefault("rainbow-dark"), ic: icons.New(icons.KindUnicode)}}, fs: files}
	p := New()
	p.h = h
	st := stateOf("## Pic\n\n![p](pinned.png)\n")
	st.dir = "/vault"
	return p, h, st
}

func TestPinnedPicturesAreLetGoWhenNotShown(t *testing.T) {
	p, h, st := pictureDeck(t)
	p.page(st, 0, 80, 30, false)
	h.finish()
	p.page(st, 0, 80, 30, false)
	if p.pinnedBytes == 0 {
		t.Fatal("a shown picture should be held while it is on screen")
	}
	p.releasePictures()
	if p.pinnedBytes != 0 {
		t.Fatalf("closing the presenter left %d bytes of pictures held", p.pinnedBytes)
	}
	p.pictureEpoch++
	p.page(st, 0, 80, 30, false)
	if p.pinnedBytes == 0 {
		t.Fatal("showing the slide again should hold the picture again")
	}
	for _, s := range p.pictureStates {
		s.used = time.Now().Add(-2 * pinnedFor)
	}
	p.recheckPictures(true)
	if p.pinnedBytes != 0 {
		t.Fatalf("pictures nobody showed for a while are still held: %d bytes", p.pinnedBytes)
	}
}
