package pixels

import (
	"math"
	"mdoffice/internal/core/theme"
	"slices"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

type namedColour struct {
	name   string
	colour RGB
}

var colourNames = func() []namedColour {
	names := []namedColour{
		{"dark red", theme.RGB(0x8B, 0x00, 0x00)},
		{"maroon", theme.RGB(0x80, 0x00, 0x20)},
		{"coral", theme.RGB(0xFF, 0x7F, 0x50)},
		{"peach", theme.RGB(0xFF, 0xB0, 0x80)},
		{"gold", theme.RGB(0xFF, 0xC0, 0x00)},
		{"olive", theme.RGB(0x80, 0x80, 0x00)},
		{"lime", theme.RGB(0x7F, 0xFF, 0x00)},
		{"mint", theme.RGB(0x98, 0xFF, 0x98)},
		{"dark green", theme.RGB(0x00, 0x4B, 0x23)},
		{"sky blue", theme.RGB(0x87, 0xCE, 0xEB)},
		{"navy", theme.RGB(0x00, 0x00, 0x80)},
		{"indigo", theme.RGB(0x4B, 0x00, 0x82)},
		{"violet", theme.RGB(0x9B, 0x59, 0xD0)},
		{"lavender", theme.RGB(0xC8, 0xA2, 0xC8)},
		{"magenta", theme.RGB(0xFF, 0x00, 0xFF)},
		{"hot pink", theme.RGB(0xFF, 0x21, 0x8C)},
		{"rose", theme.RGB(0xD6, 0x02, 0x70)},
		{"tan", theme.RGB(0xD2, 0xB4, 0x8C)},
		{"beige", theme.RGB(0xF5, 0xF0, 0xDC)},
		{"charcoal", theme.RGB(0x2C, 0x2C, 0x2C)},
	}
	for _, entry := range DefaultPalette() {
		if !entry.Transparent {
			names = append(names, namedColour{entry.Name, entry.Colour})
		}
	}
	return names
}()

func ColourName(colour RGB) string {
	for _, named := range earthNames {
		if named.colour == colour {
			return named.name
		}
	}
	best, distance := "", math.Inf(1)
	for _, named := range colourNames {
		if named.colour == colour {
			return named.name
		}
		if d := Distance(colour, named.colour); d < distance {
			best, distance = named.name, d
		}
	}
	return best
}

func NamedEntries(colours []RGB) []PaletteEntry {
	entries := make([]PaletteEntry, 0, len(colours))
	used := map[rune]bool{transparentKey: true}
	count := map[string]int{}
	for _, colour := range colours {
		name := ColourName(colour)
		count[name]++
		if count[name] > 1 {
			name += " " + strconv.Itoa(count[name])
		}
		initial, _ := utf8.DecodeRuneInString(name)
		if used[initial] {
			initial = unicode.ToUpper(initial)
		}
		key := freeKey(used, initial)
		used[key] = true
		entries = append(entries, PaletteEntry{Key: key, Colour: colour, Name: name})
	}
	return entries
}

var earthNames = []namedColour{
	{"cream", theme.RGB(0xF3, 0xE9, 0xD2)},
	{"sand", theme.RGB(0xD9, 0xC1, 0x9A)},
	{"ochre", theme.RGB(0xC8, 0x90, 0x2E)},
	{"terracotta", theme.RGB(0xC8, 0x55, 0x3D)},
	{"rust", theme.RGB(0x9C, 0x3D, 0x1E)},
	{"moss", theme.RGB(0x6B, 0x7A, 0x3A)},
	{"sage", theme.RGB(0xA3, 0xB1, 0x8A)},
	{"umber", theme.RGB(0x5C, 0x40, 0x33)},
	{"espresso", theme.RGB(0x3B, 0x2A, 0x20)},
}

func EarthPalette() NamedPalette {
	colours := make([]RGB, len(earthNames))
	for i, named := range earthNames {
		colours[i] = named.colour
	}
	return NamedPalette{Name: "Earth", Colours: colours}
}

func ColourByName(text string) (RGB, bool) {
	wanted := strings.ReplaceAll(strings.ToLower(text), " ", "")
	if wanted == "" {
		return RGB{}, false
	}
	for _, named := range slices.Concat(colourNames, earthNames) {
		if strings.ReplaceAll(named.name, " ", "") == wanted {
			return named.colour, true
		}
	}
	return RGB{}, false
}
