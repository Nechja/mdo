package slide

import (
	"slices"
	"strings"
)

type speakerLead int

const (
	leadNone speakerLead = iota
	leadNotes
	leadNote
	leadSay
)

var (
	notesWords = []string{"notes", "speaker notes", "notizen", "sprechernotizen", "notas", "notities", "appunti", "anotaciones", "notes de l'orateur"}
	noteWords  = []string{"note", "notiz", "nota", "notitie"}
	sayWords   = []string{"say", "sagen", "sag", "dire", "dis", "decir", "di", "dizer", "diga", "zeggen", "zeg", "dì"}
)

func leadOf(line string) (speakerLead, string) {
	word, rest, ok := strings.Cut(strings.TrimSpace(line), ":")
	if !ok || strings.TrimSpace(word) != word {
		return leadNone, ""
	}
	word = strings.ToLower(word)
	rest = strings.TrimSpace(rest)
	switch {
	case slices.Contains(notesWords, word):
		return leadNotes, rest
	case slices.Contains(noteWords, word):
		return leadNote, rest
	case slices.Contains(sayWords, word):
		return leadSay, rest
	}
	return leadNone, ""
}

func NotesDirective(key string) bool {
	return key == "speaker" || slices.Contains(notesWords, key) || slices.Contains(noteWords, key)
}

func SpokenLine(line string) (string, bool) {
	lead, rest := leadOf(line)
	return rest, lead != leadNone && rest != ""
}
