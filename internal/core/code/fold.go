package code

import "strings"

type Fold struct {
	Start, End int
}

func IndentFolds(lines []string, tabWidth int) []Fold {
	if tabWidth <= 0 {
		tabWidth = 4
	}
	type open struct{ line, indent int }
	var stack []open
	var out []Fold
	last := -1
	closeTo := func(indent, at int) {
		for len(stack) > 0 && stack[len(stack)-1].indent >= indent {
			top := stack[len(stack)-1]
			stack = stack[:len(stack)-1]
			if end := at; end > top.line {
				out = append(out, Fold{Start: top.line, End: end})
			}
		}
	}
	prevIndent := -1
	for i, line := range lines {
		if strings.TrimSpace(line) == "" {
			continue
		}
		indent := foldIndent(line, tabWidth)
		if prevIndent >= 0 && indent > prevIndent {
			stack = append(stack, open{line: last, indent: prevIndent})
		}
		closed := len(out)
		closeTo(indent, last)
		if isCloser(line) && len(out) > closed && indent == foldIndent(lines[out[len(out)-1].Start], tabWidth) {
			out[len(out)-1].End = i
		}
		prevIndent, last = indent, i
	}
	closeTo(0, last)
	sortFolds(out)
	return out
}

func isCloser(line string) bool {
	t := strings.TrimSpace(line)
	if t == "" {
		return false
	}
	switch t[0] {
	case '}', ')', ']':
		return true
	}
	return t == "end" || t == "fi" || t == "done" || t == "esac"
}

func foldIndent(line string, tabWidth int) int {
	w := 0
	for _, c := range line {
		switch c {
		case ' ':
			w++
		case '\t':
			w += tabWidth - w%tabWidth
		default:
			return w
		}
	}
	return w
}

func sortFolds(fs []Fold) {
	for i := 1; i < len(fs); i++ {
		for j := i; j > 0 && (fs[j].Start < fs[j-1].Start || fs[j].Start == fs[j-1].Start && fs[j].End > fs[j-1].End); j-- {
			fs[j], fs[j-1] = fs[j-1], fs[j]
		}
	}
}
