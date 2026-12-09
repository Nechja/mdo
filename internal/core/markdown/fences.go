package markdown

import "mdoffice/internal/core/fence"

func FenceBlocks(lines []string) []fence.Block {
	var blocks []fence.Block
	var st State
	for i, line := range lines {
		next := ""
		if i+1 < len(lines) {
			next = lines[i+1]
		}
		in := st
		st = blockState(line, next, in)
		if in.mode == ModeFence {
			if _, class := fenceSplit(line, in); class != fenceBroken {
				continue
			}
		}
		if f, ok := st.Fence(); ok {
			blocks = append(blocks, f.Block(lines, i))
		}
	}
	return blocks
}

func FencedBlocks(lines []string, language string) []fence.Block {
	var out []fence.Block
	for _, b := range FenceBlocks(lines) {
		if b.Language == language {
			out = append(out, b)
		}
	}
	return out
}

func FenceMask(lines []string) []bool {
	inside := make([]bool, len(lines))
	for _, b := range FenceBlocks(lines) {
		for j := b.Start; j <= b.End; j++ {
			inside[j] = true
		}
	}
	return inside
}

func FenceEnd(lines []string, line int) (int, bool) {
	for _, b := range FenceBlocks(lines) {
		if b.Start <= line && line <= b.End {
			return b.End, true
		}
	}
	return 0, false
}
