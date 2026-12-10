package links

import (
	"strings"
	"unicode"
	"unicode/utf8"
)

func replaceKeepingCase(find, with string, wholeWord bool) lineRewrite {
	return func(line string) (string, int) {
		if find == "" {
			return line, 0
		}
		var out strings.Builder
		count, from := 0, 0
		for at := 0; at < len(line); {
			n, ok := foldedPrefix(line[at:], find)
			if !ok || wholeWord && !wordBounded(line, at, at+n) {
				_, size := utf8.DecodeRuneInString(line[at:])
				at += size
				continue
			}
			out.WriteString(line[from:at])
			out.WriteString(inCaseOf(line[at:at+n], with))
			at += n
			from = at
			count++
		}
		if count == 0 {
			return line, 0
		}
		out.WriteString(line[from:])
		return out.String(), count
	}
}

func foldedPrefix(s, find string) (int, bool) {
	at := 0
	for _, want := range find {
		if at >= len(s) {
			return 0, false
		}
		got, size := utf8.DecodeRuneInString(s[at:])
		if !sameLetter(got, want) {
			return 0, false
		}
		at += size
	}
	return at, true
}

func sameLetter(a, b rune) bool {
	if a == b {
		return true
	}
	for r := unicode.SimpleFold(a); r != a; r = unicode.SimpleFold(r) {
		if r == b {
			return true
		}
	}
	return false
}

func inCaseOf(found, with string) string {
	upper, lower, letters := 0, 0, 0
	first := rune(0)
	for _, r := range found {
		if !unicode.IsLetter(r) {
			continue
		}
		if letters == 0 {
			first = r
		}
		letters++
		switch {
		case unicode.IsUpper(r):
			upper++
		case unicode.IsLower(r):
			lower++
		}
	}
	switch {
	case letters > 1 && upper == letters:
		return strings.ToUpper(with)
	case letters > 0 && lower == letters:
		return strings.ToLower(with)
	case unicode.IsUpper(first) && upper == 1:
		r, size := utf8.DecodeRuneInString(with)
		return string(unicode.ToUpper(r)) + with[size:]
	}
	return with
}
