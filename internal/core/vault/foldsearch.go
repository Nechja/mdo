package vault

import (
	"strings"
	"unicode"
	"unicode/utf8"
)

const byFrequency = " etaoinshrdlcumwfgypbvkjxqz"

func rarity(c byte) int {
	if i := strings.IndexByte(byFrequency, c); i >= 0 {
		return i
	}
	if c >= '0' && c <= '9' {
		return len(byFrequency)
	}
	return len(byFrequency) + 1
}

func upperASCII(c byte) byte {
	if c >= 'a' && c <= 'z' {
		return c - ('a' - 'A')
	}
	return c
}

func foldIndex(s, t string) int {
	if t == "" {
		return 0
	}
	if !utf8.ValidString(t) {
		return strings.Index(fold(s), t)
	}
	k, best := -1, -1
	for i := 0; i < len(t); i++ {
		if c := t[i]; c < utf8.RuneSelf {
			if r := rarity(c); r > best {
				k, best = i, r
			}
		}
	}
	if k < 0 {
		for start := 0; start+len(t) <= len(s); start++ {
			if utf8.RuneStart(s[start]) && foldHasPrefix(s[start:], t) {
				return start
			}
		}
		return -1
	}
	lo, hi := t[k], upperASCII(t[k])
	nextLo, nextHi := -2, -2
	if lo == hi {
		nextHi = -1
	}
	for from := k; from < len(s); {
		if nextLo != -1 && nextLo < from {
			nextLo = indexFrom(s, lo, from)
		}
		if nextHi != -1 && nextHi < from {
			nextHi = indexFrom(s, hi, from)
		}
		p := nextLo
		if p < 0 || (nextHi >= 0 && nextHi < p) {
			p = nextHi
		}
		if p < 0 {
			return -1
		}
		if start := p - k; start+len(t) <= len(s) && foldHasPrefix(s[start:], t) {
			return start
		}
		from = p + 1
	}
	return -1
}

func indexFrom(s string, c byte, from int) int {
	if i := strings.IndexByte(s[from:], c); i >= 0 {
		return from + i
	}
	return -1
}

func foldHasPrefix(s, t string) bool {
	var buf [utf8.UTFMax]byte
	for j := 0; j < len(t); {
		if j >= len(s) {
			return false
		}
		c := s[j]
		if c < utf8.RuneSelf {
			if c >= 'A' && c <= 'Z' {
				c += 'a' - 'A'
			}
			if c != t[j] {
				return false
			}
			j++
			continue
		}
		r, size := utf8.DecodeRuneInString(s[j:])
		n := min(size, len(t)-j)
		if lr := unicode.ToLower(r); lr != r && utf8.RuneLen(lr) == size {
			if string(utf8.AppendRune(buf[:0], lr)[:n]) != t[j:j+n] {
				return false
			}
		} else if s[j:j+n] != t[j:j+n] {
			return false
		}
		j += size
	}
	return true
}

func foldContains(s, t string) bool { return foldIndex(s, t) >= 0 }

func foldCount(s, t string) int {
	if t == "" || !utf8.ValidString(t) {
		return strings.Count(fold(s), t)
	}
	n := 0
	for {
		i := foldIndex(s, t)
		if i < 0 {
			return n
		}
		n++
		s = s[i+len(t):]
	}
}
