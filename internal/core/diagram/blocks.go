package diagram

import "mdoffice/internal/core/fence"

const Language = "mermaid"

type Block = fence.Block

func IsFence(line string) bool { return fence.Opens(line, Language) }

func FindBlocks(lines []string) []Block { return fence.FindBlocks(lines, Language) }

func FenceEnd(lines []string, line int) (int, bool) { return fence.End(lines, line) }

func Fenced(body []string) []string {
	out := make([]string, 0, len(body)+2)
	out = append(out, "```"+Language)
	out = append(out, body...)
	return append(out, "```")
}
