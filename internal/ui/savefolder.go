package ui

import (
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"unicode"
)

var docsFolders = map[string]bool{
	"docs": true, "doc": true, "documentation": true, "adr": true, "adrs": true, "decisions": true,
	"rfc": true, "rfcs": true, "design": true, "notes": true, "wiki": true,
}

var docsHomes = []string{"docs", "doc", "documentation", "docs/adr", "docs/adrs", "docs/decisions", "adr", "adrs", "decisions", "rfcs"}

func docsFolder(rel string) bool {
	if rel == "" || rel == "." || strings.HasPrefix(rel, "..") {
		return false
	}
	for _, part := range strings.Split(filepath.ToSlash(rel), "/") {
		if docsFolders[strings.ToLower(part)] {
			return true
		}
	}
	return false
}

func (m *Model) docsFolderNearby(t *tab) (string, bool) {
	for _, other := range m.recentTabs {
		if other == t || other.welcome || other.doc.Untitled() || other.doc.Virtual() != "" || m.tabPosition(other) < 0 {
			continue
		}
		dir := filepath.Dir(other.doc.Path())
		if rel := filepath.ToSlash(m.workspace.Rel(dir)); docsFolder(rel) {
			return rel, true
		}
	}
	for _, rel := range docsHomes {
		if len(m.siblingNames(rel)) > 0 {
			return rel, true
		}
	}
	return "", false
}

func (m *Model) siblingNames(rel string) []string {
	entries, err := m.workspace.List(m.absPath(rel))
	if err != nil {
		return nil
	}
	var names []string
	for _, e := range entries {
		if !e.IsDir && strings.EqualFold(filepath.Ext(e.Name), ".md") {
			names = append(names, strings.TrimSuffix(e.Name, filepath.Ext(e.Name)))
		}
	}
	return names
}

func (m *Model) docsSaveName(t *tab, title string) (string, bool) {
	if m.rootNoun(t) != "project" {
		return "", false
	}
	rel, ok := m.docsFolderNearby(t)
	if !ok {
		return "", false
	}
	return rel + "/" + nameLikeSiblings(title, m.siblingNames(rel)), true
}

var folderGuides = map[string]bool{"readme": true, "index": true, "template": true}

func nameLikeSiblings(title string, siblings []string) string {
	siblings = slices.DeleteFunc(slices.Clone(siblings), func(s string) bool { return folderGuides[strings.ToLower(s)] })
	if len(siblings) == 0 || !allSiblings(siblings, func(s string) bool { return !strings.ContainsRune(s, ' ') }) {
		return title
	}
	words := nameWords(title)
	numbered := allSiblings(siblings, startsNumbered)
	if numbered {
		words = withoutNumber(words)
	}
	sep := "-"
	if allSiblings(siblings, func(s string) bool { return strings.ContainsRune(s, '_') && !strings.ContainsRune(s, '-') }) {
		sep = "_"
	}
	if numbered {
		words = append([]string{nextNumber(siblings)}, words...)
	}
	name := strings.Join(words, sep)
	if allSiblings(siblings, func(s string) bool { return s == strings.ToLower(s) }) {
		name = strings.ToLower(name)
	}
	return name
}

func allSiblings(names []string, ok func(string) bool) bool {
	for _, n := range names {
		if !ok(n) {
			return false
		}
	}
	return true
}

func startsNumbered(s string) bool {
	return s != "" && unicode.IsDigit(rune(s[0]))
}

func nameWords(title string) []string {
	return strings.FieldsFunc(title, func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) })
}

func withoutNumber(words []string) []string {
	if len(words) > 1 && (strings.EqualFold(words[0], "adr") || strings.EqualFold(words[0], "rfc")) {
		words = words[1:]
	}
	if len(words) > 1 && allDigits(words[0]) {
		words = words[1:]
	}
	return words
}

func nextNumber(siblings []string) string {
	next, width := 0, 0
	for _, s := range siblings {
		digits := s[:len(s)-len(strings.TrimLeftFunc(s, unicode.IsDigit))]
		n, _ := strconv.Atoi(digits)
		next, width = max(next, n+1), max(width, len(digits))
	}
	number := strconv.Itoa(next)
	return strings.Repeat("0", max(0, width-len(number))) + number
}

func allDigits(s string) bool {
	return s != "" && strings.TrimLeftFunc(s, unicode.IsDigit) == ""
}
