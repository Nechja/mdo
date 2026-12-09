package mdlink

import (
	"strings"
	"unicode"
	"unicode/utf8"
)

func PlainText(s string) string {
	if !strings.ContainsAny(s, "*_`[\\~=") {
		return strings.TrimSpace(s)
	}
	var b strings.Builder
	stripInto(&b, s)
	return strings.TrimSpace(b.String())
}

func isWordByte(c byte) bool { return isAlpha(c) || isDigit(c) || c >= utf8.RuneSelf }

func stripInto(b *strings.Builder, s string) {
	for i := 0; i < len(s); {
		c := s[i]
		switch c {
		case '\\':
			if i+1 < len(s) && s[i+1] < utf8.RuneSelf && !isWordByte(s[i+1]) && s[i+1] != ' ' {
				b.WriteByte(s[i+1])
				i += 2
				continue
			}
		case '`', '*':
			i++
			continue
		case '~', '=':
			if i+1 < len(s) && s[i+1] == c {
				i += 2
				continue
			}
		case '_':

			if !(i > 0 && isWordByte(s[i-1]) && i+1 < len(s) && isWordByte(s[i+1])) {
				i++
				continue
			}
		case '!':
			if i+1 < len(s) && s[i+1] == '[' {
				i++
				continue
			}
		case '[':
			if strings.HasPrefix(s[i:], "[[") {
				if e := strings.Index(s[i+2:], "]]"); e >= 0 {
					inner := s[i+2 : i+2+e]
					if pipe := strings.IndexByte(inner, '|'); pipe >= 0 {
						stripInto(b, inner[pipe+1:])
					} else {
						b.WriteString(inner)
					}
					i += e + 4
					continue
				}
			} else if m, ok := parseMdLink(s, i, len(s)); ok {
				stripInto(b, s[i+1:m.textEnd])
				i = m.end
				continue
			}
		}
		b.WriteByte(c)
		i++
	}
}

func Slug(text string) string {
	text = strings.TrimSpace(text)
	var b strings.Builder
	b.Grow(len(text))
	for _, r := range text {
		switch {
		case r == ' ':
			b.WriteByte('-')
		case r == '-' || r == '_':
			b.WriteRune(r)
		case unicode.IsLetter(r) || unicode.IsDigit(r) || unicode.IsMark(r):
			b.WriteRune(unicode.ToLower(r))
		}
	}
	return b.String()
}

func unhex(c byte) (byte, bool) {
	switch {
	case c >= '0' && c <= '9':
		return c - '0', true
	case c|0x20 >= 'a' && c|0x20 <= 'f':
		return c | 0x20 - 'a' + 10, true
	}
	return 0, false
}

func DecodeDest(s string) string {
	if strings.IndexByte(s, '%') < 0 {
		return s
	}
	b := make([]byte, 0, len(s))
	for i := 0; i < len(s); i++ {
		if s[i] == '%' && i+2 < len(s) {
			hi, ok1 := unhex(s[i+1])
			lo, ok2 := unhex(s[i+2])
			if ok1 && ok2 {
				b = append(b, hi<<4|lo)
				i += 2
				continue
			}
		}
		b = append(b, s[i])
	}
	return string(b)
}

func EncodeDest(p string) string {
	const hex = "0123456789ABCDEF"
	need := false
	for i := 0; i < len(p); i++ {
		if destNeedsEscape(p[i]) {
			need = true
			break
		}
	}
	if !need {
		return p
	}
	b := make([]byte, 0, len(p)+8)
	for i := 0; i < len(p); i++ {
		c := p[i]
		if destNeedsEscape(c) {
			b = append(b, '%', hex[c>>4], hex[c&15])
		} else {
			b = append(b, c)
		}
	}
	return string(b)
}

func destNeedsEscape(c byte) bool {
	return c <= ' ' || c == 0x7f || strings.IndexByte("()<>#?%\"\\", c) >= 0
}
