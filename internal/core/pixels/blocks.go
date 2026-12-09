package pixels

import (
	"slices"

	"mdoffice/internal/core/fence"
	"mdoffice/internal/core/markdown"
)

type Block = fence.Block

func FindBlocks(lines []string) []Block { return markdown.FencedBlocks(lines, BlockLanguage) }

func FenceEnd(lines []string, line int) (int, bool) { return markdown.FenceEnd(lines, line) }

func ReplaceBlock(lines []string, b Block, body []string) []string {
	first, last := b.BodyRange(len(lines))
	replaced := make([]string, 0, len(lines)-(last-first)+len(body)+1)
	replaced = append(replaced, lines[:first]...)
	for _, line := range body {
		replaced = append(replaced, b.Indented(line))
	}
	if !b.Closed {
		replaced = append(replaced, b.Indented(b.ClosingFence()))
	}
	return append(replaced, lines[last:]...)
}

func FencedBlock(c *Canvas) []string {
	return slices.Concat([]string{"```" + BlockLanguage}, FormatLines(c), []string{"```"})
}
