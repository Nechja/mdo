package fuzzy

import "strings"

var accented = map[rune]string{
	'a': "àáâãäåāăą", 'A': "ÀÁÂÃÄÅĀĂĄ", 'c': "çćĉċč", 'C': "ÇĆĈĊČ", 'd': "ďđ", 'D': "ĎĐ",
	'e': "èéêëēĕėęě", 'E': "ÈÉÊËĒĔĖĘĚ", 'g': "ĝğġģ", 'G': "ĜĞĠĢ", 'h': "ĥħ", 'H': "ĤĦ",
	'i': "ìíîïĩīĭįı", 'I': "ÌÍÎÏĨĪĬĮİ", 'j': "ĵ", 'J': "Ĵ", 'k': "ķ", 'K': "Ķ",
	'l': "ĺļľŀł", 'L': "ĹĻĽĿŁ", 'n': "ñńņňŉ", 'N': "ÑŃŅŇ", 'o': "òóôõöøōŏő", 'O': "ÒÓÔÕÖØŌŎŐ",
	'r': "ŕŗř", 'R': "ŔŖŘ", 's': "śŝşšș", 'S': "ŚŜŞŠȘ", 't': "ţťŧț", 'T': "ŢŤŦȚ",
	'u': "ùúûüũūŭůűų", 'U': "ÙÚÛÜŨŪŬŮŰŲ", 'w': "ŵ", 'W': "Ŵ", 'y': "ýÿŷ", 'Y': "ÝŸŶ",
	'z': "źżž", 'Z': "ŹŻŽ",
}

var plain = func() map[rune]rune {
	out := map[rune]rune{}
	for base, forms := range accented {
		for _, r := range forms {
			out[r] = base
		}
	}
	return out
}()

func FoldRune(r rune) rune {
	if base, ok := plain[r]; ok {
		return base
	}
	return r
}

func Fold(s string) string {
	return strings.ReplaceAll(foldRunes(s), "ß", "ss")
}

func foldRunes(s string) string { return strings.Map(FoldRune, s) }
