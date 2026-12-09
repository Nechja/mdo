package ports

import (
	"fmt"

	"mdoffice/internal/core/settings"
	"mdoffice/internal/core/theme"
)

type ConfigWarning struct {
	File string

	Line    int
	Message string
}

func (w ConfigWarning) String() string {
	if w.Line > 0 {
		return fmt.Sprintf("%s:%d: %s", w.File, w.Line, w.Message)
	}
	return fmt.Sprintf("%s: %s", w.File, w.Message)
}

type ConfigStore interface {
	LoadSettings() (settings.Settings, []ConfigWarning)

	SaveSettings(s settings.Settings) error

	LoadThemes() ([]theme.Definition, []ConfigWarning)
	SaveTheme(def theme.Definition) error

	LoadDictionary() ([]string, error)
	AddDictionaryWord(word string) error
	RemoveDictionaryWord(word string) error

	LoadSession() (settings.Session, []ConfigWarning)
	SaveSession(s settings.Session) error
}
