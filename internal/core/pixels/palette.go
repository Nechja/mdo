package pixels

import (
	"mdoffice/internal/core/theme"
	"strings"
	"unicode"
	"unicode/utf8"
)

type PaletteEntry struct {
	Key         rune
	Colour      RGB
	Transparent bool
	Name        string
}

type NamedPalette struct {
	Name    string
	Colours []RGB
}

const (
	transparentKey = '.'
	keyPool        = "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789@%&*+=?!$^/|<>;,_"
)

func ValidKey(key rune) bool {
	if key == ' ' || key == '`' || key == '~' || key == utf8.RuneError {
		return false
	}
	return unicode.IsPrint(key) && !unicode.IsMark(key)
}

func DefaultPalette() []PaletteEntry {
	return []PaletteEntry{
		{Key: '.', Transparent: true},
		{Key: 'k', Colour: theme.RGB(0x00, 0x00, 0x00), Name: "black"},
		{Key: 'd', Colour: theme.RGB(0x40, 0x40, 0x40), Name: "dark grey"},
		{Key: 'e', Colour: theme.RGB(0x80, 0x80, 0x80), Name: "grey"},
		{Key: 's', Colour: theme.RGB(0xC0, 0xC0, 0xC0), Name: "silver"},
		{Key: 'w', Colour: theme.RGB(0xFF, 0xFF, 0xFF), Name: "white"},
		{Key: 'r', Colour: theme.RGB(0xE4, 0x03, 0x03), Name: "red"},
		{Key: 'o', Colour: theme.RGB(0xFF, 0x8C, 0x00), Name: "orange"},
		{Key: 'y', Colour: theme.RGB(0xFF, 0xED, 0x00), Name: "yellow"},
		{Key: 'g', Colour: theme.RGB(0x00, 0x80, 0x26), Name: "green"},
		{Key: 't', Colour: theme.RGB(0x00, 0xA8, 0xA8), Name: "teal"},
		{Key: 'c', Colour: theme.RGB(0x5B, 0xCE, 0xFA), Name: "cyan"},
		{Key: 'b', Colour: theme.RGB(0x00, 0x4D, 0xFF), Name: "blue"},
		{Key: 'p', Colour: theme.RGB(0x75, 0x07, 0x87), Name: "purple"},
		{Key: 'm', Colour: theme.RGB(0xF5, 0xA9, 0xB8), Name: "pink"},
		{Key: 'n', Colour: theme.RGB(0x61, 0x39, 0x15), Name: "brown"},
	}
}

func FlagPalettes() []NamedPalette {
	hex := func(values ...uint32) []RGB {
		colours := make([]RGB, len(values))
		for i, v := range values {
			colours[i] = theme.RGB(uint8(v>>16), uint8(v>>8), uint8(v))
		}
		return colours
	}
	return []NamedPalette{
		{"Rainbow", hex(0xE40303, 0xFF8C00, 0xFFED00, 0x008026, 0x004DFF, 0x750787)},
		{"Progress", hex(0xE40303, 0xFF8C00, 0xFFED00, 0x008026, 0x004DFF, 0x750787, 0xFFFFFF, 0xF5A9B8, 0x5BCEFA, 0x613915, 0x000000)},
		{"Trans", hex(0x5BCEFA, 0xF5A9B8, 0xFFFFFF)},
		{"Bi", hex(0xD60270, 0x9B4F96, 0x0038A8)},
		{"Pan", hex(0xFF218C, 0xFFD800, 0x21B1FF)},
		{"Lesbian", hex(0xD52D00, 0xFF9A56, 0xFFFFFF, 0xD362A4, 0xA30262)},
		{"Nonbinary", hex(0xFCF434, 0xFFFFFF, 0x9C59D1, 0x2C2C2C)},
		{"Ace", hex(0x000000, 0xA3A3A3, 0xFFFFFF, 0x800080)},
	}
}

func freeKey(used map[rune]bool, preferred rune) rune {
	if ValidKey(preferred) && !used[preferred] {
		return preferred
	}
	for _, key := range keyPool {
		if !used[key] {
			return key
		}
	}
	for key := rune(0xA1); ; key++ {
		if ValidKey(key) && !used[key] {
			return key
		}
	}
}

func cleanName(name string) string { return strings.Join(strings.Fields(name), " ") }

func normalisePalette(entries []PaletteEntry) []PaletteEntry {
	hasTransparent := false
	for _, entry := range entries {
		hasTransparent = hasTransparent || entry.Transparent
	}
	palette := make([]PaletteEntry, 0, len(entries)+1)
	if !hasTransparent {
		palette = append(palette, PaletteEntry{Key: transparentKey, Transparent: true})
	}
	palette = append(palette, entries...)
	if len(palette) > MaxPaletteSize {
		palette = palette[:MaxPaletteSize]
		if hasTransparent && !containsTransparent(palette) {
			palette[0] = PaletteEntry{Key: transparentKey, Transparent: true}
		}
	}
	used := make(map[rune]bool, len(palette))
	for i := range palette {
		entry := &palette[i]
		entry.Name = cleanName(entry.Name)
		if entry.Transparent {
			entry.Colour = RGB{}
		}
		if !ValidKey(entry.Key) || used[entry.Key] {
			entry.Key = 0
			continue
		}
		used[entry.Key] = true
	}
	for i := range palette {
		entry := &palette[i]
		if entry.Key != 0 {
			continue
		}
		preferred := rune(0)
		if entry.Transparent {
			preferred = transparentKey
		}
		entry.Key = freeKey(used, preferred)
		used[entry.Key] = true
	}
	return palette
}

func containsTransparent(palette []PaletteEntry) bool {
	for _, entry := range palette {
		if entry.Transparent {
			return true
		}
	}
	return false
}

func equalPalettes(a, b []PaletteEntry) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}
