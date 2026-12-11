package core

import (
	"slices"
	"strings"
	"time"
	"unicode"

	"mdoffice/internal/core/fuzzy"
)

const (
	intentBonus     = 512
	intentStep      = 16
	synonymBonus    = intentBonus / 2
	intentMinPrefix = 4
)

var (
	changesIntent = []string{"compare.saved", comparePrevious, "git.compare-branch"}
	versionIntent = []string{comparePrevious, "compare.saved"}
	mergingIntent = []string{"git.conflict-both", "git.abort-merge", "git.commit-merge", "git.conflict-resolve"}
)

var developerIntents = map[string][]string{
	"changes": append([]string{"git.open-changes"}, changesIntent...),
	"history": append([]string{"git.file-history", "git.log"}, versionIntent...),
	"log":     {"git.log", "git.file-history"},
	"search":  {"code.find-in-project", "code.search-project"},
}

type paletteContext struct {
	developer bool
	merging   bool
	git       bool
	now       time.Time
}

func (c paletteContext) intendedCommands(query string, titles []string) []string {
	query = strings.Join(strings.Fields(strings.ToLower(query)), " ")
	switch {
	case query == "merge" && c.merging:
		return mergingIntent
	case c.developer && developerIntents[query] != nil:
		return developerIntents[query]
	case c.dated(query) && !slices.ContainsFunc(titles, func(title string) bool { return hasWords(title, query) }):
		return []string{comparePrevious}
	}
	return nil
}

var versionWords = []string{"compare", "with", "previous", "earlier", "version", "versions", "show", "since", "from"}

func datePart(query string) string {
	return strings.Join(slices.DeleteFunc(strings.Fields(query), func(w string) bool { return slices.Contains(versionWords, w) }), " ")
}

func (c paletteContext) dated(query string) bool {
	_, ok := dateCutoff(datePart(query), c.now)
	return ok
}

func words(text string) []string {
	return strings.FieldsFunc(fuzzy.Fold(strings.ToLower(text)), func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) })
}

func hasWords(title, query string) bool {
	in := words(title)
	for i, n := 1, len(in); i < n; i++ {
		in = append(in, in[i-1]+in[i])
	}
	for _, w := range words(query) {
		if !slices.Contains(in, w) {
			return false
		}
	}
	return true
}

func wordStem(word string) string {
	word = strings.ToLower(word)
	switch {
	case len(word) > 4 && strings.HasSuffix(word, "ies"):
		word = word[:len(word)-3] + "y"
	case len(word) > 4 && (strings.HasSuffix(word, "sses") || strings.HasSuffix(word, "ches") || strings.HasSuffix(word, "shes") || strings.HasSuffix(word, "xes")):
		word = word[:len(word)-2]
	case len(word) > 3 && strings.HasSuffix(word, "s") && !strings.HasSuffix(word, "ss"):
		word = word[:len(word)-1]
	}
	switch {
	case len(word) > 5 && strings.HasSuffix(word, "ing"):
		word = word[:len(word)-3]
	case len(word) > 4 && strings.HasSuffix(word, "ed"):
		word = word[:len(word)-2]
	}
	word = strings.TrimSuffix(word, "e")
	if n := len(word); n > 2 && word[n-1] == word[n-2] && !strings.ContainsRune("aeiou", rune(word[n-1])) {
		word = word[:n-1]
	}
	return word
}

func stems(text string) []string {
	out := words(text)
	for i, w := range out {
		out[i] = wordStem(w)
	}
	return out
}

func meansAll(text string, terms []string) bool {
	have, plurals := stems(text), pluralStems(text)
	for _, term := range terms {
		if !slices.Contains(have, wordStem(term)) && !slices.Contains(plurals, pluralStem(fuzzy.Fold(strings.ToLower(term)))) {
			return false
		}
	}
	return len(terms) > 0
}

var pluralEndings = []string{"en", "e", "n", "s"}

const (
	pluralMinWord = 5
	pluralMinStem = 4
)

func pluralStem(word string) string {
	if len(word) < pluralMinWord {
		return word
	}
	for _, ending := range pluralEndings {
		if strings.HasSuffix(word, ending) {
			if len(word)-len(ending) < pluralMinStem {
				return word
			}
			return word[:len(word)-len(ending)]
		}
	}
	return word
}

func pluralStems(text string) []string {
	out := words(text)
	for i, w := range out {
		out[i] = pluralStem(w)
	}
	return out
}

func wordStarts(text string, terms []string) bool {
	in := words(text)
	for _, term := range terms {
		if !slices.ContainsFunc(in, func(w string) bool { return strings.HasPrefix(w, term) }) {
			return false
		}
	}
	return true
}
