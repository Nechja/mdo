package pixels

import (
	"bytes"
	"mdoffice/internal/core/theme"
	"testing"
)

func TestAnEnlargedExportImportsBackAtItsOwnPixelSizeWithItsColourNames(t *testing.T) {
	original := New(5, 3)
	original.Set(0, 0, 6)
	original.Set(4, 2, 9)
	original.Set(2, 1, 1)
	for _, scale := range []int{1, 3, 8} {
		data, err := EncodePNG(original, scale)
		if err != nil {
			t.Fatal(err)
		}
		info, err := InspectPNG(data)
		if err != nil {
			t.Fatal(err)
		}
		if info.Scale != scale || info.Colours != 3 {
			t.Fatalf("×%d export inspected as %+v", scale, info)
		}
		back, err := ImportPNG(data, ImportOptions{Width: 5, Height: 3, MaxColours: 16})
		if err != nil {
			t.Fatal(err)
		}
		back.AdoptPaletteNames(original.Palette())
		if Format(back) != Format(original) {
			t.Fatalf("×%d round trip:\n%s\nwant:\n%s", scale, Format(back), Format(original))
		}
		again, _ := EncodePNG(back, scale)
		if !bytes.Equal(again, data) {
			t.Fatalf("×%d export changed after the round trip", scale)
		}
	}
}

func TestBlockScaleIsOneWhenBlocksDoNotLineUp(t *testing.T) {
	c := New(4, 4)
	c.Set(1, 0, 1)
	data, _ := EncodePNG(c, 2)
	info, _ := InspectPNG(data)
	if info.Scale != 2 {
		t.Fatalf("scale %d, want 2", info.Scale)
	}
	shifted := New(8, 8)
	shifted.Set(3, 0, 1)
	shifted.Set(4, 0, 1)
	data, _ = EncodePNG(shifted, 1)
	if info, _ := InspectPNG(data); info.Scale != 1 {
		t.Fatalf("a two pixel run starting at an odd column is not a ×2 block, got %d", info.Scale)
	}
}

func TestNewPalettesGetReadableColourNamesAndMatchingKeys(t *testing.T) {
	entries := NamedEntries([]RGB{theme.RGB(0xE4, 0x03, 0x03), theme.RGB(0x5B, 0xCE, 0xFA), theme.RGB(0xF5, 0xA9, 0xB8), theme.RGB(0xFF, 0xFF, 0xFF), theme.RGB(0xFA, 0xFA, 0xFA), theme.RGB(0xD6, 0x02, 0x70)})
	want := []struct {
		key  rune
		name string
	}{{'r', "red"}, {'c', "cyan"}, {'p', "pink"}, {'w', "white"}, {'W', "white 2"}, {'R', "rose"}}
	for i, w := range want {
		if entries[i].Name != w.name {
			t.Errorf("colour %s is named %q, want %q", Hex(entries[i].Colour), entries[i].Name, w.name)
		}
		if entries[i].Key != w.key {
			t.Errorf("%s has key %q, want %q", w.name, entries[i].Key, w.key)
		}
	}
	c := New(2, 1)
	c.RemapPalette([]RGB{theme.RGB(0x00, 0x38, 0xA8), theme.RGB(0xD6, 0x02, 0x70)})
	for _, entry := range c.Palette() {
		if !entry.Transparent && entry.Name == "" {
			t.Errorf("remapped colour %s has no name", Hex(entry.Colour))
		}
	}
}
