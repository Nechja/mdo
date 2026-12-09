package ui

import (
	"strings"
	"unicode"

	"mdoffice/internal/core/buffer"
	"mdoffice/internal/core/filename"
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
		if name := fileNameFromLine(line); name != "" && filename.Unportable(name+".md", "file") == "" {
			return name
		}
	}
	return fallback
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
