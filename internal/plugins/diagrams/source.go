package diagrams

import (
	"slices"
	"strings"

	"mdoffice/internal/core/buffer"
	"mdoffice/internal/core/diagram"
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

func blockContaining(blocks []diagram.Block, line int) (int, bool) {
	for i, b := range blocks {
		if line >= b.Start && line <= b.End {
			return i, true
		}
	}
	return 0, false
}

func targetBlock(blocks []diagram.Block, line int) (int, bool) {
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

func rawBody(lines []string, b diagram.Block) []string {
	first, last := b.BodyRange(len(lines))
	return append([]string(nil), lines[first:last]...)
}

func indented(b diagram.Block, body []string) []string {
	out := make([]string, len(body))
	for i, line := range body {
		out[i] = b.Indented(line)
	}
	return out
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

func blank(line string) bool { return strings.TrimSpace(line) == "" }

func startsBlock(line string) bool {
	trimmed := strings.TrimSpace(line)
	return strings.HasPrefix(trimmed, "#") || strings.HasPrefix(trimmed, "```") || strings.HasPrefix(trimmed, "~~~")
}

func insertionLine(lines []string, line int) (at int, inside bool) {
	at = max(0, min(line, len(lines)-1))
	if end, ok := diagram.FenceEnd(lines, at); ok {
		return end, true
	}
	if blank(lines[at]) || startsBlock(lines[at]) {
		return at, false
	}
	for at+1 < len(lines) && !blank(lines[at+1]) && !startsBlock(lines[at+1]) {
		at++
	}
	return at, false
}

func insertBlock(d plugin.Document, block []string, line int) (start int, err error) {
	lines := documentLines(d)
	at, inside := insertionLine(lines, line)
	var after []string
	if at+1 < len(lines) && !blank(lines[at+1]) {
		after = []string{""}
	}
	if blank(lines[at]) && !inside {
		var replacement []string
		if at > 0 && !blank(lines[at-1]) {
			replacement = append(replacement, "")
		}
		start = at + len(replacement)
		return start, d.ReplaceLines(at, at, slices.Concat(replacement, block, after))
	}
	if at+1 < len(lines) {
		next := buffer.Pos{Line: at + 1}
		d.Buffer().MoveTo(next, false)
		text := "\n" + strings.Join(slices.Concat(block, after), "\n") + "\n"
		return at + 2, d.Apply([]buffer.Edit{{Range: buffer.Range{Start: next, End: next}, Text: text}})
	}
	end := buffer.Pos{Line: at, Col: len(lines[at])}
	text := "\n\n" + strings.Join(block, "\n")
	return at + 2, d.Apply([]buffer.Edit{{Range: buffer.Range{Start: end, End: end}, Text: text}})
}

func lineBelow(d plugin.Document, fence int) (buffer.Pos, error) {
	b := d.Buffer()
	below := buffer.Pos{Line: fence + 1}
	if below.Line < b.LineCount() && blank(b.Line(below.Line)) {
		return below, nil
	}
	end := buffer.Pos{Line: fence, Col: len(b.Line(fence))}
	text := "\n"
	if below.Line < b.LineCount() {
		text = "\n\n"
	}
	return below, d.Apply([]buffer.Edit{{Range: buffer.Range{Start: end, End: end}, Text: text}})
}
