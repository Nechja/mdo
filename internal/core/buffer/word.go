package buffer

import (
	"unicode"
	"unicode/utf8"
)

type class uint8

const (
	clsSpace class = iota
	clsWord
	clsPunct
	clsHan
	clsHiragana
	clsKatakana
)

func classOf(r rune) class {
	switch {
	case r == '_':
		return clsWord
	case r < utf8.RuneSelf:
		switch {
		case r == ' ' || r == '\t':
			return clsSpace
		case r >= '0' && r <= '9', r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z':
			return clsWord
		}
		return clsPunct
	case unicode.IsSpace(r):
		return clsSpace
	case unicode.Is(unicode.Han, r):
		return clsHan
	case unicode.Is(unicode.Hiragana, r):
		return clsHiragana
	case unicode.Is(unicode.Katakana, r), r == 0x30FC:
		return clsKatakana
	case unicode.IsLetter(r), unicode.IsNumber(r), unicode.IsMark(r):
		return clsWord
	}
	return clsPunct
}

func (c class) wordish() bool { return c != clsSpace && c != clsPunct }

type cluster struct {
	start, end int
	cls        class
}

func clusters(line string) []cluster {
	cs := make([]cluster, 0, len(line))
	EachCluster(line, func(start, end, _ int) bool {
		r, _ := utf8.DecodeRuneInString(line[start:])
		cs = append(cs, cluster{start, end, classOf(r)})
		return true
	})
	return cs
}

func clusterIndex(cs []cluster, col int) int {
	lo, hi := 0, len(cs)
	for lo < hi {
		mid := (lo + hi) / 2
		if cs[mid].start < col {
			lo = mid + 1
		} else {
			hi = mid
		}
	}
	return lo
}

func (b *Buffer) wordLeftPos(p Pos) Pos {
	if p.Col == 0 {
		if p.Line == 0 {
			return p
		}
		p = Pos{p.Line - 1, len(b.lines[p.Line-1])}
	}
	cs := clusters(b.lines[p.Line])
	i := clusterIndex(cs, p.Col)
	for i > 0 && cs[i-1].cls == clsSpace {
		i--
	}
	if i > 0 {
		c := cs[i-1].cls
		for i > 0 && cs[i-1].cls == c {
			i--
		}
	}
	if i == len(cs) {
		return Pos{p.Line, len(b.lines[p.Line])}
	}
	return Pos{p.Line, cs[i].start}
}

func (b *Buffer) wordRightPos(p Pos) Pos {
	if p.Col >= len(b.lines[p.Line]) {
		if p.Line == len(b.lines)-1 {
			return p
		}
		p = Pos{p.Line + 1, 0}
	}
	line := b.lines[p.Line]
	cs := clusters(line)
	i := clusterIndex(cs, p.Col)
	for i < len(cs) && cs[i].cls == clsSpace {
		i++
	}
	if i < len(cs) {
		c := cs[i].cls
		for i < len(cs) && cs[i].cls == c {
			i++
		}
	}
	if i == len(cs) {
		return Pos{p.Line, len(line)}
	}
	return Pos{p.Line, cs[i].start}
}

func (b *Buffer) WordRangeAt(p Pos) Range {
	p = b.Clamp(p)
	cs := clusters(b.lines[p.Line])
	if len(cs) == 0 {
		return Range{p, p}
	}
	i := clusterIndex(cs, p.Col)
	switch {
	case i < len(cs) && cs[i].cls.wordish():
	case i > 0 && cs[i-1].cls.wordish():
		i--
	case i == len(cs):
		i--
	}
	lo, hi := i, i
	for lo > 0 && cs[lo-1].cls == cs[i].cls {
		lo--
	}
	for hi+1 < len(cs) && cs[hi+1].cls == cs[i].cls {
		hi++
	}
	return Range{Pos{p.Line, cs[lo].start}, Pos{p.Line, cs[hi].end}}
}

func (b *Buffer) WordAt(p Pos) string {
	r, ok := b.wordAt(p)
	if !ok {
		return ""
	}
	return b.textRange(r.Start, r.End)
}

func (b *Buffer) wordAt(p Pos) (Range, bool) {
	r := b.WordRangeAt(p)
	if r.Empty() {
		return r, false
	}
	c, _ := utf8.DecodeRuneInString(b.lines[r.Start.Line][r.Start.Col:])
	return r, classOf(c).wordish()
}
