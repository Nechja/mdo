package markdown

import (
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"
)

type node struct {
	start, end  int
	kind        Kind
	flags       Flags
	ch          byte
	open, close bool
	orig        int32
	scope       int32
}

type piece struct {
	start, end int
	kind       Kind
	flags      Flags
}

type event struct {
	pos   int
	flag  Flags
	delta int32
}

type delim struct {
	node       int32
	prev, next int32
}

type scope struct {
	closeAt, tailEnd int
	prevLimit        int
	prevScope        int32
	prevFlags        Flags
	tail             [4]piece
	ntail            int
}

var inlineSpecial = func() (t [256]bool) {
	for _, c := range "\\`*_~=![<&$#hw" {
		t[c] = true
	}
	return
}()

func (p *parser) begin(i int) {
	if i > p.ts {
		p.nodes = append(p.nodes, node{start: p.ts, end: i, kind: KindText, flags: p.curFlags, scope: p.curScope})
	}
}

func (p *parser) node(start, end int, k Kind) {
	if start < end {
		p.nodes = append(p.nodes, node{start: start, end: end, kind: k, flags: p.curFlags, scope: p.curScope})
	}
}

func (p *parser) inline(start, end int, base Flags, top bool) {
	if start >= end || p.blocksOnly && (!top || !strings.Contains(p.line[start:end], "<!--")) {
		return
	}
	line := p.line
	p.nodes, p.marks, p.events, p.scopes = p.nodes[:0], p.marks[:0], p.events[:0], p.scopes[:0]
	p.ts, p.curFlags, p.curScope = start, base, 0
	limit := end
	var scopeSeq int32
	i := start
	for i < end {
		if i == limit && len(p.scopes) > 0 {
			p.begin(i)
			sc := p.scopes[len(p.scopes)-1]
			p.scopes = p.scopes[:len(p.scopes)-1]
			limit, p.curScope, p.curFlags = sc.prevLimit, sc.prevScope, sc.prevFlags
			for k := 0; k < sc.ntail; k++ {
				p.node(sc.tail[k].start, sc.tail[k].end, sc.tail[k].kind)
			}
			i = sc.tailEnd
			p.ts = i
			continue
		}
		c := line[i]
		if !inlineSpecial[c] {
			i++
			continue
		}
		switch c {
		case '\\':
			if i+1 < limit && isASCIIPunct(line[i+1]) {
				p.begin(i)
				p.node(i, i+2, KindEscape)
				i += 2
				p.ts = i
				continue
			}
			if top && i == len(line)-1 && len(p.scopes) == 0 {
				p.begin(i)
				p.node(i, i+1, KindHardBreak)
				p.ts = i + 1
			}
		case '`':
			j := i
			for j < limit && line[j] == '`' {
				j++
			}
			run := j - i
			if cl := findTicks(line, j, limit, run, &p.budget); cl >= 0 {
				p.begin(i)
				p.node(i, j, KindCodeMarker)
				p.node(j, cl, KindCode)
				p.node(cl, cl+run, KindCodeMarker)
				i = cl + run
				p.ts = i
			} else {
				i = j
			}
			continue
		case '*', '_', '~', '=':
			j := i
			for j < limit && line[j] == c {
				j++
			}
			if (c == '~' || c == '=') && j-i != 2 {
				i = j
				continue
			}
			if open, cl := flank(line, start, end, i, j, c); open || cl {
				p.begin(i)
				p.nodes = append(p.nodes, node{start: i, end: j, flags: p.curFlags, ch: c, open: open, close: cl, orig: int32(j - i), scope: p.curScope})
				p.ts = j
			}
			i = j
			continue
		case '!':
			if i+1 < limit && line[i+1] == '[' {
				if i+2 < limit && line[i+2] == '[' {
					if e := p.wikilink(i, i+1, limit); e > 0 {
						i = e
						p.ts = i
						continue
					}
				}
				if closeAt, sc, ok := p.matchLink(i+1, limit); ok {
					p.begin(i)
					p.node(i, i+2, KindLinkMarker)
					p.node(i+2, closeAt, KindImageAlt)
					for k := 0; k < sc.ntail; k++ {
						p.node(sc.tail[k].start, sc.tail[k].end, sc.tail[k].kind)
					}
					i = sc.tailEnd
					p.ts = i
					continue
				}
			}
		case '[':
			if i+1 < limit && line[i+1] == '[' {
				if e := p.wikilink(i, i, limit); e > 0 {
					i = e
					p.ts = i
					continue
				}
			}
			if i+1 < limit && line[i+1] == '^' {
				j := i + 2
				for j < limit && line[j] != ']' && line[j] != '[' && !isBlank(line[j]) {
					j++
				}
				if j > i+2 && j < limit && line[j] == ']' {
					p.begin(i)
					p.node(i, j+1, KindFootnote)
					i = j + 1
					p.ts = i
					continue
				}
			}
			if closeAt, sc, ok := p.matchLink(i, limit); ok {
				p.begin(i)
				p.node(i, i+1, KindLinkMarker)
				sc.prevLimit, sc.prevScope, sc.prevFlags = limit, p.curScope, p.curFlags
				p.scopes = append(p.scopes, sc)
				limit = closeAt
				scopeSeq++
				p.curScope = scopeSeq
				p.curFlags |= FlagLink
				i++
				p.ts = i
				continue
			}
		case '<':
			if strings.HasPrefix(line[i:limit], "<!--") {
				if k := strings.Index(line[i+4:limit], "-->"); k >= 0 {
					p.begin(i)
					p.node(i, i+k+7, KindHTMLComment)
					i += k + 7
					p.ts = i
					continue
				}
				if top && len(p.scopes) == 0 {
					p.begin(i)
					p.node(i, end, KindHTMLComment)
					p.commentOpen = true
					i = end
					p.ts = i
					continue
				}
			} else if e := autolinkEnd(line, i, limit); e > 0 {
				p.begin(i)
				p.node(i, i+1, KindLinkMarker)
				p.node(i+1, e-1, KindAutolink)
				p.node(e-1, e, KindLinkMarker)
				i = e
				p.ts = i
				continue
			} else if e := htmlTagEnd(line, i, limit, &p.budget); e > 0 {
				p.begin(i)
				p.node(i, e, KindHTMLTag)
				i = e
				p.ts = i
				continue
			}
		case '&':
			if e := entityEnd(line, i, limit); e > 0 {
				p.begin(i)
				p.node(i, e, KindEntity)
				i = e
				p.ts = i
				continue
			}
		case '$':
			if e := p.math(i, limit); e > 0 {
				i = e
				p.ts = i
				continue
			}
		case '#':
			if i == start || isTagBoundary(line[i-1]) {
				if e := tagEnd(line, i, limit); e > 0 {
					p.begin(i)
					p.node(i, e, KindTag)
					i = e
					p.ts = i
					continue
				}
			}
		case 'h', 'w':
			if i == start || !isAlnum(line[i-1]) {
				if e := bareURLEnd(line, i, limit); e > 0 {
					p.begin(i)
					p.node(i, e, KindAutolink)
					i = e
					p.ts = i
					continue
				}
			}
		}
		i++
	}
	p.begin(end)
	p.resolve()
	p.emit(start, end, base)
}

func isSpaceRune(r rune) bool {
	if r < utf8.RuneSelf {
		return r == ' ' || r == '\t' || r == '\n' || r == '\r' || r == '\f' || r == '\v'
	}
	return unicode.IsSpace(r)
}

func isPunctRune(r rune) bool {
	if r < utf8.RuneSelf {
		return isASCIIPunct(byte(r))
	}
	return unicode.IsPunct(r) || unicode.IsSymbol(r)
}

func flank(line string, start, end, i, j int, c byte) (open, close bool) {
	before, after := ' ', ' '
	if i > start {
		before, _ = utf8.DecodeLastRuneInString(line[start:i])
	}
	if j < end {
		after, _ = utf8.DecodeRuneInString(line[j:end])
	}
	wsB, wsA := isSpaceRune(before), isSpaceRune(after)
	pB, pA := isPunctRune(before), isPunctRune(after)
	left := !wsA && (!pA || wsB || pB)
	right := !wsB && (!pB || wsA || pA)
	if c == '_' || c == '=' {
		return left && (!right || pB), right && (!left || pA)
	}
	return left, right
}

func (p *parser) wikilink(markStart, open, limit int) int {
	line := p.line
	k := open + 2
	for ; k < limit; k++ {
		if line[k] == '[' {
			return 0
		}
		if line[k] == ']' {
			break
		}
	}
	if k+1 >= limit || line[k+1] != ']' || len(strings.TrimSpace(line[open+2:k])) == 0 {
		return 0
	}
	p.begin(markStart)
	p.node(markStart, open+2, KindWikiMarker)
	body := line[open+2 : k]
	sep, sepEnd := k, k
	if b := strings.IndexByte(body, '|'); b >= 0 {
		sepEnd = open + 2 + b + 1
		sep = sepEnd - 1

		if sep > open+2 && line[sep-1] == '\\' {
			sep--
		}
	}
	target := sep
	if h := strings.IndexByte(line[open+2:sep], '#'); h >= 0 {
		target = open + 2 + h
	}
	p.node(open+2, target, KindWikiTarget)
	p.node(target, sep, KindWikiHeading)
	p.node(sep, sepEnd, KindWikiMarker)
	p.node(sepEnd, k, KindWikiAlias)
	p.node(k, k+2, KindWikiMarker)
	return k + 2
}

func (p *parser) matchLink(open, limit int) (int, scope, bool) {
	var sc scope
	if p.budget <= 0 {
		return 0, sc, false
	}
	closeAt, ok := p.scanLinkBracketEnd(open, limit)
	if !ok || closeAt+1 >= limit {
		return 0, sc, false
	}
	switch p.line[closeAt+1] {
	case '(':
		sc, ok = p.matchInlineLink(closeAt, limit)
	case '[':
		sc, ok = p.matchRefLink(closeAt, limit)
	default:
		return 0, sc, false
	}
	if !ok {
		return 0, sc, false
	}
	sc.closeAt = closeAt
	return closeAt, sc, true
}

func (p *parser) scanLinkBracketEnd(open, limit int) (int, bool) {
	line := p.line
	j, depth := open+1, 1
	for j < limit {
		switch line[j] {
		case '\\':
			j += 2
			continue
		case '`':
			t := j
			for t < limit && line[t] == '`' {
				t++
			}
			if cl := findTicks(line, t, limit, t-j, &p.budget); cl >= 0 {
				j = cl + (t - j)
			} else {
				j = t
			}
			continue
		case '[':
			depth++
		case ']':
			depth--
			if depth == 0 {
				p.budget -= j - open
				return j, true
			}
		}
		j++
	}
	p.budget -= j - open
	return 0, false
}

func (p *parser) skipLineBlanks(i, limit int) int {
	for i < limit && isBlank(p.line[i]) {
		i++
	}
	return i
}

func (p *parser) matchInlineLink(closeAt, limit int) (scope, bool) {
	var sc scope
	k := closeAt + 1
	u := p.skipLineBlanks(k+1, limit)
	ue, ok := p.scanInlineDest(u, limit)
	if !ok {
		return sc, false
	}
	t := p.skipLineBlanks(ue, limit)
	te, ok := p.scanInlineTitle(ue, t, limit)
	if !ok {
		return sc, false
	}
	e := p.skipLineBlanks(te, limit)
	if e >= limit || p.line[e] != ')' {
		return sc, false
	}
	sc.tail = [4]piece{
		{closeAt, k + 1, KindLinkMarker, 0},
		{u, ue, KindLinkURL, 0},
		{t, te, KindLinkTitle, 0},
		{e, e + 1, KindLinkMarker, 0},
	}
	sc.ntail = 4
	sc.tailEnd = e + 1
	return sc, true
}

func (p *parser) scanInlineDest(u, limit int) (int, bool) {
	line := p.line
	if u < limit && line[u] == '<' {
		g := strings.IndexAny(line[u+1:limit], "<>")
		if g < 0 || line[u+1+g] != '>' {
			return 0, false
		}
		return u + g + 2, true
	}
	ue, parens := u, 0
	for ue < limit {
		ch := line[ue]
		if ch == '\\' {
			ue += 2
			continue
		}
		if isBlank(ch) {
			break
		}
		if ch == '(' {
			parens++
		} else if ch == ')' {
			if parens == 0 {
				break
			}
			parens--
		}
		ue++
	}
	if ue > limit {
		ue = limit
	}
	p.budget -= ue - u
	return ue, true
}

func (p *parser) scanInlineTitle(ue, t, limit int) (int, bool) {
	line := p.line
	if t <= ue || t >= limit || (line[t] != '"' && line[t] != '\'' && line[t] != '(') {
		return t, true
	}
	closer := line[t]
	if closer == '(' {
		closer = ')'
	}
	e := t + 1
	for e < limit && line[e] != closer {
		if line[e] == '\\' {
			e++
		}
		e++
	}
	p.budget -= e - t
	if e >= limit {
		return 0, false
	}
	return e + 1, true
}

func (p *parser) matchRefLink(closeAt, limit int) (scope, bool) {
	var sc scope
	line := p.line
	k := closeAt + 1
	r := k + 1
	for r < limit && line[r] != ']' && line[r] != '[' {
		if line[r] == '\\' {
			r++
		}
		r++
	}
	if r >= limit || line[r] != ']' {
		return sc, false
	}
	sc.tail = [4]piece{
		{closeAt, k + 1, KindLinkMarker, 0},
		{k + 1, r, KindLinkRef, 0},
		{r, r + 1, KindLinkMarker, 0},
	}
	sc.ntail = 3
	sc.tailEnd = r + 1
	return sc, true
}

func autolinkEnd(line string, i, limit int) int {
	g := strings.IndexAny(line[i+1:limit], " \t<>")
	if g < 0 || line[i+1+g] != '>' {
		return 0
	}
	body := line[i+1 : i+1+g]
	if c := strings.IndexByte(body, ':'); c >= 2 && c <= 32 && isAlpha(body[0]) {
		ok := true
		for k := 1; k < c; k++ {
			if b := body[k]; !isAlnum(b) && b != '+' && b != '.' && b != '-' {
				ok = false
				break
			}
		}
		if ok {
			return i + g + 2
		}
	}
	if at := strings.IndexByte(body, '@'); at > 0 && at < len(body)-1 && strings.IndexByte(body, ':') < 0 {
		return i + g + 2
	}
	return 0
}

func (p *parser) math(i, limit int) int {
	line := p.line
	if i+1 >= limit {
		return 0
	}
	if line[i+1] == '$' {
		k := strings.Index(line[i+2:limit], "$$")
		if k <= 0 {
			return 0
		}
		p.begin(i)
		p.node(i, i+2, KindMathMarker)
		p.node(i+2, i+2+k, KindMath)
		p.node(i+2+k, i+4+k, KindMathMarker)
		return i + 4 + k
	}
	if isBlank(line[i+1]) || p.budget <= 0 {
		return 0
	}
	k := i + 1
	for k < limit {
		ch := line[k]
		if ch == '\\' {
			k += 2
			continue
		}
		if ch == '$' && !isBlank(line[k-1]) && (k+1 >= limit || !isDigit(line[k+1])) {
			p.budget -= k - i
			p.begin(i)
			p.node(i, i+1, KindMathMarker)
			p.node(i+1, k, KindMath)
			p.node(k, k+1, KindMathMarker)
			return k + 1
		}
		k++
	}
	p.budget -= limit - i
	return 0
}

func isTagBoundary(c byte) bool {
	switch c {
	case ' ', '\t', '(', '[', '{', '"', '\'', ',', ';':
		return true
	}
	return false
}

func tagEnd(line string, i, limit int) int {
	j := i + 1
	letter := false
	for j < limit {
		c := line[j]
		if c < utf8.RuneSelf {
			if isAlpha(c) {
				letter = true
			} else if !isDigit(c) && c != '_' && c != '-' && c != '/' {
				break
			}
			j++
			continue
		}
		r, sz := utf8.DecodeRuneInString(line[j:limit])
		if r == utf8.RuneError && sz <= 1 || unicode.IsSpace(r) || unicode.IsPunct(r) {
			break
		}
		letter = true
		j += sz
	}
	if !letter {
		return 0
	}
	return j
}

func bareURLEnd(line string, i, limit int) int {
	s := line[i:limit]
	var pl int
	switch {
	case strings.HasPrefix(s, "https://"):
		pl = 8
	case strings.HasPrefix(s, "http://"):
		pl = 7
	case strings.HasPrefix(s, "www."):
		pl = 4
	default:
		return 0
	}
	if pl >= len(s) || !isAlnum(s[pl]) && s[pl] < utf8.RuneSelf {
		return 0
	}
	j := pl
	opens, closes := 0, 0
	for j < len(s) {
		c := s[j]
		if c <= ' ' || c == '<' || c == '`' || c == 0x7f {
			break
		}
		if c == '(' {
			opens++
		} else if c == ')' {
			closes++
		}
		j++
	}
	for j > pl {
		c := s[j-1]
		if c == ')' && closes > opens {
			closes--
			j--
			continue
		}
		if strings.IndexByte("?!.,:;*_~'\"", c) < 0 {
			break
		}
		j--
	}
	if j <= pl {
		return 0
	}
	return i + j
}

func emphasisFlag(ch byte, use int) Flags {
	switch ch {
	case '~':
		return FlagStrike
	case '=':
		return FlagHighlight
	}
	if use == 2 {
		return FlagBold
	}
	return FlagItalic
}

func (p *parser) resolve() {
	ds := p.delims[:0]
	for k := range p.nodes {
		if p.nodes[k].ch != 0 {
			idx := int32(len(ds))
			ds = append(ds, delim{node: int32(k), prev: idx - 1, next: idx + 1})
		}
	}
	p.delims = ds
	if len(ds) < 2 {
		return
	}
	ds[len(ds)-1].next = -1
	unlink := func(d int32) {
		if ds[d].prev >= 0 {
			ds[ds[d].prev].next = ds[d].next
		}
		if ds[d].next >= 0 {
			ds[ds[d].next].prev = ds[d].prev
		}
	}

	var bottom [4][2][3]int32
	for a := range bottom {
		for b := range bottom[a] {
			for c := range bottom[a][b] {
				bottom[a][b][c] = -1
			}
		}
	}
	steps := 64*len(ds) + 256
	c := int32(0)
	for c >= 0 && steps > 0 {
		nc := &p.nodes[ds[c].node]
		if !nc.close {
			c = ds[c].next
			continue
		}
		var bot *int32
		if nc.scope == 0 {
			oi := 0
			if nc.open {
				oi = 1
			}
			bot = &bottom[strings.IndexByte("*_~=", nc.ch)][oi][nc.orig%3]
		}
		o := ds[c].prev
		found := false
		for o >= 0 && (bot == nil || o > *bot) {
			steps--
			no := &p.nodes[ds[o].node]
			if no.scope < nc.scope {
				break
			}
			if no.ch == nc.ch && no.open && no.scope == nc.scope {
				odd := (nc.open || no.close) && (no.orig+nc.orig)%3 == 0 && (no.orig%3 != 0 || nc.orig%3 != 0)
				if !odd {
					found = true
					break
				}
			}
			o = ds[o].prev
		}
		if !found {
			if bot != nil {
				*bot = ds[c].prev
			}
			next := ds[c].next
			if !nc.open {
				unlink(c)
			}
			c = next
			continue
		}
		no := &p.nodes[ds[o].node]
		use := 1
		if nc.ch == '~' || nc.ch == '=' || no.end-no.start >= 2 && nc.end-nc.start >= 2 {
			use = 2
		}
		flag := emphasisFlag(nc.ch, use)
		no.end -= use
		p.marks = append(p.marks,
			piece{no.end, no.end + use, KindEmphasisMarker, no.flags},
			piece{nc.start, nc.start + use, KindEmphasisMarker, nc.flags})
		nc.start += use
		p.events = append(p.events, event{no.end, flag, 1}, event{nc.start, flag, -1})
		ds[o].next = c
		ds[c].prev = o
		if no.end == no.start {
			unlink(o)
		}
		if nc.end == nc.start {
			next := ds[c].next
			unlink(c)
			c = next
		}
	}
}

func (p *parser) emit(start, end int, base Flags) {
	if len(p.marks) > 1 {
		slices.SortFunc(p.marks, func(a, b piece) int { return a.start - b.start })
	}
	if len(p.events) > 1 {
		slices.SortFunc(p.events, func(a, b event) int { return a.pos - b.pos })
	}
	var cnt [4]int32
	var active Flags
	ei := 0
	apply := func(upto int) {
		for ei < len(p.events) && p.events[ei].pos <= upto {
			ev := p.events[ei]
			idx := 0
			for f := ev.flag; f > 1; f >>= 1 {
				idx++
			}
			cnt[idx] += ev.delta
			if cnt[idx] > 0 {
				active |= ev.flag
			} else {
				active &^= ev.flag
			}
			ei++
		}
	}
	pos := start
	put := func(s, e int, k Kind, f Flags) {
		if s >= e {
			return
		}
		if s > pos {
			apply(pos)
			p.add(pos, s, KindText, base|active)
		}
		apply(s)
		p.add(s, e, k, f|active)
		pos = e
	}
	mi := 0
	for k := range p.nodes {
		nd := &p.nodes[k]
		for mi < len(p.marks) && p.marks[mi].start < nd.start {
			m := p.marks[mi]
			put(m.start, m.end, m.kind, m.flags)
			mi++
		}
		put(nd.start, nd.end, nd.kind, nd.flags)
	}
	for ; mi < len(p.marks); mi++ {
		m := p.marks[mi]
		put(m.start, m.end, m.kind, m.flags)
	}
	if pos < end {
		apply(pos)
		p.add(pos, end, KindText, base|active)
	}
}
