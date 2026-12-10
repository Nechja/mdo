package export

import (
	"strings"

	"mdoffice/internal/core/locale"
	"mdoffice/internal/core/mdlink"
)

const optionLanguage = "language"

var contentsTitles = map[string]string{
	"en": "Contents",
	"fr": "Table des matières",
	"de": "Inhalt",
	"es": "Índice",
	"it": "Indice",
	"pt": "Índice",
	"nl": "Inhoud",
}

func contentsTitle(lang string) string {
	base, _, _ := strings.Cut(strings.ReplaceAll(lang, "_", "-"), "-")
	if title, ok := contentsTitles[strings.ToLower(base)]; ok {
		return title
	}
	return contentsTitles["en"]
}

func (d *document) language() string {
	if d.lang == "" {
		return "en"
	}
	return d.lang
}

func frontMatterLanguage(fm mdlink.FrontMatter) string {
	for _, key := range []string{"lang", "language"} {
		if values := fm.Fields[key]; len(values) > 0 {
			if tag := languageTag(values[0]); tag != "" {
				return tag
			}
		}
	}
	return ""
}

func languageTag(value string) string {
	value = strings.Trim(strings.TrimSpace(value), `"'`)
	for _, r := range value {
		if !(r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '-' || r == '_') {
			return ""
		}
	}
	return strings.ReplaceAll(value, "_", "-")
}

func (p *Plugin) defaultLanguage() string {
	if tag := languageTag(p.stringOption(optionLanguage, "")); tag != "" {
		return tag
	}
	return locale.FromEnv(p.h.Getenv, "LC_MESSAGES").Language
}
