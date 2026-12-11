package fuzzy

import (
	"slices"
	"strings"
	"sync"
	"unicode"
	"unicode/utf8"
)

const (
	scoreMatch    = 16
	scoreGapStart = -3
	scoreGapExt   = -1

	bonusBoundaryWhite = 10
	bonusBoundaryDelim = 9
	bonusBoundary      = 8
	bonusNonWord       = 8
	bonusCamel         = 7
	bonusConsecutive   = 4
	bonusFirstCharMult = 2

	bonusBasename = 16
)

type class uint8

const (
	classWhite class = iota
	classDelim
	classNonWord
	classLower
	classUpper
	classLetter
	classDigit
)

func classOf(r rune) class {
	switch {
	case r >= 'a' && r <= 'z':
		return classLower
	case r >= 'A' && r <= 'Z':
		return classUpper
	case r >= '0' && r <= '9':
		return classDigit
	case r == ' ' || r == '\t':
		return classWhite
	case r == '/':
		return classDelim
	case r < utf8.RuneSelf:
		return classNonWord
	case unicode.IsLower(r):
		return classLower
	case unicode.IsUpper(r):
		return classUpper
	case unicode.IsLetter(r), unicode.IsMark(r):
		return classLetter
	case unicode.IsDigit(r):
		return classDigit
	case unicode.IsSpace(r):
		return classWhite
	}
	return classNonWord
}

func bonusFor(prev, cur class) int16 {
	if cur >= classLower {
		switch prev {
		case classWhite:
			return bonusBoundaryWhite
		case classDelim:
			return bonusBoundaryDelim
		case classNonWord:
			return bonusBoundary
		}
		if prev == classLower && cur == classUpper || prev != classDigit && cur == classDigit {
			return bonusCamel
		}
		return 0
	}
	if cur == classWhite {
		return bonusBoundaryWhite
	}
	return bonusNonWord
}

type term struct {
	runes    []rune
	caseSens bool
	ascii    bool
	hasSlash bool
}

type Pattern struct {
	terms []term
}

func Compile(pattern string) *Pattern {
	p := &Pattern{}
	for _, f := range strings.Fields(foldRunes(pattern)) {
		t := term{ascii: true}
		for _, r := range f {
			if unicode.IsUpper(r) {
				t.caseSens = true
			}
			if r >= utf8.RuneSelf {
				t.ascii = false
			}
			if r == '/' {
				t.hasSlash = true
			}
		}
		t.runes = []rune(f)
		p.terms = append(p.terms, t)
	}
	return p
}

func (p *Pattern) Empty() bool { return len(p.terms) == 0 }

type scratch struct {
	text  []rune
	offs  []int32
	bonus []int16
	h     []int32
	c     []int16
	f     []int32
	pos   []int
}

var scratchPool = sync.Pool{New: func() any { return new(scratch) }}

func (p *Pattern) Score(candidate string) (score int, ok bool) {
	s := scratchPool.Get().(*scratch)
	score, ok = p.score(s, candidate, false)
	scratchPool.Put(s)
	return score, ok
}

func (p *Pattern) Match(candidate string) (score int, positions []int, ok bool) {
	s := scratchPool.Get().(*scratch)
	defer scratchPool.Put(s)
	score, ok = p.score(s, candidate, true)
	if !ok || len(s.pos) == 0 {
		return score, nil, ok
	}
	positions = slices.Clone(s.pos)
	if len(p.terms) > 1 {
		slices.Sort(positions)
		positions = slices.Compact(positions)
	}
	return score, positions, true
}

func (p *Pattern) score(s *scratch, cand string, withPos bool) (int, bool) {
	s.pos = s.pos[:0]
	total := 0
	slash := -1
	if len(p.terms) > 0 {
		slash = strings.LastIndexByte(cand, '/')
	}
	for i := range p.terms {
		t := &p.terms[i]

		if slash >= 0 && slash+1 < len(cand) && !t.hasSlash {
			if sc, ok := matchRange(s, t, cand, slash+1, withPos); ok {
				total += sc + bonusBasename
				continue
			}
		}
		sc, ok := matchRange(s, t, cand, 0, withPos)
		if !ok {
			return 0, false
		}
		total += sc
	}
	return total, true
}

func matchRange(s *scratch, t *term, cand string, lo int, withPos bool) (int, bool) {
	m := len(t.runes)
	if m == 0 {
		return 0, true
	}

	if t.ascii {
		pi, nonASCII := 0, false
		want := byte(t.runes[0])
		for i := lo; i < len(cand); i++ {
			c := cand[i]
			if c >= utf8.RuneSelf {
				nonASCII = true
				break
			}
			if !t.caseSens && c >= 'A' && c <= 'Z' {
				c += 'a' - 'A'
			}
			if c == want {
				pi++
				if pi == m {
					break
				}
				want = byte(t.runes[pi])
			}
		}
		if pi < m && !nonASCII {
			return 0, false
		}
	}

	text, offs, bonus := s.text[:0], s.offs[:0], s.bonus[:0]
	prev := classWhite
	for i := lo; i < len(cand); {
		r, size := rune(cand[i]), 1
		if r >= utf8.RuneSelf {
			r, size = utf8.DecodeRuneInString(cand[i:])
		}
		cl := classOf(r)
		bonus = append(bonus, bonusFor(prev, cl))
		prev = cl
		if r >= utf8.RuneSelf {
			r = FoldRune(r)
		}
		if !t.caseSens {
			if r < utf8.RuneSelf {
				if cl == classUpper {
					r += 'a' - 'A'
				}
			} else {
				r = unicode.ToLower(r)
			}
		}
		text = append(text, r)
		offs = append(offs, int32(i))
		i += size
	}
	s.text, s.offs, s.bonus = text, offs, bonus
	n := len(text)

	first := s.f[:0]
	pi := 0
	for j := 0; j < n && pi < m; j++ {
		if text[j] == t.runes[pi] {
			first = append(first, int32(j))
			pi++
		}
	}
	s.f = first
	if pi < m {
		return 0, false
	}
	f0 := int(first[0])
	last := n - 1
	for text[last] != t.runes[m-1] {
		last--
	}
	w := last - f0 + 1
	if cap(s.h) < m*w {
		s.h = make([]int32, m*w*2)
		s.c = make([]int16, m*w*2)
	}
	h, c := s.h[:m*w], s.c[:m*w]

	var maxScore int32
	maxPos := -1

	p0 := t.runes[0]
	var prevH int32
	inGap := false
	for j := f0; j <= last; j++ {
		col := j - f0
		if text[j] == p0 {
			sc := int32(scoreMatch + bonus[j]*bonusFirstCharMult)
			h[col], c[col] = sc, 1
			inGap = false
			prevH = sc
			if m == 1 && sc > maxScore {
				maxScore, maxPos = sc, j
			}
			continue
		}
		var v int32
		if inGap {
			v = prevH + scoreGapExt
		} else {
			v = prevH + scoreGapStart
		}
		if v < 0 {
			v = 0
		}
		h[col], c[col] = v, 0
		inGap = true
		prevH = v
	}

	for i := 1; i < m; i++ {
		row, up := i*w, (i-1)*w
		pc := t.runes[i]
		inGap = false
		var left int32
		for j := int(first[i]); j <= last; j++ {
			col := j - f0
			var s1, s2 int32
			var cons int16
			if inGap {
				s2 = left + scoreGapExt
			} else {
				s2 = left + scoreGapStart
			}
			if text[j] == pc {
				s1 = h[up+col-1] + scoreMatch
				b := bonus[j]
				cons = c[up+col-1] + 1
				if cons > 1 {

					fb := bonus[j-int(cons)+1]
					if b >= bonusBoundary && b > fb {
						cons = 1
					} else {
						b = max(b, bonusConsecutive, fb)
					}
				}
				if s1+int32(b) < s2 {
					s1 += int32(bonus[j])
					cons = 0
				} else {
					s1 += int32(b)
				}
			}
			c[row+col] = cons
			inGap = s1 < s2
			sc := max(s1, s2, 0)
			if i == m-1 && sc > maxScore {
				maxScore, maxPos = sc, j
			}
			h[row+col] = sc
			left = sc
		}
	}
	if maxPos < 0 {
		return 0, false
	}
	if !withPos {
		return int(maxScore), true
	}

	base := len(s.pos)
	for range m {
		s.pos = append(s.pos, 0)
	}
	out := s.pos[base:]
	i, j := m-1, maxPos
	preferMatch := true
	for j >= f0 {
		row, col := i*w, j-f0
		fi := int(first[i])
		sc := h[row+col]
		var s1, s2 int32
		if i > 0 && j >= fi {
			s1 = h[row-w+col-1]
		}
		if j > fi {
			s2 = h[row+col-1]
		}
		ci := i
		if sc > s1 && (sc > s2 || sc == s2 && preferMatch) {
			out[i] = int(offs[j])
			if i == 0 {
				break
			}
			i--
		}
		preferMatch = c[row+col] > 1 ||
			(ci+1 < m && j+1 <= last && j+1 >= int(first[ci+1]) && c[row+w+col+1] > 0)
		j--
	}
	return int(maxScore), true
}

func Match(pattern, candidate string) (score int, positions []int, ok bool) {
	return Compile(pattern).Match(candidate)
}
