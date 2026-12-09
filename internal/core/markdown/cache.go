package markdown

import (
	"slices"

	"mdoffice/internal/core/fence"
)

const (
	maxFenceLines = 1500
)

type Cache struct {
	src   Source
	out   []State
	spans [][]Span
	info  []Info

	clean    int
	staleEnd int

	tokenized int
	lines     []string
	offs      []int

	blk blockLexer

	memoStart, memoNext int
	memoState           State
	big                 bool

	code *codeFile

	fences        []fence.Block
	fencesVersion uint64
	fencesKnown   bool
}

func NewCache(src Source) *Cache { return &Cache{src: src, memoNext: -1} }

func (c *Cache) SetLanguage(lang string) {
	if lang == c.Language() {
		return
	}
	c.code = nil
	if lang != LanguageMarkdown {
		c.code = newCodeFile(lang)
	}
	c.Reset(nil)
}

func (c *Cache) Language() string {
	if c.code == nil {
		return LanguageMarkdown
	}
	return c.code.lang
}

func (c *Cache) IsMarkdown() bool { return c.code == nil }

func (c *Cache) Reset(src Source) {
	if src != nil {
		c.src = src
	}
	if c.code != nil {
		c.code.reset()
	}
	c.out, c.spans, c.info = c.out[:0], c.spans[:0], c.info[:0]
	c.clean, c.staleEnd, c.memoNext = 0, 0, -1
	c.fencesKnown = false
}

func (c *Cache) Invalidate(firstLine, oldLastLine, newLastLine int) {
	if c.code != nil {
		c.code.invalidate(firstLine, oldLastLine, newLastLine)
		return
	}
	first := max(firstLine, 0)
	oldLast := max(oldLastLine, first-1)
	newLast := max(newLastLine, first-1)
	known := len(c.out)
	c.memoNext = -1
	pending := c.clean < known
	if !pending {
		c.staleEnd = 0
	}
	wasClean := c.clean
	defer func() { c.lowerToFenceStart(c.clean < wasClean) }()
	if first >= known {

		c.clean = min(c.clean, max(first-1, 0))
		if first == known {

			c.staleEnd = max(c.staleEnd, first)
		}
		return
	}

	prevStale := max(c.staleEnd, c.clean+1)
	var ns int
	if oldLast >= known {
		c.truncate(first)

		ns = first
		if pending && prevStale > first {
			ns = first + 1
		}
	} else {

		var carry State
		if oldLast >= 0 {
			carry = c.out[oldLast]
		}
		count := newLast - first + 1
		c.out = slices.Replace(c.out, first, oldLast+1, make([]State, count)...)
		c.spans = slices.Replace(c.spans, first, oldLast+1, make([][]Span, count)...)
		c.info = slices.Replace(c.info, first, oldLast+1, make([]Info, count)...)
		if count > 0 {
			c.out[newLast] = carry
			ns = newLast + 1
		} else {
			ns = first + 1
		}
		if pending {
			se := prevStale
			if se > oldLast+1 {
				se += newLast - oldLast
			} else if se > first {
				se = ns
			}
			ns = max(ns, se)
		}
	}
	c.staleEnd = ns
	c.clean = min(c.clean, max(first-1, 0), len(c.out))
}

func (c *Cache) lowerToFenceStart(intact bool) {
	j := c.clean
	if j == 0 || j > len(c.out) || c.out[j-1].mode != ModeFence {
		return
	}

	if intact && j < len(c.info) && c.info[j].Block == BlockFence {
		return
	}
	for j > 0 && c.before(j-1).mode == ModeFence {
		j--

		if c.clean-j > maxFenceLines {
			return
		}
	}
	c.clean = j
}

func (c *Cache) truncate(n int) {
	c.out, c.spans, c.info = c.out[:n], c.spans[:n], c.info[:n]
	c.clean = min(c.clean, n)
}

func (c *Cache) before(i int) State {
	if i == 0 {
		return State{}
	}
	return c.out[i-1]
}

func (c *Cache) store(i int, spans []Span, out State, info Info) {
	c.tokenized++
	if i == len(c.out) {
		c.out = append(c.out, out)
		c.spans = append(c.spans, spans)
		c.info = append(c.info, info)
		c.clean = i + 1
		return
	}

	converged := i >= c.staleEnd-1 && c.out[i] == out && out.mode != ModeFence
	c.out[i], c.spans[i], c.info[i] = out, spans, info
	c.clean = i + 1
	if converged {
		c.clean = len(c.out)
	}
}

func (c *Cache) Prepare(last int) {
	if c.code != nil {
		c.code.prepare(c.src, last)
		return
	}
	n := c.src.Len()
	if len(c.out) > n {
		c.truncate(n)
	}
	last = min(last, n-1)
	for c.clean <= last {
		i := c.clean
		in := c.before(i)
		if in.mode == ModeFence && c.fenceRun(i, in, n) {
			continue
		}
		next := ""
		if i+1 < n {
			next = c.src.Line(i + 1)
		}
		spans, out, info := TokenizeLine(c.src.Line(i), next, in)
		c.store(i, spans, out, info)
	}
}

func (c *Cache) fenceRun(i int, in State, n int) bool {
	s := i
	if c.memoNext == i && c.memoState == in {
		s = c.memoStart
	} else {
		for s > 0 && c.before(s-1).mode == ModeFence {
			s--
		}
		c.big = false
	}

	c.memoStart, c.memoNext, c.memoState = s, i+1, in
	if c.big {
		return false
	}
	lines, offs := c.lines[:0], c.offs[:0]
	e := s
	for ; e < n; e++ {
		if e-s >= maxFenceLines {
			c.big = true
			clear(lines)
			return false
		}
		line := c.src.Line(e)
		off, class := fenceSplit(line, in)
		if class != fenceContent {
			break
		}
		lines = append(lines, line[off:])
		offs = append(offs, off)
	}
	c.lines, c.offs = lines, offs
	if e <= i {
		return false
	}
	code := c.blk.lex(in.lang, lines)
	info := Info{Block: BlockCode, Quote: in.quote}
	for j := i; j < e; j++ {
		off := offs[j-s]
		row := code[j-s]
		if off == 0 {

			c.store(j, row, in, info)
			continue
		}
		spans := make([]Span, 0, len(row)+int(in.quote))
		if in.quote > 0 {
			pos := 0
			line := c.src.Line(j)
			for d := 0; d < int(in.quote); d++ {
				m, nx, _ := quoteStep(line, pos)
				spans = append(spans, Span{m, m + 1, KindQuoteMarker, FlagQuote})
				pos = nx
			}
		}
		for _, sp := range row {
			spans = append(spans, Span{sp.Start + off, sp.End + off, sp.Kind, 0})
		}
		if len(spans) == 0 {
			spans = nil
		}
		c.store(j, spans, in, info)
	}
	clear(c.lines)
	return true
}

func (c *Cache) valid(i int) bool {
	if i < 0 || i >= c.src.Len() {
		return false
	}
	if c.code != nil {
		if i >= c.code.clean {
			c.code.prepare(c.src, i)
		}
		return i < c.code.clean
	}
	if i >= c.clean {
		c.Prepare(i)
	}
	return i < c.clean
}

func (c *Cache) Line(i int) []Span {
	if !c.valid(i) {
		return nil
	}
	if c.code != nil {
		return c.code.line(c.src, i)
	}
	return c.spans[i]
}

func (c *Cache) Info(i int) Info {
	if !c.valid(i) {
		return Info{}
	}
	if c.code != nil {
		return c.code.info()
	}
	return c.info[i]
}

func (c *Cache) HeadingLevel(i int) int {
	if in := c.Info(i); in.Block == BlockHeading {
		return int(in.Level)
	}
	return 0
}

func (c *Cache) EndState(i int) State {
	if !c.valid(i) {
		return State{}
	}
	if c.code != nil {
		return c.code.state()
	}
	return c.out[i]
}

func (c *Cache) StartState(i int) State {
	if i <= 0 {
		return State{}
	}
	return c.EndState(i - 1)
}
