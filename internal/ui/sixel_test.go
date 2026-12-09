package ui

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"strings"
	"testing"
)

func TestSixelEncodesAScaledPictureWithItsColours(t *testing.T) {
	img := image.NewRGBA(image.Rect(0, 0, 2, 2))
	img.Set(0, 0, color.RGBA{R: 255, A: 255})
	img.Set(1, 0, color.RGBA{B: 255, A: 255})
	img.Set(0, 1, color.RGBA{R: 255, A: 255})
	var b bytes.Buffer
	if err := png.Encode(&b, img); err != nil {
		t.Fatal(err)
	}
	seq := encodeSixel(b.Bytes(), 8, 12)
	for _, want := range []string{"\x1bP0;1;0q\"1;1;8;12", "#180;2;100;0;0", "#5;2;0;0;100", "#180!4~", "\x1b\\"} {
		if !strings.Contains(seq, want) {
			t.Fatalf("sixel lacks %q: %q", want, seq)
		}
	}
	if encodeSixel([]byte("not a picture"), 8, 12) != "" {
		t.Fatal("an unreadable picture should draw nothing")
	}
}
