package markdown

func Blocks(lines []string) []Info {
	out := make([]Info, len(lines))
	var st State
	for i, line := range lines {
		next := ""
		if i+1 < len(lines) {
			next = lines[i+1]
		}
		st, out[i] = blockInfo(line, next, st)
	}
	return out
}
