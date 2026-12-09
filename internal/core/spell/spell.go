package spell

import (
	"slices"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
)

type Options struct {
	IgnoreAllCaps bool

	IgnoreDigits bool

	IgnoreSingleLetters bool

	IgnoreIdentifiers bool
}

func DefaultOptions() Options {
	return Options{IgnoreAllCaps: true, IgnoreDigits: true, IgnoreSingleLetters: true, IgnoreIdentifiers: true}
}

func (o Options) pack() uint32 {
	var v uint32
	for i, b := range [...]bool{o.IgnoreAllCaps, o.IgnoreDigits, o.IgnoreSingleLetters, o.IgnoreIdentifiers} {
		if b {
			v |= 1 << i
		}
	}
	return v
}

func unpackOptions(v uint32) Options {
	return Options{v&1 != 0, v&2 != 0, v&4 != 0, v&8 != 0}
}

type Checker struct {
	handle atomic.Pointer[handle]
	opts   atomic.Uint32
	rev    atomic.Uint64

	mu       sync.RWMutex
	user     wordSet
	ignored  wordSet
	known    wordSet
	knownKey string
}

func New(lang Language) (*Checker, error) {
	h, err := handleFor(lang)
	if err != nil {
		return nil, err
	}
	c := &Checker{user: wordSet{}, ignored: wordSet{}, known: wordSet{}}
	c.handle.Store(h)
	c.opts.Store(DefaultOptions().pack())
	go h.get()
	return c, nil
}

func (c *Checker) Language() Language { return c.handle.Load().lang }

func (c *Checker) SetLanguage(lang Language) error {
	h, err := handleFor(lang)
	if err != nil {
		return err
	}
	if c.handle.Swap(h) != h {
		c.rev.Add(1)
	}
	go h.get()
	return nil
}

func (c *Checker) Ready() bool { return c.handle.Load().dict.Load() != nil }

func (c *Checker) Wait() error { return c.handle.Load().get().err }

func (c *Checker) Options() Options { return unpackOptions(c.opts.Load()) }

func (c *Checker) SetOptions(o Options) {
	if c.opts.Swap(o.pack()) != o.pack() {
		c.rev.Add(1)
	}
}

func (c *Checker) Revision() uint64 { return c.rev.Load() }

type wordSet map[string][]string

func (s wordSet) add(word string) bool {
	word = clean(word)
	if word == "" {
		return false
	}
	low := strings.ToLower(word)
	for _, e := range s[low] {
		if e == word {
			return false
		}
	}
	s[low] = append(s[low], word)
	return true
}

func (s wordSet) remove(word string) bool {
	word = clean(word)
	low := strings.ToLower(word)
	es := s[low]
	for i, e := range es {
		if e != word {
			continue
		}
		if len(es) == 1 {
			delete(s, low)
		} else {
			s[low] = append(es[:i:i], es[i+1:]...)
		}
		return true
	}
	return false
}

func (s wordSet) has(low []byte, word string, pat int) bool {
	for _, e := range s[string(low)] {
		if e == word || accepts(1<<patternOf(e), pat) {
			return true
		}
	}
	return false
}

func clean(word string) string {
	return strings.Trim(normalize(strings.TrimSpace(word)), "'")
}

func (c *Checker) AddWord(word string) bool {
	c.mu.Lock()
	ok := c.user.add(word)
	c.mu.Unlock()
	if ok {
		c.rev.Add(1)
	}
	return ok
}

func (c *Checker) RemoveWord(word string) bool {
	c.mu.Lock()
	ok := c.user.remove(word)
	c.mu.Unlock()
	if ok {
		c.rev.Add(1)
	}
	return ok
}

func (c *Checker) Words() []string {
	c.mu.RLock()
	out := make([]string, 0, len(c.user))
	for _, es := range c.user {
		out = append(out, es...)
	}
	c.mu.RUnlock()
	sort.Strings(out)
	return out
}

func (c *Checker) Load(words []string) {
	s := make(wordSet, len(words))
	for _, w := range words {
		s.add(w)
	}
	c.mu.Lock()
	c.user = s
	c.mu.Unlock()
	c.rev.Add(1)
}

func (c *Checker) Ignore(word string) {
	c.mu.Lock()
	ok := c.ignored.add(word)
	c.mu.Unlock()
	if ok {
		c.rev.Add(1)
	}
}

func (c *Checker) ClearIgnored() {
	c.mu.Lock()
	c.ignored = wordSet{}
	c.mu.Unlock()
	c.rev.Add(1)
}

func (c *Checker) SetKnown(words []string) bool {
	sorted := slices.Clone(words)
	sort.Strings(sorted)
	key := strings.Join(sorted, "\n")
	s := make(wordSet, len(words))
	for _, w := range sorted {
		s.add(w)
	}
	c.mu.Lock()
	changed := key != c.knownKey
	if changed {
		c.known, c.knownKey = s, key
	}
	c.mu.Unlock()
	if changed {
		c.rev.Add(1)
	}
	return changed
}

func (c *Checker) userHas(low []byte, word string, pat int) bool {
	c.mu.RLock()
	ok := c.user.has(low, word, pat) || c.ignored.has(low, word, pat) || c.known.has(low, word, pat)
	c.mu.RUnlock()
	return ok
}
