package spell

import (
	"strings"

	"mdoffice/internal/core/locale"
)

var britishTerritories = map[string]bool{
	"GB": true, "UK": true, "IE": true, "AU": true, "NZ": true, "ZA": true, "IN": true, "SG": true, "HK": true, "MT": true,
}

func LocaleLanguage(getenv func(string) string) Language {
	return languageOfLocale(locale.FromEnv(getenv, "LC_MESSAGES"))
}

func languageOfLocale(l locale.Locale) Language {
	if l.Language != "" && l.Language != "en" {
		return Language(l.String())
	}
	switch {
	case l.Territory == "US":
		return EnUS
	case britishTerritories[l.Territory]:
		return EnGB
	}
	return En
}

func (l Language) Base() string {
	base, _, _ := strings.Cut(strings.ReplaceAll(string(l), "-", "_"), "_")
	return strings.ToLower(base)
}

func (l Language) English() bool { return l.Base() == "en" }

var languageNames = map[string]string{
	"af": "Afrikaans", "ar": "Arabic", "bg": "Bulgarian", "ca": "Catalan", "cs": "Czech", "cy": "Welsh",
	"da": "Danish", "de": "German", "el": "Greek", "eo": "Esperanto", "es": "Spanish", "et": "Estonian",
	"eu": "Basque", "fa": "Persian", "fi": "Finnish", "fr": "French", "ga": "Irish", "gl": "Galician",
	"he": "Hebrew", "hi": "Hindi", "hr": "Croatian", "hu": "Hungarian", "id": "Indonesian", "is": "Icelandic",
	"it": "Italian", "ja": "Japanese", "ko": "Korean", "lt": "Lithuanian", "lv": "Latvian", "nb": "Norwegian",
	"nl": "Dutch", "nn": "Norwegian", "no": "Norwegian", "pl": "Polish", "pt": "Portuguese", "ro": "Romanian",
	"ru": "Russian", "sk": "Slovak", "sl": "Slovenian", "sr": "Serbian", "sv": "Swedish", "tr": "Turkish",
	"uk": "Ukrainian", "vi": "Vietnamese", "zh": "Chinese",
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
	if name, ok := languageNames[l.Base()]; ok {
		return name
	}
	return string(l)
}

func AutomaticLabel(getenv func(string) string) string {
	lang := LocaleLanguage(getenv)
	switch {
	case lang.English() || registry[lang].lists != nil:
		return "Automatic · " + LanguageName(lang)
	case HasDictionary(lang):
		return "Automatic · " + LanguageName(lang) + " (system dictionary)"
	}
	return "Automatic · " + LanguageName(lang) + " (no dictionary, spelling off)"
}
