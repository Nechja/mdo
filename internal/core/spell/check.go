package spell

import (
	"bytes"
	"strings"
	"unicode"
	"unicode/utf8"
)

type shape struct {
	upper, lower, digits, runes int
	firstUpper                  bool
	apos, hyphen, under         bool

	nonLatin bool
}

func (s *shape) pattern() int {
	switch {
	case s.upper == 0:
		return patLower
	case s.upper == 1 && s.firstUpper:
		return patTitle
	case s.lower == 0:
		return patUpper
	}
	return patMixed
}

func (s *shape) note(r rune, first bool) {
	s.runes++
	switch {
	case r == '\'':
		s.apos = true
	case r == '-':
		s.hyphen = true
	case r == '_':
		s.under = true
	case unicode.IsUpper(r):
		s.upper++
		s.firstUpper = s.firstUpper || first
	case unicode.IsDigit(r):
		s.digits++
	case unicode.IsLetter(r):

		s.lower++
	}
	if r >= utf8.RuneSelf && unicode.IsLetter(r) && !unicode.Is(unicode.Latin, r) {
		s.nonLatin = true
	}
}

func patternOf(word string) int {
	var s shape
	for i, r := range word {
		s.note(r, i == 0)
	}
	return s.pattern()
}

func lowerASCII(word string, buf []byte, sh *shape) ([]byte, bool) {
	if len(word) > cap(buf) {
		return nil, false
	}
	for i := 0; i < len(word); i++ {
		b := word[i]
		switch {
		case b >= utf8.RuneSelf:
			return nil, false
		case b >= 'a' && b <= 'z':
			sh.lower++
		case b >= 'A' && b <= 'Z':
			sh.upper++
			sh.firstUpper = sh.firstUpper || i == 0
			b += 'a' - 'A'
		case b >= '0' && b <= '9':
			sh.digits++
		case b == '\'':
			sh.apos = true
		case b == '-':
			sh.hyphen = true
		case b == '_':
			sh.under = true
		}
		buf = append(buf, b)
	}
	sh.runes = len(word)
	return buf, true
}

var apostrophes = strings.NewReplacer("’", "'", "‘", "'", "ʼ", "'", "＇", "'", "\u00ad", "")

var compositions = map[rune][2]string{
	0x0300: {"aeiou", "àèìòù"},
	0x0301: {"aeiouy", "áéíóúý"},
	0x0302: {"aeiou", "âêîôû"},
	0x0303: {"ano", "ãñõ"},
	0x0308: {"aeiouy", "äëïöüÿ"},
	0x030A: {"a", "å"},
	0x0327: {"c", "ç"},
}

func normalize(word string) string {
	ascii := true
	for i := 0; i < len(word); i++ {
		if word[i] >= utf8.RuneSelf {
			ascii = false
			break
		}
	}
	if ascii {
		return word
	}
	word = apostrophes.Replace(word)
	if !strings.ContainsFunc(word, func(r rune) bool { return unicode.Is(unicode.Mn, r) }) {
		return word
	}
	out := make([]rune, 0, len(word))
	for _, r := range word {
		if c, ok := compositions[r]; ok && len(out) > 0 {
			base := out[len(out)-1]
			if i := strings.IndexRune(c[0], unicode.ToLower(base)); i >= 0 {
				composed := []rune(c[1])[utf8.RuneCountInString(c[0][:i])]
				if unicode.IsUpper(base) {
					composed = unicode.ToUpper(composed)
				}
				out[len(out)-1] = composed
				continue
			}
		}
		out = append(out, r)
	}
	return string(out)
}

func (c *Checker) Check(word string) bool {
	d := c.handle.Load().get()
	if d.err != nil {
		return true
	}
	return c.check(d, word, unpackOptions(c.opts.Load()))
}

func (c *Checker) check(d *dictionary, word string, o Options) bool {
	var buf [48]byte
	var sh shape
	low, ok := lowerASCII(word, buf[:0], &sh)
	if !ok {
		word = normalize(word)
		sh = shape{}
		for i, r := range word {
			sh.note(r, i == 0)
		}
		low = []byte(strings.ToLower(word))
	}
	letters := sh.upper + sh.lower
	if letters == 0 || sh.nonLatin {
		return true
	}
	if sh.digits > 0 {
		if valid, isOrdinal := ordinal(low); isOrdinal {
			return valid
		}
		if o.IgnoreDigits {
			return true
		}
	}
	if sh.under && o.IgnoreIdentifiers {
		return true
	}
	if sh.runes == 1 && o.IgnoreSingleLetters {
		return true
	}
	pat := sh.pattern()
	if d.has(low, word, pat) || c.userHas(low, word, pat) {
		return true
	}
	if pat == patUpper && o.IgnoreAllCaps {
		return true
	}
	if pat == patMixed && o.IgnoreIdentifiers && isCamelCase(word) {
		return true
	}
	if sh.apos {
		n := len(word)
		switch {
		case bytes.HasSuffix(low, []byte("'s")) && n > 2:
			return c.check(d, word[:n-2], o)
		case word[0] == '\'' || word[n-1] == '\'':

			return c.check(d, strings.Trim(word, "'"), o)
		case strings.Count(word, "'") >= 2:
			return c.joinedByAnd(d, strings.Split(word, "'"), o)
		}
	}
	if sh.hyphen {
		parts := strings.Split(word, "-")
		for i, p := range parts {
			if p == "" || c.check(d, p, o) {
				continue
			}
			if _, ok := d.prefixes[strings.ToLower(p)]; ok && i < len(parts)-1 {
				continue
			}
			return false
		}
		return true
	}
	if folded, changed := foldAccents(word); changed && sh.runes > 1 {
		return c.check(d, folded, o)
	}
	return false
}

func (c *Checker) joinedByAnd(d *dictionary, parts []string, o Options) bool {
	for i, part := range parts {
		inner := i > 0 && i < len(parts)-1
		if inner && strings.EqualFold(part, "n") {
			continue
		}
		if utf8.RuneCountInString(part) < 2 || !c.check(d, part, o) {
			return false
		}
	}
	return true
}

var accentFold = func() map[rune]rune {
	out := map[rune]rune{}
	for _, c := range compositions {
		bases, composed := []rune(c[0]), []rune(c[1])
		for i, r := range composed {
			out[r] = bases[i]
			out[unicode.ToUpper(r)] = unicode.ToUpper(bases[i])
		}
	}
	return out
}()

func foldAccents(word string) (string, bool) {
	changed := false
	folded := strings.Map(func(r rune) rune {
		if base, ok := accentFold[r]; ok {
			changed = true
			return base
		}
		return r
	}, word)
	return folded, changed
}

func ordinal(low []byte) (valid, isOrdinal bool) {
	n := len(low) - 2
	if n < 1 {
		return false, false
	}
	for _, b := range low[:n] {
		if b < '0' || b > '9' {
			return false, false
		}
	}
	suffix := string(low[n:])
	switch suffix {
	case "st", "nd", "rd", "th":
	default:
		return false, false
	}
	return suffix == ordinalSuffix(low[:n]), true
}

func ordinalSuffix(digits []byte) string {
	last := digits[len(digits)-1]
	teen := len(digits) >= 2 && digits[len(digits)-2] == '1'
	switch {
	case teen:
		return "th"
	case last == '1':
		return "st"
	case last == '2':
		return "nd"
	case last == '3':
		return "rd"
	}
	return "th"
}

func isCamelCase(word string) bool {
	rs := []rune(word)
	var humps [][]rune
	start := 0
	for i := 1; i < len(rs); i++ {
		prevUp, up := unicode.IsUpper(rs[i-1]), unicode.IsUpper(rs[i])
		nextLow := i+1 < len(rs) && unicode.IsLower(rs[i+1])
		if up && (!prevUp || nextLow) {
			humps = append(humps, rs[start:i])
			start = i
		}
	}
	humps = append(humps, rs[start:])
	if len(humps) < 2 {
		return false
	}
	for _, h := range humps {
		if len(h) < 2 {
			return false
		}
	}
	return true
}
