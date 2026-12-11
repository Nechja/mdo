package doclang

import (
	"strings"

	"mdoffice/internal/core/locale"
	"mdoffice/internal/core/mdlink"
)

func Tag(value string) string {
	value = strings.Trim(strings.TrimSpace(value), `"'`)
	for _, r := range value {
		if !(r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '-' || r == '_') {
			return ""
		}
	}
	return strings.ReplaceAll(value, "_", "-")
}

func OfFrontMatter(fm mdlink.FrontMatter) string {
	for _, key := range []string{"lang", "language"} {
		if values := fm.Fields[key]; len(values) > 0 {
			if tag := Tag(values[0]); tag != "" {
				return tag
			}
		}
	}
	return ""
}

func OfText(text string) string {
	if fm, ok := mdlink.ParseFrontMatter(text); ok && fm.Present {
		return OfFrontMatter(fm)
	}
	return ""
}

func Resolve(document, folder string, getenv func(string) string) string {
	if tag := Tag(document); tag != "" {
		return tag
	}
	if tag := Tag(folder); tag != "" {
		return tag
	}
	if getenv == nil {
		return ""
	}
	return locale.FromEnv(getenv, "LC_MESSAGES").Language
}

func Base(tag string) string {
	base, _, _ := strings.Cut(strings.ReplaceAll(tag, "_", "-"), "-")
	return strings.ToLower(base)
}

func Pick(table map[string]string, tag string) string {
	if word, ok := table[Base(tag)]; ok {
		return word
	}
	return table["en"]
}
