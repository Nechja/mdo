package spell

import (
	"strings"
	"unicode"
	"unicode/utf8"
)

func titleWords(titles []string) []string {
	seen := map[string]bool{}
	var words []string
	for _, title := range titles {
		for _, word := range strings.FieldsFunc(title, func(r rune) bool { return !unicode.IsLetter(r) && r != '\'' && r != '’' }) {
			word = strings.Trim(word, "'’")
			if utf8.RuneCountInString(word) >= 2 && !seen[word] {
				seen[word] = true
				words = append(words, word)
			}
		}
	}
	return words
}

func (p *Plugin) learnTitles() {
	notes := p.h.Vault().Notes()
	titles := make([]string, len(notes))
	for i, n := range notes {
		titles[i] = n.Title
	}
	if p.checker.SetKnown(titleWords(titles)) && p.loaded {
		p.invalidateAll()
	}
}
