package export

import (
	"regexp"
	"strconv"
	"strings"

	"mdoffice/internal/core/doclang"
)

var (
	figureLine  = regexp.MustCompile(`^ {0,3}!\[([^\]]*)\]\(([^)]*)\)\{#(fig:[\p{L}\p{N}_.:\-]+)\}[ \t]*$`)
	figureRef   = regexp.MustCompile(`\[@(fig:[\p{L}\p{N}_.:\-]+)\]`)
	figureLabel = regexp.MustCompile(`\)\{#fig:[\p{L}\p{N}_.:\-]+\}`)
)

var figureWords = map[string]string{
	"en": "Figure", "de": "Abbildung", "fr": "Figure", "es": "Figura", "it": "Figura", "pt": "Figura", "nl": "Figuur",
}

func figureWord(lang string) string { return doclang.Pick(figureWords, lang) }

func figureID(label string) string { return strings.ReplaceAll(label, ":", "-") }

func scanFigures(lines []string) map[string]int {
	numbers := map[string]int{}
	for i := 0; i < len(lines); i++ {
		if f, ok := openFence(lines[i]); ok {
			i, _ = fenceEnd(lines, i, f)
			continue
		}
		if m := figureLine.FindStringSubmatch(lines[i]); m != nil {
			if _, dup := numbers[m[3]]; !dup {
				numbers[m[3]] = len(numbers) + 1
			}
		}
	}
	return numbers
}

func (p *parser) figureName(label string) (string, bool) {
	n, ok := p.figures[label]
	if !ok {
		return "", false
	}
	return p.figureWord + " " + strconv.Itoa(n), true
}

func (p *parser) withFigureRefs(s string) string {
	if !strings.Contains(s, "fig:") {
		return s
	}
	s = figureRef.ReplaceAllStringFunc(s, func(match string) string {
		label := match[2 : len(match)-1]
		if name, ok := p.figureName(label); ok {
			return "[" + name + "](#" + figureID(label) + ")"
		}
		return match
	})
	return figureLabel.ReplaceAllString(s, ")")
}

func (p *parser) figure(lines []string, i int) (node, bool) {
	m := figureLine.FindStringSubmatch(lines[i])
	if m == nil || i+1 < len(lines) && !isBlank(lines[i+1]) {
		return node{}, false
	}
	name, _ := p.figureName(m[3])
	return node{kind: nodeFigure, id: figureID(m[3]), text: p.inline("![" + m[1] + "](" + m[2] + ")"), caption: p.inline(m[1]), callout: name}, true
}
