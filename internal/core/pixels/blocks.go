package pixels

import (
	"slices"
	"strings"
)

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
		if opening.language == BlockLanguage {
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

func (b Block) bodyRange(lineCount int) (first, last int) {
	first = clampInt(b.Start+1, 0, lineCount)
	last = b.End
	if !b.Closed {
		last = b.End + 1
	}
	return first, clampInt(last, first, lineCount)
}

func (b Block) Body(lines []string) []string {
	first, last := b.bodyRange(len(lines))
	body := make([]string, 0, last-first)
	for _, line := range lines[first:last] {
		strip := 0
		for strip < b.Indent && strip < len(line) && line[strip] == ' ' {
			strip++
		}
		body = append(body, line[strip:])
	}
	return body
}

func ReplaceBlock(lines []string, b Block, body []string) []string {
	first, last := b.bodyRange(len(lines))
	indent := strings.Repeat(" ", clampInt(b.Indent, 0, 3))
	replaced := make([]string, 0, len(lines)-(last-first)+len(body)+1)
	replaced = append(replaced, lines[:first]...)
	for _, line := range body {
		replaced = append(replaced, indent+line)
	}
	if !b.Closed {
		closing := b.Fence
		if _, ok := parseFence(closing); !ok {
			closing = "```"
		}
		replaced = append(replaced, indent+closing)
	}
	return append(replaced, lines[last:]...)
}

func FencedBlock(c *Canvas) []string {
	return slices.Concat([]string{"```" + BlockLanguage}, FormatLines(c), []string{"```"})
}
