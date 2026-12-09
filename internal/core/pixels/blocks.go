package pixels

import (
	"slices"
	"strings"

	"mdoffice/internal/core/fence"
)

type Block = fence.Block

func FindBlocks(lines []string) []Block { return fence.FindBlocks(lines, BlockLanguage) }

func FenceEnd(lines []string, line int) (int, bool) { return fence.End(lines, line) }

func ReplaceBlock(lines []string, b Block, body []string) []string {
	first, last := b.BodyRange(len(lines))
	indent := strings.Repeat(" ", clampInt(b.Indent, 0, 3))
	replaced := make([]string, 0, len(lines)-(last-first)+len(body)+1)
	replaced = append(replaced, lines[:first]...)
	for _, line := range body {
		replaced = append(replaced, indent+line)
	}
	if !b.Closed {
		closing := b.Fence
		if _, ok := fence.Parse(closing); !ok {
			closing = "```"
		}
		replaced = append(replaced, indent+closing)
	}
	return append(replaced, lines[last:]...)
}

func FencedBlock(c *Canvas) []string {
	return slices.Concat([]string{"```" + BlockLanguage}, FormatLines(c), []string{"```"})
}
