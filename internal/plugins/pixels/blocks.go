package pixels

import (
	"strings"

	px "mdoffice/internal/core/pixels"
	"mdoffice/internal/plugin"
)

func documentLines(d plugin.Document) []string {
	b := d.Buffer()
	lines := make([]string, b.LineCount())
	for i := range lines {
		lines[i] = b.Line(i)
	}
	return lines
}

func blockContaining(blocks []px.Block, line int) (int, bool) {
	for i, b := range blocks {
		if line >= b.Start && line <= b.End {
			return i, true
		}
	}
	return 0, false
}

func targetBlock(blocks []px.Block, line int) (int, bool) {
	if len(blocks) == 0 {
		return 0, false
	}
	if i, ok := blockContaining(blocks, line); ok {
		return i, true
	}
	for i, b := range blocks {
		if b.Start >= line {
			return i, true
		}
	}
	return len(blocks) - 1, true
}

func bodyEnd(b px.Block, lineCount int) int {
	if b.Closed {
		return b.End
	}
	return min(b.End+1, lineCount)
}

func rawBody(lines []string, b px.Block) []string {
	first := min(b.Start+1, len(lines))
	last := max(first, bodyEnd(b, len(lines)))
	return append([]string(nil), lines[first:last]...)
}

func indentOf(b px.Block) string { return strings.Repeat(" ", max(0, min(b.Indent, 3))) }

func indented(b px.Block, body []string) []string {
	indent := indentOf(b)
	out := make([]string, len(body))
	for i, line := range body {
		out[i] = indent + line
	}
	return out
}

func closingFence(b px.Block) string {
	if len(b.Fence) >= 3 {
		return b.Fence
	}
	return "```"
}

type lineChange struct {
	first, last int
	lines       []string
}

func diffLines(old, updated []string) (lineChange, bool) {
	prefix := 0
	for prefix < len(old) && prefix < len(updated) && old[prefix] == updated[prefix] {
		prefix++
	}
	if prefix == len(old) && prefix == len(updated) {
		return lineChange{}, false
	}
	suffix := 0
	for suffix < len(old)-prefix && suffix < len(updated)-prefix &&
		old[len(old)-1-suffix] == updated[len(updated)-1-suffix] {
		suffix++
	}
	if prefix == len(old)-suffix {
		if prefix > 0 {
			prefix--
		} else {
			suffix--
		}
	}
	return lineChange{first: prefix, last: len(old) - suffix - 1, lines: updated[prefix : len(updated)-suffix]}, true
}

func unindented(b px.Block, raw []string) []string {
	out := make([]string, len(raw))
	for i, line := range raw {
		strip := 0
		for strip < b.Indent && strip < len(line) && line[strip] == ' ' {
			strip++
		}
		out[i] = line[strip:]
	}
	return out
}

func keptBody(b px.Block, raw []string, c *px.Canvas) []string {
	return indented(b, px.FormatLinesKeeping(c, unindented(b, raw)))
}
