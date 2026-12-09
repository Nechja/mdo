package diagram

import (
	"mdoffice/internal/core/fence"
	"mdoffice/internal/core/markdown"
)

const Language = "mermaid"

type Block = fence.Block

func FindBlocks(lines []string) []Block { return markdown.FencedBlocks(lines, Language) }

func FenceEnd(lines []string, line int) (int, bool) { return markdown.FenceEnd(lines, line) }

func Fenced(body []string) []string {
	out := make([]string, 0, len(body)+2)
	out = append(out, "```"+Language)
	out = append(out, body...)
	return append(out, "```")
}
