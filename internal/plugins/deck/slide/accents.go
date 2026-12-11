package slide

import "strings"

type mark int

const (
	markGrave mark = iota
	markAcute
	markCircumflex
	markTilde
	markDiaeresis
	markDot
	markMacron
	markDoubleAcute
	markCedilla
	markOgonek
	markPlain
)

type accented struct {
	letters string
	base    string
	mark    mark
}

var accentedLetters = []accented{
	{"ÀÈÌÒÙ", "AEIOU", markGrave},
	{"ÁÉÍÓÚÝĆĹŃŔŚŹ", "AEIOUYCLNRSZ", markAcute},
	{"ÂÊÎÔÛĈĜĤĴŜŴŶ", "AEIOUCGHJSWY", markCircumflex},
	{"ÃÑÕĨŨ", "ANOIU", markTilde},
	{"ÄËÏÖÜŸ", "AEIOUY", markDiaeresis},
	{"ÅŮĊĖĠİŻĂĔĞĬŎŬČĎĚŇŘŠŤŽĽ", "AUCEGIZAEGIOUCDENRSTZL", markDot},
	{"ĀĒĪŌŪ", "AEIOU", markMacron},
	{"ŐŰ", "OU", markDoubleAcute},
	{"ÇĢĶĻŅŖŞŢ", "CGKLNRST", markCedilla},
	{"ĄĘĮŲ", "AEIU", markOgonek},
	{"ĸŉ", "KN", markPlain},
}

func (f *bigFont) addAccents() {
	for _, set := range accentedLetters {
		bases := []rune(set.base)
		for i, r := range []rune(set.letters) {
			if base, ok := f.glyphs[bases[i]]; ok {
				f.glyphs[r] = f.withMark(base, set.mark)
			}
		}
	}
}

func (f *bigFont) withMark(base []string, m mark) []string {
	if m == markPlain {
		return base
	}
	width := len(base[0])
	row := markRow(width, m)
	if m == markCedilla || m == markOgonek {
		return append(squeeze(base, 1), row)
	}
	if f.height >= 7 {
		return append([]string{row, strings.Repeat(".", width)}, squeeze(base, 2)...)
	}
	return append([]string{row}, squeeze(base, 1)...)
}

func squeeze(rows []string, drop int) []string {
	out := append([]string(nil), rows...)
	for ; drop > 0; drop-- {
		at := 1
		for i := 1; i+1 < len(out); i++ {
			if out[i] == out[i+1] {
				at = i
				break
			}
		}
		out = append(out[:at], out[at+1:]...)
	}
	return out
}

func markRow(width int, m mark) string {
	c := width / 2
	var at []int
	switch m {
	case markGrave:
		at = []int{c - 1}
	case markAcute:
		at = []int{c + 1}
	case markCircumflex:
		at = []int{c - 1, c, c + 1}
	case markTilde:
		at = []int{c - 2, c - 1, c + 1, c + 2}
	case markDiaeresis:
		at = []int{c - 1, c + 1}
	case markMacron:
		at = []int{c - 2, c - 1, c, c + 1, c + 2}
	case markDoubleAcute:
		at = []int{c, c + 2}
	case markOgonek:
		at = []int{width - 2}
	default:
		at = []int{c}
	}
	row := []byte(strings.Repeat(".", width))
	for _, x := range at {
		row[min(max(x, 0), width-1)] = '#'
	}
	return string(row)
}
