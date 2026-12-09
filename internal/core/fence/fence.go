package fence

import "strings"

type Fence struct {
	Quote    int
	Prefix   string
	Indent   int
	Base     int
	Marker   byte
	Length   int
	Language string
}

type Line int

const (
	Content Line = iota
	Close
	Broken
)

const maxQuote = 250

func QuoteStep(line string, pos int) (mark, next int, ok bool) {
	i := pos
	for i < len(line) && i-pos < 3 && line[i] == ' ' {
		i++
	}
	if i >= len(line) || line[i] != '>' {
		return 0, pos, false
	}
	next = i + 1
	if next < len(line) && line[next] == ' ' {
		next++
	}
	return i, next, true
}

func StripQuotes(line string, depth int) (pos int, ok bool) {
	for range depth {
		_, next, ok := QuoteStep(line, pos)
		if !ok {
			return 0, false
		}
		pos = next
	}
	return pos, true
}

func Quotes(line string) (pos, depth int) {
	for depth < maxQuote {
		_, next, ok := QuoteStep(line, pos)
		if !ok {
			break
		}
		pos = next
		depth++
	}
	return pos, depth
}

func indentation(line string, pos int) (end, columns int) {
	end = pos
	for end < len(line) {
		switch line[end] {
		case ' ':
			columns++
		case '\t':
			columns += 4 - columns%4
		default:
			return end, columns
		}
		end++
	}
	return end, columns
}

func blankFrom(s string, i int) bool {
	for ; i < len(s); i++ {
		if s[i] != ' ' && s[i] != '\t' {
			return false
		}
	}
	return true
}

func Run(line string, i int) (run, infoStart, infoEnd int, ok bool) {
	if i >= len(line) || (line[i] != '`' && line[i] != '~') {
		return 0, 0, 0, false
	}
	c := line[i]
	j := i
	for j < len(line) && line[j] == c {
		j++
	}
	run = j - i
	if run < 3 {
		return 0, 0, 0, false
	}
	infoStart, _ = indentation(line, j)
	infoEnd = len(strings.TrimRight(line, " \t"))
	infoEnd = max(infoEnd, infoStart)
	if c == '`' && strings.IndexByte(line[infoStart:infoEnd], '`') >= 0 {
		return 0, 0, 0, false
	}
	return run, infoStart, infoEnd, true
}

func language(info string) string {
	s := strings.TrimLeft(info, "{. ")
	if k := strings.IndexAny(s, " \t,:;{}="); k >= 0 {
		s = s[:k]
	}
	if len(s) > 32 {
		return ""
	}
	return strings.ToLower(s)
}

func OpenAt(line string, i, indent, quote int, listed bool) (Fence, bool) {
	if indent >= 4 && !listed {
		return Fence{}, false
	}
	run, infoStart, infoEnd, ok := Run(line, i)
	if !ok {
		return Fence{}, false
	}
	f := Fence{
		Quote: quote, Prefix: line[:i], Indent: indent, Marker: line[i],
		Length: run, Language: language(line[infoStart:infoEnd]),
	}
	if listed {
		f.Base = indent
	}
	return f, true
}

func Parse(line string) (Fence, bool) {
	i, indent := indentation(line, 0)
	return OpenAt(line, i, indent, 0, false)
}

func (f Fence) Classify(line string) (Line, int) {
	pos, ok := StripQuotes(line, f.Quote)
	if !ok {
		return Broken, 0
	}
	i, indent := indentation(line, pos)
	if indent <= f.Base+3 {
		j := i
		for j < len(line) && line[j] == f.Marker {
			j++
		}
		if j-i >= f.Length && blankFrom(line, j) {
			return Close, i
		}
	}
	return Content, contentStart(line, pos, f.Indent)
}

func contentStart(line string, pos, indent int) int {
	columns := 0
	for pos < len(line) {
		width := 0
		switch line[pos] {
		case ' ':
			width = 1
		case '\t':
			width = 4 - columns%4
		}
		if width == 0 || columns+width > indent {
			break
		}
		columns += width
		pos++
	}
	return pos
}

func (f Fence) ClosedBy(line string) bool {
	class, _ := f.Classify(line)
	return class == Close
}

type Block struct {
	Start    int
	End      int
	Quote    int
	Indent   int
	Prefix   string
	Fence    string
	Language string
	Closed   bool
}

func (f Fence) block(start, end int, closed bool) Block {
	return Block{
		Start: start, End: end, Quote: f.Quote, Indent: f.Indent, Prefix: f.Prefix,
		Fence: strings.Repeat(string(f.Marker), f.Length), Language: f.Language, Closed: closed,
	}
}

func (f Fence) Block(lines []string, start int) Block {
	if start < len(lines) {
		if pos, ok := StripQuotes(lines[start], f.Quote); ok {
			at, _ := indentation(lines[start], pos)
			f.Prefix = lines[start][:at]
		}
	}
	for j := start + 1; j < len(lines); j++ {
		switch class, _ := f.Classify(lines[j]); class {
		case Close:
			return f.block(start, j, true)
		case Broken:
			return f.block(start, j-1, false)
		}
	}
	return f.block(start, len(lines)-1, false)
}

func (b Block) BodyRange(lineCount int) (first, last int) {
	first = min(max(b.Start+1, 0), lineCount)
	last = b.End
	if !b.Closed {
		last = b.End + 1
	}
	return first, min(max(last, first), lineCount)
}

func (b Block) Body(lines []string) []string {
	first, last := b.BodyRange(len(lines))
	body := make([]string, 0, last-first)
	for _, line := range lines[first:last] {
		body = append(body, b.Unindent(line))
	}
	return body
}

func (b Block) Unindent(line string) string {
	pos, ok := StripQuotes(line, b.Quote)
	if !ok {
		return line
	}
	return line[contentStart(line, pos, b.Indent):]
}

func (b Block) Indented(line string) string {
	if line == "" {
		return strings.TrimRight(b.Prefix, " \t")
	}
	return b.Prefix + line
}

func (b Block) ClosingFence() string {
	if len(b.Fence) >= 3 {
		return b.Fence
	}
	return "```"
}
