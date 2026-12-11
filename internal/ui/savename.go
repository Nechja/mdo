package ui

import (
	"path/filepath"
	"strings"
	"unicode"

	"mdoffice/internal/core/buffer"
	"mdoffice/internal/core/filename"
	"mdoffice/internal/core/markdown"
)

const (
	suggestedNameRunes = 60
	suggestedNameScan  = 200
)

func suggestedFileName(buf *buffer.Buffer, fallback string) string {
	inFrontMatter := false
	for i := 0; i < buf.LineCount() && i < suggestedNameScan; i++ {
		line := strings.TrimSpace(buf.Line(i))
		if i == 0 && line == "---" {
			inFrontMatter = true
			continue
		}
		if inFrontMatter {
			inFrontMatter = line != "---" && line != "..."
			continue
		}
		if name, ok := contentKindName(line); ok {
			return name
		}
		if name := fileNameFromLine(line); name != "" && filename.Unportable(name+".md", "file") == "" {
			return name
		}
	}
	return fallback
}

var fencedKindNames = map[string]string{"pixels": "Picture", "mermaid": "Diagram"}

func contentKindName(line string) (string, bool) {
	if strings.HasPrefix(line, "|") {
		return "Spreadsheet", true
	}
	if info, ok := strings.CutPrefix(line, "```"); ok {
		name, known := fencedKindNames[strings.ToLower(strings.TrimSpace(info))]
		return name, known
	}
	return "", false
}

func fileNameFromLine(line string) string {
	line = strings.TrimLeft(line, "#>-*+ \t")
	var b strings.Builder
	space := false
	for _, r := range line {
		switch {
		case strings.ContainsRune(`/\:*?"<>|`+"`[]{}#^~", r), unicode.IsControl(r):
			space = b.Len() > 0
		case unicode.IsSpace(r), r == '_':
			space = b.Len() > 0
		default:
			if space {
				b.WriteByte(' ')
				space = false
			}
			b.WriteRune(r)
		}
	}
	return trimName(b.String())
}

func trimName(name string) string {
	runes := []rune(name)
	if len(runes) > suggestedNameRunes {
		cut := runes[:suggestedNameRunes]
		if i := strings.LastIndexByte(string(cut), ' '); i > suggestedNameRunes/2 {
			name = string(cut)[:i]
		} else {
			name = string(cut)
		}
	}
	return strings.TrimRight(strings.TrimLeft(name, ". "), ". ")
}

func saveExtension(lang string) string {
	if lang == markdown.LanguageMarkdown {
		return ".md"
	}
	return markdown.Extension(lang)
}

func sourceCode(lang string) bool {
	switch lang {
	case markdown.LanguageMarkdown, markdown.LanguageText, markdown.LanguageMarkdownSource:
		return false
	}
	return true
}

func withExtension(name, ext string) string {
	if ext == "" || hasExtension(name) {
		return name
	}
	return name + ext
}

func hasExtension(name string) bool {
	ext := strings.TrimPrefix(filepath.Ext(name), ".")
	letters := 0
	for _, r := range ext {
		switch {
		case unicode.IsLetter(r):
			letters++
		case !unicode.IsDigit(r):
			return false
		}
	}
	return letters > 0
}
