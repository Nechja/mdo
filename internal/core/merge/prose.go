package merge

import (
	"regexp"
	"strings"

	"mdoffice/internal/core/markdown"
)

var (
	call       = regexp.MustCompile(`[\w\]]\(.*\)\s*[;,]?$`)
	codeTokens = []string{"${", "=>", "&&", "||", "==", "!=", ":=", "->", "::", "/*", "*/"}
	listItem   = regexp.MustCompile(`^\s*([-*+]|\d+[.)])\s`)
)

func ProseLines(lines []string) []bool {
	out := make([]bool, len(lines))
	front := len(lines) > 0 && strings.TrimSpace(lines[0]) == "---"
	fence := ""
	for i, line := range lines {
		t := strings.TrimSpace(line)
		switch {
		case front:
			if i > 0 && (t == "---" || t == "...") {
				front = false
			}
		case fence != "":
			if strings.HasPrefix(t, fence) {
				fence = ""
			}
		case strings.HasPrefix(t, "```"), strings.HasPrefix(t, "~~~"):
			fence = t[:3]
		default:
			out[i] = Prose(line)
		}
	}
	return out
}

func Prose(line string) bool {
	t := strings.TrimSpace(line)
	if t == "" || strings.HasPrefix(t, "|") || strings.HasPrefix(t, "<") || strings.HasPrefix(t, "```") || strings.HasPrefix(t, "~~~") {
		return false
	}
	if (strings.HasPrefix(line, "    ") || strings.HasPrefix(line, "\t")) && !listItem.MatchString(line) {
		return false
	}
	if strings.HasSuffix(t, ";") || strings.HasSuffix(t, "{") || strings.HasSuffix(t, "}") || call.MatchString(t) {
		return false
	}
	for _, tok := range codeTokens {
		if strings.Contains(t, tok) {
			return false
		}
	}
	return true
}

func allProse(lines []string) bool {
	for _, l := range lines {
		if !Prose(l) {
			return false
		}
	}
	return true
}

func allTrue(mask []bool) bool {
	for _, b := range mask {
		if !b {
			return false
		}
	}
	return true
}

func allItems(lines []string) bool {
	for _, l := range lines {
		if !listItem.MatchString(l) && !strings.HasPrefix(strings.TrimSpace(l), "|") {
			return false
		}
	}
	return len(lines) > 0
}

func ProseLanguage(lang, path string) bool {
	if lang == markdown.LanguageMarkdown {
		return true
	}
	if lang != markdown.LanguageText {
		return false
	}
	lower := strings.ToLower(path)
	return strings.HasSuffix(lower, ".txt") || strings.HasSuffix(lower, ".text") || !strings.Contains(lower[strings.LastIndexAny(lower, `/\`)+1:], ".")
}
