package fence

import "strings"

type Fence struct {
	Indent   int
	Marker   byte
	Length   int
	Language string
}

func Parse(line string) (Fence, bool) {
	indent := 0
	for indent < len(line) && line[indent] == ' ' {
		indent++
	}
	if indent > 3 || indent == len(line) {
		return Fence{}, false
	}
	marker := line[indent]
	if marker != '`' && marker != '~' {
		return Fence{}, false
	}
	length := 0
	for indent+length < len(line) && line[indent+length] == marker {
		length++
	}
	if length < 3 {
		return Fence{}, false
	}
	info := strings.TrimSpace(line[indent+length:])
	if marker == '`' && strings.Contains(info, "`") {
		return Fence{}, false
	}
	language := ""
	if fields := strings.Fields(info); len(fields) > 0 {
		language = strings.ToLower(fields[0])
	}
	return Fence{indent, marker, length, language}, true
}

func (f Fence) ClosedBy(line string) bool {
	closing, ok := Parse(strings.TrimRight(line, " \t\r"))
	return ok && closing.Marker == f.Marker && closing.Length >= f.Length && closing.Language == ""
}

func Opens(line, language string) bool {
	f, ok := Parse(line)
	return ok && f.Language == language
}

type Block struct {
	Start  int
	End    int
	Indent int
	Fence  string
	Closed bool
}

func closing(lines []string, opening Fence, from int) (end int, closed bool) {
	for j := from + 1; j < len(lines); j++ {
		if opening.ClosedBy(lines[j]) {
			return j, true
		}
	}
	return len(lines) - 1, false
}

func FindBlocks(lines []string, language string) []Block {
	var blocks []Block
	for i := 0; i < len(lines); i++ {
		opening, ok := Parse(lines[i])
		if !ok {
			continue
		}
		end, closed := closing(lines, opening, i)
		if opening.Language == language {
			blocks = append(blocks, Block{
				Start:  i,
				End:    end,
				Indent: opening.Indent,
				Fence:  strings.Repeat(string(opening.Marker), opening.Length),
				Closed: closed,
			})
		}
		i = end
	}
	return blocks
}

func Mask(lines []string) []bool {
	inside := make([]bool, len(lines))
	for i := 0; i < len(lines); i++ {
		opening, ok := Parse(lines[i])
		if !ok {
			continue
		}
		end, _ := closing(lines, opening, i)
		for j := i; j <= end; j++ {
			inside[j] = true
		}
		i = end
	}
	return inside
}

func End(lines []string, line int) (int, bool) {
	for i := 0; i < len(lines) && i <= line; i++ {
		opening, ok := Parse(lines[i])
		if !ok {
			continue
		}
		end, _ := closing(lines, opening, i)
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
