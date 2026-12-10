package markdown

import (
	"strings"
	"sync"

	"mdoffice/internal/core/fence"
)

type parser struct {
	line   string
	spans  []Span
	nodes  []node
	marks  []piece
	events []event
	delims []delim
	scopes []scope

	budget int

	commentOpen bool
	blocksOnly  bool

	ts       int
	curFlags Flags
	curScope int32
}

var parserPool = sync.Pool{New: func() any { return new(parser) }}

func Tokenize(line string, in State) ([]Span, State) {
	spans, out, _ := TokenizeLine(line, "", in)
	return spans, out
}

func TokenizeLine(line, next string, in State) ([]Span, State, Info) {
	p := parserPool.Get().(*parser)
	p.line = line
	p.spans = p.spans[:0]
	p.budget = 8*len(line) + 1024
	p.commentOpen = false
	out, info := p.run(next, in)
	var res []Span
	if len(p.spans) > 0 {
		res = make([]Span, len(p.spans))
		copy(res, p.spans)
	}
	p.line = ""
	parserPool.Put(p)
	return res, out, info
}

func blockState(line, next string, in State) State {
	out, _ := blockInfo(line, next, in)
	return out
}

func blockInfo(line, next string, in State) (State, Info) {
	p := parserPool.Get().(*parser)
	p.line = line
	p.spans = p.spans[:0]
	p.budget = 8*len(line) + 1024
	p.commentOpen = false
	p.blocksOnly = true
	out, info := p.run(next, in)
	p.blocksOnly = false
	p.line = ""
	parserPool.Put(p)
	return out, info
}

func (p *parser) add(start, end int, k Kind, f Flags) {
	if start >= end {
		return
	}
	if k == KindText {
		if f == 0 {
			return
		}
		if n := len(p.spans); n > 0 {
			last := &p.spans[n-1]
			if last.Kind == KindText && last.Flags == f && last.End == start {
				last.End = end
				return
			}
		}
	}
	p.spans = append(p.spans, Span{start, end, k, f})
}

func (p *parser) addTrim(start, end int, k Kind) {
	for start < end && isBlank(p.line[start]) {
		start++
	}
	for end > start && isBlank(p.line[end-1]) {
		end--
	}
	p.add(start, end, k, 0)
}

func isBlank(c byte) bool { return c == ' ' || c == '\t' }

func skipBlanks(s string, i int) int {
	for i < len(s) && isBlank(s[i]) {
		i++
	}
	return i
}

func trimBlankRight(s string) string {
	e := len(s)
	for e > 0 && isBlank(s[e-1]) {
		e--
	}
	return s[:e]
}

func isDigit(c byte) bool { return c >= '0' && c <= '9' }
func isAlpha(c byte) bool { return c|0x20 >= 'a' && c|0x20 <= 'z' }
func isAlnum(c byte) bool { return isDigit(c) || isAlpha(c) }

func isASCIIPunct(c byte) bool {
	return c >= '!' && c <= '/' || c >= ':' && c <= '@' || c >= '[' && c <= '`' || c >= '{' && c <= '~'
}

func quoteStep(line string, pos int) (mark, next int, ok bool) { return fence.QuoteStep(line, pos) }

func (p *parser) quoteMarks(depth int) int {
	pos := 0
	for d := 0; d < depth; d++ {
		m, nx, ok := quoteStep(p.line, pos)
		if !ok {
			break
		}
		p.add(m, m+1, KindQuoteMarker, FlagQuote)
		pos = nx
	}
	return pos
}

func stripQuote(line string, depth int) string {
	pos := 0
	for d := 0; d < depth; d++ {
		_, nx, ok := quoteStep(line, pos)
		if !ok {
			return ""
		}
		pos = nx
	}
	return line[pos:]
}

const (
	fenceContent = fence.Content
	fenceClose   = fence.Close
	fenceBroken  = fence.Broken
)

func openFence(st State) fence.Fence {
	return fence.Fence{
		Quote: int(st.quote), Indent: int(st.fenceIndent), Base: int(st.fenceBase),
		Marker: st.fenceChar, Length: int(st.fenceLen),
	}
}

func (s State) Fence() (fence.Fence, bool) {
	if s.mode != ModeFence {
		return fence.Fence{}, false
	}
	f := openFence(s)
	f.Language = s.lang
	return f, true
}

func fenceSplit(line string, st State) (off int, class fence.Line) {
	class, off = openFence(st).Classify(line)
	return off, class
}

func leaveBlock(st State) State {
	st.mode = ModeNormal
	st.fenceChar, st.fenceLen, st.fenceIndent, st.fenceBase, st.quote, st.lang = 0, 0, 0, 0, 0, ""
	st.para, st.pipe, st.table = false, false, 0
	return st
}

func isFrontMatterFence(line string) bool {
	return strings.HasPrefix(line, "---") && trimBlankRight(line) == "---"
}

func (p *parser) run(next string, in State) (State, Info) {
	line := p.line
	n := len(line)
	st := in
	st.started = true
	switch in.mode {
	case ModeFrontMatter:
		if t := trimBlankRight(line); t == "---" || t == "..." {
			p.add(0, 3, KindFrontMatterMarker, 0)
			st.mode = ModeNormal
		} else {
			p.yamlLine()
		}
		return st, Info{Block: BlockFrontMatter}
	case ModeFence:
		off, class := fenceSplit(line, in)
		switch class {
		case fenceContent:
			p.quoteMarks(int(in.quote))
			if p.blocksOnly {
				return st, Info{Block: BlockCode, Quote: in.quote}
			}
			for _, s := range lexLines(in.lang, []string{line[off:]})[0] {
				p.spans = append(p.spans, Span{s.Start + off, s.End + off, s.Kind, 0})
			}
			return st, Info{Block: BlockCode, Quote: in.quote}
		case fenceClose:
			p.quoteMarks(int(in.quote))
			end := off
			for end < n && line[end] == in.fenceChar {
				end++
			}
			p.add(off, end, KindFence, 0)
			return leaveBlock(st), Info{Block: BlockFence, Quote: in.quote}
		}
		st = leaveBlock(st)
	case ModeComment:
		k := strings.Index(line, "-->")
		if k < 0 {
			p.add(0, n, KindHTMLComment, 0)
			return st, Info{Block: BlockHTML}
		}
		p.add(0, k+3, KindHTMLComment, 0)
		st.mode = ModeNormal
		p.text(k+3, n, 0)
		if p.commentOpen {
			st.mode = ModeComment
		}
		return st, Info{Block: BlockHTML}
	case ModeMath:
		pos := p.quoteMarks(int(in.quote))
		info := Info{Block: BlockMath, Quote: in.quote}
		k := strings.Index(line[pos:], "$$")
		if k < 0 {
			p.addTrim(pos, n, KindMath)
			return st, info
		}
		k += pos
		p.addTrim(pos, k, KindMath)
		p.add(k, k+2, KindMathMarker, 0)
		return leaveBlock(st), info
	case ModeHTML:
		if skipBlanks(line, 0) < n {
			p.htmlLine(0, n)
			if p.commentOpen {
				st.mode = ModeComment
			}
			return st, Info{Block: BlockHTML}
		}
		st.mode = ModeNormal
	}
	if !in.started && isFrontMatterFence(line) {
		p.add(0, 3, KindFrontMatterMarker, 0)
		st.mode = ModeFrontMatter
		return st, Info{Block: BlockFrontMatter}
	}
	out, info := p.normal(next, st)
	if p.commentOpen && out.mode == ModeNormal {
		out.mode = ModeComment
	}
	return out, info
}

func (p *parser) normal(next string, st State) (State, Info) {
	line := p.line
	n := len(line)
	pos, depth := 0, 0
	var flags Flags
	for depth < 250 {
		m, nx, ok := quoteStep(line, pos)
		if !ok {
			break
		}
		p.add(m, m+1, KindQuoteMarker, FlagQuote)
		pos = nx
		depth++
		flags = FlagQuote
	}
	info := Info{Quote: uint8(depth)}
	out := st
	out.para, out.pipe, out.table = false, false, 0

	i, indent := pos, 0
	for i < n {
		if line[i] == ' ' {
			indent++
		} else if line[i] == '\t' {
			indent += 4 - indent%4
		} else {
			break
		}
		i++
	}
	if i == n {
		info.Block = BlockBlank
		return out, info
	}
	out.list = st.list && indent > 0
	rest := line[i:]
	c := line[i]

	if st.table == 2 && !breaksTable(line, i) {
		p.tableRow(i, flags)
		out.table = 2
		info.Block = BlockTable
		return out, info
	}
	if (st.table == 1 || st.pipe) && isDelimRow(rest) {
		p.delimRow(i, flags)
		out.table = 2
		info.Block = BlockTable
		return out, info
	}

	if indent >= 4 && !st.para && !st.list && depth == 0 {
		p.add(i, n, KindCodeBlock, 0)
		info.Block = BlockCode
		return out, info
	}

	switch c {
	case '`', '~':
		if f, ok := fence.OpenAt(line, i, indent, depth, st.list); ok {
			_, is, ie, _ := fence.Run(line, i)
			p.add(i, i+f.Length, KindFence, 0)
			p.add(is, ie, KindFenceInfo, 0)
			out.mode = ModeFence
			out.fenceChar = c
			out.fenceLen = uint8(min(f.Length, 255))
			out.fenceIndent = uint8(min(indent, 255))
			out.fenceBase = uint8(min(f.Base, 255))
			out.quote = uint8(depth)
			out.lang = f.Language
			info.Block = BlockFence
			return out, info
		}
	case '$':
		if strings.HasPrefix(rest, "$$") && !strings.Contains(rest[2:], "$$") {
			p.add(i, i+2, KindMathMarker, 0)
			p.addTrim(i+2, n, KindMath)
			out.mode = ModeMath
			out.quote = uint8(depth)
			info.Block = BlockMath
			return out, info
		}
	case '#':
		h := 1
		for i+h < n && line[i+h] == '#' {
			h++
		}
		if h <= 6 && (i+h == n || isBlank(line[i+h])) {
			p.heading(i, h, flags)
			info.Block = BlockHeading
			info.Level = uint8(h)
			return out, info
		}
	case '=', '-', '*', '_':
		if st.para && depth == 0 {
			if lvl := underlineLevel(rest); lvl > 0 {
				p.add(i, i+len(trimBlankRight(rest)), KindHeadingMarker, headingFlag(lvl))
				info.Block = BlockSetextUnderline
				info.Level = uint8(lvl)
				return out, info
			}
		}
		if c != '=' && isRule(rest) {
			p.add(i, i+len(trimBlankRight(rest)), KindRule, flags)
			info.Block = BlockRule
			return out, info
		}
	case '<':
		if isHTMLBlockStart(rest) {
			p.htmlLine(i, n)
			out.mode = ModeHTML
			info.Block = BlockHTML
			return out, info
		}
	case '[':
		if p.definition(i, flags) {
			info.Block = BlockDefinition
			return out, info
		}
	}

	if me := listMarkerEnd(line, i); me > 0 && listItem(line, i) && (indent < 4 || st.list || depth > 0) {
		p.add(i, me, KindListMarker, flags)
		j := skipBlanks(line, me)
		if j > me && TaskBoxAt(line, j) {
			if TaskDone(line[j+1]) {
				p.add(j, j+3, KindTaskChecked, flags)
				flags |= FlagDone
			} else {
				p.add(j, j+3, KindTaskUnchecked, flags)
			}
			j = skipBlanks(line, j+3)
		}
		p.text(j, n, flags)
		out.list = true
		info.Block = BlockList
		return out, info
	}

	if depth > 0 && c == '[' && i+1 < n && line[i+1] == '!' {
		j := i + 2
		for j < n && (isAlnum(line[j]) || line[j] == '-' || line[j] == '_') {
			j++
		}
		if j > i+2 && j < n && line[j] == ']' {
			j++
			if j < n && (line[j] == '+' || line[j] == '-') {
				j++
			}
			p.add(i, j, KindCalloutMarker, flags)
			p.text(j, n, flags|FlagCalloutTitle)
			return out, info
		}
	}

	hasPipe := strings.IndexByte(rest, '|') >= 0
	if next != "" {
		if hasPipe && isDelimRow(stripQuote(next, depth)) {
			p.tableRow(i, flags|FlagTableHeader)
			out.table = 1
			info.Block = BlockTable
			return out, info
		}
		if depth == 0 && indent < 4 {
			if lvl := underlineLevel(next[skipSetextIndent(next):]); lvl > 0 {
				p.inline(i, len(trimBlankRight(line)), headingFlag(lvl), true)
				info.Block = BlockHeading
				info.Level = uint8(lvl)
				out.para = true
				return out, info
			}
		}
	}
	p.text(i, n, flags)
	out.para = depth == 0
	out.pipe = hasPipe
	return out, info
}

func skipSetextIndent(s string) int {
	i := 0
	for i < len(s) && i < 3 && s[i] == ' ' {
		i++
	}
	return i
}

func underlineLevel(s string) int {
	if s == "" {
		return 0
	}
	c := s[0]
	if c != '=' && c != '-' {
		return 0
	}
	j := 0
	for j < len(s) && s[j] == c {
		j++
	}
	if skipBlanks(s, j) != len(s) {
		return 0
	}
	if c == '=' {
		return 1
	}
	if j >= 3 {
		return 2
	}
	return 0
}

func isRule(s string) bool {
	c := s[0]
	count := 0
	for i := 0; i < len(s); i++ {
		if s[i] == c {
			count++
		} else if !isBlank(s[i]) {
			return false
		}
	}
	return count >= 3
}

func breaksTable(line string, i int) bool {
	if listItem(line, i) {
		return true
	}
	c := line[i]
	if c == '`' || c == '~' {
		_, _, _, ok := fence.Run(line, i)
		return ok
	}
	if c == '#' {
		h := 1
		for i+h < len(line) && line[i+h] == '#' {
			h++
		}
		return h <= 6 && (i+h == len(line) || isBlank(line[i+h]))
	}
	return false
}

func listMarkerEnd(line string, i int) int {
	n := len(line)
	c := line[i]
	if c == '-' || c == '+' || c == '*' {
		if i+1 == n || isBlank(line[i+1]) {
			return i + 1
		}
		return 0
	}
	j := i
	for j < n && j-i < 9 && isDigit(line[j]) {
		j++
	}

	if j > i && j+1 < n && (line[j] == '.' || line[j] == ')') && isBlank(line[j+1]) {
		return j + 1
	}
	return 0
}

func (p *parser) heading(i, h int, flags Flags) {
	line := p.line
	hf := flags | headingFlag(h)
	p.add(i, i+h, KindHeadingMarker, hf)
	s := skipBlanks(line, i+h)
	e := len(line)
	for e > s && isBlank(line[e-1]) {
		e--
	}
	k := e
	for k > s && line[k-1] == '#' {
		k--
	}
	if k < e && (k == s || isBlank(line[k-1])) {
		ce := k
		for ce > s && isBlank(line[ce-1]) {
			ce--
		}
		p.inline(s, ce, hf, false)
		p.add(k, e, KindHeadingMarker, hf)
		return
	}
	p.inline(s, e, hf, false)
}

func (p *parser) definition(i int, flags Flags) bool {
	line := p.line
	n := len(line)
	if i+1 < n && line[i+1] == '^' {
		j := i + 2
		for j < n && line[j] != ']' && !isBlank(line[j]) {
			j++
		}
		if j > i+2 && j+1 < n && line[j] == ']' && line[j+1] == ':' {
			p.add(i, j+2, KindFootnote, flags)
			p.text(skipBlanks(line, j+2), n, flags)
			return true
		}
		return false
	}
	j := i + 1
	for j < n && line[j] != ']' && line[j] != '[' {
		if line[j] == '\\' {
			j++
		}
		j++
	}
	if j >= n || line[j] != ']' || j == i+1 || j+1 >= n || line[j+1] != ':' {
		return false
	}
	u := skipBlanks(line, j+2)
	if u == n {
		return false
	}
	ue := u
	if line[u] == '<' {
		k := strings.IndexByte(line[u:], '>')
		if k < 0 {
			return false
		}
		ue = u + k + 1
	} else {
		for ue < n && !isBlank(line[ue]) {
			ue++
		}
	}
	t := skipBlanks(line, ue)
	te := len(trimBlankRight(line))
	if t < n {
		open, last := line[t], line[te-1]
		ok := te-t >= 2 && (open == '"' && last == '"' || open == '\'' && last == '\'' || open == '(' && last == ')')
		if !ok {
			return false
		}
	}
	p.add(i, i+1, KindLinkMarker, flags)
	p.add(i+1, j, KindLinkRef, flags)
	p.add(j, j+2, KindLinkMarker, flags)
	p.add(u, ue, KindLinkURL, flags)
	if t < n {
		p.add(t, te, KindLinkTitle, flags)
	}
	return true
}

func findTicks(line string, from, limit, n int, budget *int) int {
	if *budget <= 0 {
		return -1
	}
	i := from
	for i < limit {
		k := strings.IndexByte(line[i:limit], '`')
		if k < 0 {
			break
		}
		i += k
		j := i
		for j < limit && line[j] == '`' {
			j++
		}
		if j-i == n {
			*budget -= j - from
			return i
		}
		i = j
	}
	*budget -= limit - from
	return -1
}

func nextPipe(line string, from, limit int, budget *int) int {
	i := from
	for i < limit {
		switch line[i] {
		case '\\':
			i += 2
		case '|':
			return i
		case '`':
			j := i
			for j < limit && line[j] == '`' {
				j++
			}
			if cl := findTicks(line, j, limit, j-i, budget); cl >= 0 {
				i = cl + (j - i)
			} else {
				i = j
			}
		default:
			i++
		}
	}
	return -1
}

func (p *parser) tableRow(start int, flags Flags) {
	line := p.line
	n := len(line)
	cellStart := start
	for {
		k := nextPipe(line, cellStart, n, &p.budget)
		end := k
		if k < 0 {
			end = n
		}
		s := skipBlanks(line, cellStart)
		e := end
		for e > s && isBlank(line[e-1]) {
			e--
		}
		if s < e {
			p.inline(s, e, flags, false)
		}
		if k < 0 {
			return
		}
		p.add(k, k+1, KindTablePipe, flags&FlagQuote)
		cellStart = k + 1
	}
}

func (p *parser) delimRow(i int, flags Flags) {
	line := p.line
	n := len(line)
	flags &= FlagQuote
	for i < n {
		switch c := line[i]; {
		case c == '|':
			p.add(i, i+1, KindTablePipe, flags)
			i++
		case c == '-' || c == ':':
			j := i
			for j < n && (line[j] == '-' || line[j] == ':') {
				j++
			}
			p.add(i, j, KindTableDelim, flags)
			i = j
		default:
			i++
		}
	}
}

func isDelimRow(s string) bool { return delimiterRow(s) }

var htmlBlockTags = map[string]bool{
	"address": true, "article": true, "aside": true, "blockquote": true,
	"body": true, "center": true, "dd": true, "details": true, "dialog": true,
	"div": true, "dl": true, "dt": true, "fieldset": true, "figcaption": true,
	"figure": true, "footer": true, "form": true, "h1": true, "h2": true,
	"h3": true, "h4": true, "h5": true, "h6": true, "head": true,
	"header": true, "hr": true, "html": true, "iframe": true, "li": true,
	"main": true, "nav": true, "ol": true, "p": true, "pre": true,
	"script": true, "section": true, "style": true, "summary": true,
	"table": true, "tbody": true, "td": true, "tfoot": true, "th": true,
	"thead": true, "tr": true, "ul": true, "video": true, "audio": true,
	"svg": true, "picture": true,
}

func isHTMLBlockStart(s string) bool {
	i := 1
	if i < len(s) && s[i] == '/' {
		i++
	}
	j := i
	for j < len(s) && j-i < 12 && isAlnum(s[j]) {
		j++
	}
	if j == i || !htmlBlockTags[strings.ToLower(s[i:j])] {
		return false
	}
	return j == len(s) || isBlank(s[j]) || s[j] == '>' || s[j] == '/'
}

func (p *parser) htmlLine(start, end int) {
	line := p.line
	i := start
	for i < end {
		switch line[i] {
		case '<':
			if strings.HasPrefix(line[i:end], "<!--") {
				k := strings.Index(line[i+4:end], "-->")
				if k < 0 {
					p.add(i, end, KindHTMLComment, 0)
					p.commentOpen = true
					return
				}
				p.add(i, i+k+7, KindHTMLComment, 0)
				i += k + 7
				continue
			}
			if e := htmlTagEnd(line, i, end, &p.budget); e > 0 {
				p.add(i, e, KindHTMLTag, 0)
				i = e
				continue
			}
		case '&':
			if e := entityEnd(line, i, end); e > 0 {
				p.add(i, e, KindEntity, 0)
				i = e
				continue
			}
		}
		i++
	}
}

func htmlTagEnd(line string, i, limit int, budget *int) int {
	j := i + 1
	if j < limit && line[j] == '/' {
		j++
	}
	if j >= limit || !isAlpha(line[j]) {
		return 0
	}
	for j < limit && (isAlnum(line[j]) || line[j] == '-') {
		j++
	}
	if j >= limit || *budget <= 0 {
		return 0
	}
	if c := line[j]; c != '>' && c != '/' && !isBlank(c) {
		return 0
	}
	from := j
	for j < limit {
		switch c := line[j]; c {
		case '>':
			*budget -= j - from
			return j + 1
		case '<':
			*budget -= j - from
			return 0
		case '"', '\'':
			k := strings.IndexByte(line[j+1:limit], c)
			if k < 0 {
				*budget -= limit - from
				return 0
			}
			j += k + 2
		default:
			j++
		}
	}
	*budget -= limit - from
	return 0
}

func entityEnd(line string, i, limit int) int {
	j := i + 1
	if j >= limit {
		return 0
	}
	if line[j] == '#' {
		j++
		hex := j < limit && line[j]|0x20 == 'x'
		if hex {
			j++
		}
		d := j
		for j < limit && j-d < 8 && (isDigit(line[j]) || hex && line[j]|0x20 >= 'a' && line[j]|0x20 <= 'f') {
			j++
		}
		if j == d || j >= limit || line[j] != ';' {
			return 0
		}
		return j + 1
	}
	if !isAlpha(line[j]) {
		return 0
	}
	d := j
	for j < limit && j-d < 32 && isAlnum(line[j]) {
		j++
	}
	if j-d < 2 || j >= limit || line[j] != ';' {
		return 0
	}
	return j + 1
}

func (p *parser) yamlLine() {
	line := p.line
	n := len(line)
	i := skipBlanks(line, 0)
	if i == n {
		return
	}
	if line[i] == '#' {
		p.add(i, n, KindYAMLComment, 0)
		return
	}
	for i < n && line[i] == '-' && (i+1 == n || line[i+1] == ' ') {
		p.add(i, i+1, KindYAMLPunct, 0)
		i = skipBlanks(line, i+1)
	}
	if i == n {
		return
	}
	j := i
	if q := line[i]; q == '"' || q == '\'' {
		if k := strings.IndexByte(line[i+1:], q); k >= 0 {
			j = i + k + 2
		}
	}
	for ; j < n; j++ {
		if line[j] == ':' && (j+1 == n || line[j+1] == ' ') {
			p.add(i, j, KindYAMLKey, 0)
			p.add(j, j+1, KindYAMLPunct, 0)
			i = skipBlanks(line, j+1)
			break
		}
		if line[j] == '#' && isBlank(line[j-1]) {
			break
		}
	}
	if i == n {
		return
	}
	end := n
	from := i
	if q := line[i]; q == '"' || q == '\'' {

		if k := strings.IndexByte(line[i+1:], q); k >= 0 {
			from = i + k + 2
		}
	}
	if k := strings.Index(line[from:], " #"); k >= 0 {
		end = from + k
	}
	p.addTrim(i, end, KindYAMLValue)
	if end < n {
		p.add(end+1, n, KindYAMLComment, 0)
	}
}

func (p *parser) text(start, end int, flags Flags) {
	line := p.line
	e := end
	for e > start && line[e-1] == ' ' {
		e--
	}
	if end == len(line) && end-e >= 2 && e > start {
		p.inline(start, e, flags, true)
		if p.commentOpen {
			p.add(e, end, KindHTMLComment, 0)
		} else {
			p.add(e, end, KindHardBreak, flags)
		}
		return
	}
	p.inline(start, end, flags, true)
}

func ruleLine(s string) bool {
	c := s[0]
	count := 0
	for i := 0; i < len(s); i++ {
		switch s[i] {
		case c:
			count++
		case ' ', '\t':
		default:
			return false
		}
	}
	return count >= 3
}

func listItem(line string, i int) bool {
	n := len(line)
	if i >= n {
		return false
	}
	c := line[i]
	if c == '-' || c == '+' || c == '*' {
		return (i+1 == n || line[i+1] == ' ' || line[i+1] == '\t') && !ruleLine(line[i:]) && !delimiterRow(line[i:])
	}
	j := i
	for j < n && j-i < 9 && line[j] >= '0' && line[j] <= '9' {
		j++
	}
	return j > i && j+1 < n && (line[j] == '.' || line[j] == ')') && (line[j+1] == ' ' || line[j+1] == '\t')
}

func delimiterRow(s string) bool {
	pipes, cells := 0, 0
	i, n := 0, len(s)
	for i < n {
		c := s[i]
		switch {
		case c == '|':
			pipes++
			i++
		case c == ' ' || c == '\t':
			i++
		case c == ':' || c == '-':
			if c == ':' {
				i++
			}
			d := i
			for i < n && s[i] == '-' {
				i++
			}
			if i == d {
				return false
			}
			if i < n && s[i] == ':' {
				i++
			}
			if i < n && s[i] != '|' && s[i] != ' ' && s[i] != '\t' {
				return false
			}
			cells++
		default:
			return false
		}
	}
	return pipes > 0 && cells > 0
}
