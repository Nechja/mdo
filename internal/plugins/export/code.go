package export

import (
	"strings"

	"mdoffice/internal/core/markdown"
)

type codeToken struct {
	text  string
	class string
}

func longestBacktickRun(lines []string) int {
	longest := 0
	for _, line := range lines {
		run := 0
		for i := 0; i < len(line); i++ {
			if line[i] != '`' {
				run = 0
				continue
			}
			run++
			longest = max(longest, run)
		}
	}
	return longest
}

func highlight(lang string, code []string) [][]codeToken {
	out := make([][]codeToken, len(code))
	if lang == "" {
		for i, line := range code {
			out[i] = []codeToken{{text: line}}
		}
		return out
	}
	fence := strings.Repeat("`", max(3, longestBacktickRun(code)+1))
	source := make(markdown.Lines, 0, len(code)+2)
	source = append(source, fence+lang)
	source = append(source, code...)
	source = append(source, fence)
	cache := markdown.NewCache(source)
	cache.Prepare(len(source) - 1)
	for i, line := range code {
		out[i] = lineTokens(line, cache.Line(i+1))
	}
	return out
}

func lineTokens(line string, spans []markdown.Span) []codeToken {
	var tokens []codeToken
	add := func(text, class string) {
		if text == "" {
			return
		}
		if n := len(tokens); n > 0 && tokens[n-1].class == class {
			tokens[n-1].text += text
			return
		}
		tokens = append(tokens, codeToken{text, class})
	}
	at := 0
	for _, s := range spans {
		start, end := min(max(s.Start, at), len(line)), min(s.End, len(line))
		if end <= start {
			continue
		}
		add(line[at:start], "")
		add(line[start:end], markdown.CodeClassOf(s.Kind))
		at = end
	}
	add(line[at:], "")
	return tokens
}
