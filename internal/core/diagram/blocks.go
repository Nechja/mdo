package diagram

import "strings"

const Language = "mermaid"

type Block struct {
	Start  int
	End    int
	Indent int
	Fence  string
	Closed bool
}

type fence struct {
	indent   int
	marker   byte
	length   int
	language string
}

func parseFence(line string) (fence, bool) {
	indent := 0
	for indent < len(line) && line[indent] == ' ' {
		indent++
	}
	if indent > 3 || indent == len(line) {
		return fence{}, false
	}
	marker := line[indent]
	if marker != '`' && marker != '~' {
		return fence{}, false
	}
	length := 0
	for indent+length < len(line) && line[indent+length] == marker {
		length++
	}
	if length < 3 {
		return fence{}, false
	}
	info := strings.TrimSpace(line[indent+length:])
	if marker == '`' && strings.Contains(info, "`") {
		return fence{}, false
	}
	language := ""
	if fields := strings.Fields(info); len(fields) > 0 {
		language = strings.ToLower(fields[0])
	}
	return fence{indent, marker, length, language}, true
}

func (f fence) closedBy(line string) bool {
	closing, ok := parseFence(strings.TrimRight(line, " \t\r"))
	return ok && closing.marker == f.marker && closing.length >= f.length && closing.language == ""
}

func IsFence(line string) bool {
	f, ok := parseFence(line)
	return ok && f.language == Language
}

func FindBlocks(lines []string) []Block {
	var blocks []Block
	for i := 0; i < len(lines); i++ {
		opening, ok := parseFence(lines[i])
		if !ok {
			continue
		}
		end, closed := len(lines)-1, false
		for j := i + 1; j < len(lines); j++ {
			if opening.closedBy(lines[j]) {
				end, closed = j, true
				break
			}
		}
		if opening.language == Language {
			blocks = append(blocks, Block{
				Start:  i,
				End:    end,
				Indent: opening.indent,
				Fence:  strings.Repeat(string(opening.marker), opening.length),
				Closed: closed,
			})
		}
		i = end
	}
	return blocks
}

func FenceEnd(lines []string, line int) (int, bool) {
	for i := 0; i < len(lines) && i <= line; i++ {
		opening, ok := parseFence(lines[i])
		if !ok {
			continue
		}
		end := len(lines) - 1
		for j := i + 1; j < len(lines); j++ {
			if opening.closedBy(lines[j]) {
				end = j
				break
			}
		}
		if line <= end {
			return end, true
		}
		i = end
	}
	return 0, false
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
	strip := 0
	for strip < b.Indent && strip < len(line) && line[strip] == ' ' {
		strip++
	}
	return line[strip:]
}

func (b Block) IndentText() string { return strings.Repeat(" ", min(max(b.Indent, 0), 3)) }

func (b Block) ClosingFence() string {
	if len(b.Fence) >= 3 {
		return b.Fence
	}
	return "```"
}

func Fenced(body []string) []string {
	out := make([]string, 0, len(body)+2)
	out = append(out, "```"+Language)
	out = append(out, body...)
	return append(out, "```")
}
