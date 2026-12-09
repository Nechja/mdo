package spell

import "strings"

var britishTerritories = map[string]bool{
	"GB": true, "UK": true, "IE": true, "AU": true, "NZ": true, "ZA": true, "IN": true, "SG": true, "HK": true, "MT": true,
}

func LocaleLanguage(getenv func(string) string) Language {
	for _, name := range []string{"LC_ALL", "LC_MESSAGES", "LANG"} {
		if value := getenv(name); value != "" {
			return languageOfLocale(value)
		}
	}
	return En
}

func languageOfLocale(locale string) Language {
	locale = strings.SplitN(strings.SplitN(locale, ".", 2)[0], "@", 2)[0]
	lang, territory, _ := strings.Cut(strings.ReplaceAll(locale, "-", "_"), "_")
	if !strings.EqualFold(lang, "en") {
		return En
	}
	switch territory = strings.ToUpper(territory); {
	case territory == "US":
		return EnUS
	case britishTerritories[territory]:
		return EnGB
	}
	return En
}

func LanguageName(l Language) string {
	switch l {
	case EnGB:
		return "English (UK)"
	case EnUS:
		return "English (US)"
	case En:
		return "English (US and UK)"
	}
	return string(l)
}
