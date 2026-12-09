package ui

import (
	"path/filepath"
	"strings"
	"unicode"
)

var docsFolders = map[string]bool{
	"docs": true, "doc": true, "documentation": true, "adr": true, "adrs": true, "decisions": true,
	"rfc": true, "rfcs": true, "design": true, "notes": true, "wiki": true,
}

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
		rel := filepath.ToSlash(m.workspace.Rel(dir))
		return rel, docsFolder(rel)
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

func nameLikeSiblings(title string, siblings []string) string {
	if len(siblings) == 0 || !allSiblings(siblings, func(s string) bool { return !strings.ContainsRune(s, ' ') }) {
		return title
	}
	words := nameWords(title)
	if allSiblings(siblings, startsNumbered) {
		for i, w := range words {
			if startsNumbered(w) {
				words = words[i:]
				break
			}
		}
	}
	sep := "-"
	if allSiblings(siblings, func(s string) bool { return strings.ContainsRune(s, '_') && !strings.ContainsRune(s, '-') }) {
		sep = "_"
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
