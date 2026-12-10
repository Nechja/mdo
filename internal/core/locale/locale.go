package locale

import "strings"

type Locale struct {
	Language  string
	Territory string
}

func Parse(value string) Locale {
	name, _, _ := strings.Cut(value, ".")
	name, _, _ = strings.Cut(name, "@")
	lang, territory, _ := strings.Cut(strings.ReplaceAll(name, "-", "_"), "_")
	lang = strings.ToLower(lang)
	if lang == "c" || lang == "posix" {
		return Locale{}
	}
	return Locale{Language: lang, Territory: strings.ToUpper(territory)}
}

func FromEnv(getenv func(string) string, category string) Locale {
	for _, key := range []string{"LC_ALL", category, "LANG"} {
		if key == "" {
			continue
		}
		if value := getenv(key); value != "" {
			return Parse(value)
		}
	}
	return Locale{}
}

func (l Locale) String() string {
	if l.Territory == "" {
		return l.Language
	}
	return l.Language + "_" + l.Territory
}
