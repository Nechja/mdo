package spell

import (
	"sort"
	"strings"
	"unicode"
	"unicode/utf8"
)

type Range struct {
	Start, End int
}

type Misspelling struct {
	Start, End int
	Word       string
}

func (c *Checker) CheckLine(text string, skip []Range) []Misspelling {
	return c.CheckWindow(text, skip, 0, len(text))
}

const windowSlack = 1 << 10

func Window(text string, lo, hi int) (int, int) {
	lo, hi = min(max(lo, 0), len(text)), min(max(hi, 0), len(text))
	for stop := max(lo-windowSlack, 0); lo > stop; {
		r, size := utf8.DecodeLastRuneInString(text[:lo])
		if unicode.IsSpace(r) {
			break
		}
		lo -= size
	}
	for stop := min(hi+windowSlack, len(text)); hi < stop; {
		r, size := utf8.DecodeRuneInString(text[hi:])
		if unicode.IsSpace(r) {
			break
		}
		hi += size
	}
	return lo, hi
}

func (c *Checker) CheckWindow(text string, skip []Range, lo, hi int) []Misspelling {
	d := c.handle.Load().get()
	if d.err != nil {
		return nil
	}
	o := unpackOptions(c.opts.Load())
	if !sort.SliceIsSorted(skip, func(i, j int) bool { return skip[i].Start < skip[j].Start }) {
		skip = append([]Range(nil), skip...)
		sort.Slice(skip, func(i, j int) bool { return skip[i].Start < skip[j].Start })
	}
	var out []Misspelling
	si := 0
	eachWordIn(text, lo, hi, func(start, end int) {
		for si < len(skip) && skip[si].End <= start {
			si++
		}
		if si < len(skip) && skip[si].Start < end {
			return
		}
		w := text[start:end]
		if c.check(d, w, o) || c.abbreviation(d, text, start, end) {
			return
		}
		if o.IgnoreIdentifiers && slashJoined(text, start, end) && !strings.ContainsAny(strings.ToLower(w), "aeiouy") {
			return
		}
		if strings.HasPrefix(text[end:], "-") {
			if _, ok := d.prefixes[strings.ToLower(w)]; ok {
				return
			}
		}
		end -= possessiveSuffix(w)
		out = append(out, Misspelling{Start: start, End: end, Word: text[start:end]})
	})
	return out
}

func (c *Checker) abbreviation(d *dictionary, text string, start, end int) bool {
	if end >= len(text) || text[end] != '.' {
		return false
	}
	word := text[start : end+1]
	return d.has([]byte(strings.ToLower(word)), word, patternOf(word))
}

func slashJoined(text string, start, end int) bool {
	after := end+1 < len(text) && text[end] == '/' && isAlnumByte(text[end+1])
	before := start >= 2 && text[start-1] == '/' && isAlnumByte(text[start-2])
	return after || before
}

func possessiveSuffix(word string) int {
	last, size := utf8.DecodeLastRuneInString(word)
	if last != 's' && last != 'S' {
		return 0
	}
	mark, markSize := utf8.DecodeLastRuneInString(word[:len(word)-size])
	if !isApostrophe(mark) || len(word) == size+markSize {
		return 0
	}
	return size + markSize
}

func isApostrophe(r rune) bool {
	return r == '\'' || r == '’' || r == 'ʼ'
}

func isWordRune(r rune) bool {
	return unicode.IsLetter(r) || unicode.IsDigit(r) || unicode.Is(unicode.Mn, r)
}

func isConnector(r rune) bool {
	switch r {
	case '@', '#', '/', '~', '.', '\\', ':', '_', '-', '+':
		return true
	}
	return isApostrophe(r)
}

func eachWordIn(text string, lo, hi int, emit func(start, end int)) {
	for i := lo; i < hi; {
		r, size := utf8.DecodeRuneInString(text[i:])
		if unicode.IsSpace(r) {
			i += size
			continue
		}
		j := i
		for j < hi {
			r, size := utf8.DecodeRuneInString(text[j:])
			if unicode.IsSpace(r) {
				break
			}
			j += size
		}
		field(text, i, j, emit)
		i = j
	}
}

func field(text string, start, end int, emit func(start, end int)) {
	for start < end {
		s := text[start:end]
		from, body := urlStart(s)
		if from < 0 {
			runs(text, start, end, emit)
			return
		}
		runs(text, start, start+from, emit)
		start += urlEnd(s, body)
	}
}

func urlStart(s string) (from, body int) {
	from = -1
	for off := 0; off < len(s); {
		k := strings.Index(s[off:], "://")
		if k < 0 {
			break
		}
		k += off
		scheme := k
		for scheme > 0 && isSchemeByte(s[scheme-1]) {
			scheme--
		}
		if scheme < k {
			from, body = scheme, k+3
			break
		}
		off = k + 3
	}
	limit := len(s)
	if from >= 0 {
		limit = from
	}
	for off := 0; off+4 <= limit; off++ {
		if strings.EqualFold(s[off:off+4], "www.") && (off == 0 || !isAlnumByte(s[off-1])) {
			return off, off + 4
		}
	}
	return from, body
}

func isSchemeByte(b byte) bool {
	return b >= 'a' && b <= 'z' || b >= 'A' && b <= 'Z' || b >= '0' && b <= '9' || b == '+'
}

func urlEnd(s string, from int) int {
	depth := 0
	for i := from; i < len(s); i++ {
		switch s[i] {
		case '(', '[':
			depth++
		case ')', ']':
			if depth == 0 {
				return i
			}
			depth--
		case '>', '<', '"', '`':
			return i
		}
	}
	return len(s)
}

func runs(text string, start, end int, emit func(start, end int)) {
	for i := start; i < end; {
		r, size := utf8.DecodeRuneInString(text[i:end])
		if !isWordRune(r) && !isConnector(r) {
			i += size
			continue
		}
		j := i
		for j < end {
			r, size := utf8.DecodeRuneInString(text[j:end])
			if !isWordRune(r) && !isConnector(r) {
				break
			}
			j += size
		}
		run(text, i, j, emit)
		i = j
	}
}

func run(text string, start, end int, emit func(start, end int)) {
	s := text[start:end]
	core := strings.TrimLeftFunc(s, func(r rune) bool {
		return r == ':' || r == '-' || r == '_' || isApostrophe(r)
	})

	if strings.HasPrefix(core, "..") && !strings.HasPrefix(core, "../") {
		core = strings.TrimLeft(core, ".")
	}
	core = strings.TrimRightFunc(core, isConnector)
	if core == "" || notProse(core) {
		return
	}
	for i := start; i < end; {
		r, size := utf8.DecodeRuneInString(text[i:end])
		if !isWordRune(r) || r == '_' {
			i += size
			continue
		}
		j, last := i, i
		for j < end {
			r, size := utf8.DecodeRuneInString(text[j:end])
			switch {
			case isWordRune(r):
				last = j + size
			case r == '_':

			case isApostrophe(r) && j > i && startsWithLetter(text[j+size:end]):
			default:
				goto done
			}
			j += size
		}
	done:
		emit(i, last)
		i = max(j, last)
	}
}

func startsWithLetter(s string) bool {
	r, _ := utf8.DecodeRuneInString(s)
	return unicode.IsLetter(r)
}

func isAlnumByte(b byte) bool {
	return b >= utf8.RuneSelf || b >= '0' && b <= '9' || b >= 'a' && b <= 'z' || b >= 'A' && b <= 'Z'
}

func notProse(core string) bool {
	if strings.Contains(core, "::") || strings.ContainsRune(core, '\\') {
		return true
	}

	if i := strings.IndexByte(core, '@'); i >= 0 && i+1 < len(core) && isAlnumByte(core[i+1]) {
		return true
	}
	if core[0] == '#' && isHexColor(core[1:]) {
		return true
	}
	if core[0] == '.' || core[0] == '~' {
		return len(core) > 1
	}

	for i := 1; i+1 < len(core); i++ {
		if core[i] == '.' && isAlnumByte(core[i-1]) && isAlnumByte(core[i+1]) {
			return true
		}
	}
	if n := strings.Count(core, "/"); n > 0 {

		return core[0] == '/' || n >= 2
	}
	return false
}

func isHexColor(s string) bool {
	switch len(s) {
	case 3, 4, 6, 8:
	default:
		return false
	}
	for i := 0; i < len(s); i++ {
		b := s[i]
		if !(b >= '0' && b <= '9' || b >= 'a' && b <= 'f' || b >= 'A' && b <= 'F') {
			return false
		}
	}
	return true
}
