package spell

import (
	"bytes"
	"compress/gzip"
	"embed"
	"encoding/binary"
	"fmt"
	"io"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"unicode/utf8"
)

//go:embed data/*.txt.gz
var dataFS embed.FS

type Language string

const (
	En   Language = "en"
	EnUS Language = "en_US"
	EnGB Language = "en_GB"
)

type langSpec struct {
	lists []string

	freq string

	prefixes []string
}

var enPrefixes = []string{
	"anti", "bi", "co", "counter", "cyber", "de", "ex", "inter", "intra",
	"macro", "meta", "micro", "mid", "mini", "multi", "neo", "non", "post",
	"pre", "pro", "proto", "pseudo", "quasi", "re", "semi", "sub", "super",
	"trans", "tri", "ultra", "un",
}

var registry = map[Language]langSpec{
	EnUS: {lists: []string{"en_common", "en_US"}, freq: "en_freq", prefixes: enPrefixes},
	EnGB: {lists: []string{"en_common", "en_GB"}, freq: "en_freq", prefixes: enPrefixes},
	En:   {lists: []string{"en_common", "en_US", "en_GB"}, freq: "en_freq", prefixes: enPrefixes},
}

func Languages() []Language {
	out := make([]Language, 0, len(registry))
	for l := range registry {
		out = append(out, l)
	}
	sort.Slice(out, func(i, j int) bool { return out[i] < out[j] })
	return out
}

const (
	patLower = iota
	patTitle
	patUpper
	patMixed
)

const (
	fLower uint32 = 1 << patLower
	fTitle uint32 = 1 << patTitle
	fUpper uint32 = 1 << patUpper
	fOther uint32 = 1 << patMixed
	fMask  uint32 = 0xF
)

const noRank = 0xFFFF

type wordList struct {
	index map[string]uint32

	variants map[string][]string

	orig   []string
	low    []string
	mask   []uint32
	rank   []uint16
	nrunes []uint8
}

type dictionary struct {
	lists    []*wordList
	prefixes map[string]struct{}
	affixed  *affixed
	err      error
}

func (d *dictionary) has(low []byte, word string, pat int) bool {
	if d.affixed != nil && d.affixed.accepts(string(low), pat) {
		return true
	}
	for _, l := range d.lists {
		v, ok := l.index[string(low)]
		if !ok {
			continue
		}
		if accepts(v&fMask, pat) {
			return true
		}
		if pat == patMixed && v&fOther != 0 {
			for _, x := range l.variants[string(low)] {
				if x == word {
					return true
				}
			}
		}
	}
	return false
}

func (d *dictionary) lowerRank(low string) (int, bool) {
	for _, l := range d.lists {
		if v, ok := l.index[low]; ok && v&fLower != 0 {
			return int(l.rank[v>>4]), true
		}
	}
	return noRank, false
}

func accepts(flags uint32, pat int) bool {
	switch pat {
	case patLower:
		return flags&fLower != 0
	case patTitle:
		return flags&(fLower|fTitle) != 0
	case patUpper:
		return flags&fMask != 0
	}
	return false
}

func readData(stem string) (string, error) {
	raw, err := dataFS.ReadFile("data/" + stem + ".txt.gz")
	if err != nil {
		return "", err
	}
	zr, err := gzip.NewReader(bytes.NewReader(raw))
	if err != nil {
		return "", fmt.Errorf("spell: %s: %w", stem, err)
	}
	var sb strings.Builder

	if n := len(raw); n >= 4 {
		if size := binary.LittleEndian.Uint32(raw[n-4:]); size < 64<<20 {
			sb.Grow(int(size))
		}
	}
	if _, err := io.Copy(&sb, zr); err != nil {
		return "", fmt.Errorf("spell: %s: %w", stem, err)
	}
	return sb.String(), nil
}

func eachLine(text string, fn func(line string)) {
	for len(text) > 0 {
		i := strings.IndexByte(text, '\n')
		line := text
		if i >= 0 {
			line, text = text[:i], text[i+1:]
		} else {
			text = ""
		}
		if line != "" {
			fn(line)
		}
	}
}

func letterMask(low string) uint32 {
	var m uint32
	for i := 0; i < len(low); i++ {
		switch b := low[i]; {
		case b >= 'a' && b <= 'z':
			m |= 1 << (b - 'a')
		case b >= utf8.RuneSelf:
			m |= 1 << 26
		default:
			m |= 1 << 27
		}
	}
	return m
}

func buildList(text string, freq []string) *wordList {
	n := strings.Count(text, "\n") + 1
	l := &wordList{
		index:    make(map[string]uint32, n),
		variants: map[string][]string{},
		orig:     make([]string, 0, n),
		low:      make([]string, 0, n),
		mask:     make([]uint32, 0, n),
		rank:     make([]uint16, 0, n),
		nrunes:   make([]uint8, 0, n),
	}
	eachLine(text, func(w string) {
		plain := true
		for i := 0; i < len(w); i++ {
			if b := w[i]; b >= utf8.RuneSelf || (b >= 'A' && b <= 'Z') {
				plain = false
				break
			}
		}
		low, pat, runes := w, patLower, len(w)
		if !plain {
			low, pat, runes = strings.ToLower(w), patternOf(w), utf8.RuneCountInString(w)
		}
		idx := uint32(len(l.orig))
		v := l.index[low] | 1<<pat
		switch pat {
		case patLower:
			v = v&fMask | idx<<4
		case patMixed:
			l.variants[low] = append(l.variants[low], w)
		}
		l.index[low] = v
		l.orig = append(l.orig, w)
		l.low = append(l.low, low)
		l.mask = append(l.mask, letterMask(low))
		l.rank = append(l.rank, noRank)
		l.nrunes = append(l.nrunes, uint8(min(runes, 255)))
	})
	for r, w := range freq {
		if r >= noRank {
			break
		}
		if v, ok := l.index[w]; ok && v&fLower != 0 {
			l.rank[v>>4] = uint16(r)
		}
	}
	return l
}

var (
	cacheMu   sync.Mutex
	listCache = map[string]*lazy[*wordList]{}
	freqCache = map[string]*lazy[[]string]{}
	handles   = map[Language]*handle{}
)

type lazy[T any] struct {
	once sync.Once
	v    T
	err  error
}

func cached[T any](m map[string]*lazy[T], key string, build func() (T, error)) (T, error) {
	cacheMu.Lock()
	e := m[key]
	if e == nil {
		e = &lazy[T]{}
		m[key] = e
	}
	cacheMu.Unlock()
	e.once.Do(func() { e.v, e.err = build() })
	return e.v, e.err
}

func loadDictionary(spec langSpec) (*dictionary, error) {
	freq, err := cached(freqCache, spec.freq, func() ([]string, error) {
		if spec.freq == "" {
			return nil, nil
		}
		text, err := readData(spec.freq)
		if err != nil {
			return nil, err
		}
		return strings.Fields(text), nil
	})
	if err != nil {
		return nil, err
	}
	d := &dictionary{prefixes: make(map[string]struct{}, len(spec.prefixes))}
	for _, p := range spec.prefixes {
		d.prefixes[p] = struct{}{}
	}
	for _, stem := range spec.lists {

		l, err := cached(listCache, stem+"|"+spec.freq, func() (*wordList, error) {
			text, err := readData(stem)
			if err != nil {
				return nil, err
			}
			return buildList(text, freq), nil
		})
		if err != nil {
			return nil, err
		}
		d.lists = append(d.lists, l)
	}
	everyday, _ := cached(listCache, everydayStem+"|"+spec.freq, func() (*wordList, error) {
		return buildList(everydayWords, freq), nil
	})
	d.lists = append(d.lists, everyday)
	return d, nil
}

type handle struct {
	lang Language
	spec langSpec
	once sync.Once
	dict atomic.Pointer[dictionary]
}

func handleFor(lang Language) (*handle, error) {
	cacheMu.Lock()
	defer cacheMu.Unlock()
	spec, ok := registry[lang]
	if !ok {
		if h := handles[lang]; h != nil {
			return h, nil
		}
		return nil, fmt.Errorf("spell: no %s dictionary: %w", LanguageName(lang), ErrNoDictionary)
	}
	h := handles[lang]
	if h == nil {
		h = &handle{lang: lang, spec: spec}
		handles[lang] = h
	}
	return h, nil
}

func (h *handle) get() *dictionary {
	if d := h.dict.Load(); d != nil {
		return d
	}
	h.once.Do(func() {
		d, err := loadDictionary(h.spec)
		if err != nil {
			d = &dictionary{err: err}
		}
		h.dict.Store(d)
	})
	return h.dict.Load()
}
