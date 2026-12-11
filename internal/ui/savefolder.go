package ui

import (
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"
)

var docsFolders = map[string]bool{
	"docs": true, "doc": true, "documentation": true, "adr": true, "adrs": true, "decisions": true,
	"rfc": true, "rfcs": true, "design": true, "notes": true, "wiki": true,
}

var (
	docsTops      = []string{"docs", "doc", "documentation"}
	decisionHomes = []string{"adr", "adrs", "decisions", "architecture/decisions", "rfc", "rfcs"}
)

func docsHomes() []string {
	homes := slices.Clone(docsTops)
	for _, top := range docsTops {
		for _, sub := range decisionHomes {
			homes = append(homes, top+"/"+sub)
		}
	}
	return append(homes, decisionHomes...)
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
		if rel := filepath.ToSlash(m.workspace.Rel(dir)); docsFolder(rel) {
			return rel, true
		}
	}
	return docsHome(m.siblingNames)
}

func docsHome(siblingsOf func(rel string) []string) (string, bool) {
	best, bestDepth, numbered := "", -1, false
	for _, rel := range docsHomes() {
		names := withoutGuides(siblingsOf(rel))
		if len(names) == 0 {
			continue
		}
		_, isNumbered := numbering(names)
		depth := strings.Count(rel, "/")
		if best == "" || isNumbered && (!numbered || depth > bestDepth) {
			best, bestDepth, numbered = rel, depth, isNumbered
		}
	}
	if best == "" {
		for _, rel := range docsHomes() {
			if len(siblingsOf(rel)) > 0 {
				return rel, true
			}
		}
	}
	return best, best != ""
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
	if m.rootNoun() != "project" {
		return "", false
	}
	rel, ok := m.docsFolderNearby(t)
	if !ok {
		return "", false
	}
	return rel + "/" + nameLikeSiblings(title, m.siblingNames(rel), m.now()), true
}

func (m *Model) rememberSaveFolder(path string) {
	rel := filepath.ToSlash(m.workspace.Rel(filepath.Dir(path)))
	if rel == "." || strings.HasPrefix(rel, "..") || filepath.IsAbs(rel) {
		rel = ""
	}
	m.lastSaveFolder = rel
}

func (m *Model) lastFolderSaveName(title string) (string, bool) {
	rel := m.lastSaveFolder
	if rel == "" {
		return "", false
	}
	if info, err := m.opts.FS.Stat(m.absPath(rel)); err != nil || !info.IsDir() {
		return "", false
	}
	return rel + "/" + nameLikeSiblings(title, m.siblingNames(rel), m.now()), true
}

var folderGuides = map[string]bool{"readme": true, "index": true}

func withoutGuides(names []string) []string {
	return slices.DeleteFunc(slices.Clone(names), func(s string) bool { return folderGuides[strings.ToLower(s)] })
}

func nameLikeSiblings(title string, siblings []string, today time.Time) string {
	siblings = withoutGuides(siblings)
	scheme, numbered := numbering(siblings)
	styled := siblings
	if numbered {
		styled = scheme.rests
	}
	if len(siblings) == 0 || !allSiblings(siblings, func(s string) bool { return !strings.ContainsRune(s, ' ') }) {
		return title
	}
	words := nameWords(title)
	sep := "-"
	if numbered && scheme.sep != "" {
		sep = scheme.sep
	} else if allSiblings(styled, func(s string) bool { return strings.ContainsRune(s, '_') && !strings.ContainsRune(s, '-') }) {
		sep = "_"
	}
	name := ""
	switch {
	case numbered && scheme.date != "":
		if layoutPrefix(strings.Join(words, scheme.dateSep()), scheme.date) == "" {
			name = today.Format(scheme.date)
		}
	case numbered:
		words = withoutDecisionPrefix(nameWords(withoutOrdinal(title)))
		name = scheme.prefix + scheme.next()
	}
	if len(words) > 0 {
		rest := strings.Join(words, sep)
		if allSiblings(styled, func(s string) bool { return s == strings.ToLower(s) }) {
			rest = strings.ToLower(rest)
		}
		name = strings.TrimPrefix(name+sep+rest, sep)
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

func nameWords(title string) []string {
	return strings.FieldsFunc(title, func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) })
}

func withoutDecisionPrefix(words []string) []string {
	if len(words) > 1 && (strings.EqualFold(words[0], "adr") || strings.EqualFold(words[0], "rfc")) {
		words = words[1:]
		if len(words) > 1 && allDigits(words[0]) {
			words = words[1:]
		}
	}
	return words
}

func withoutOrdinal(title string) string {
	trimmed := strings.TrimSpace(title)
	rest := strings.TrimLeftFunc(trimmed, unicode.IsDigit)
	if rest == trimmed || len(rest) < 2 || !strings.ContainsRune(".:)", rune(rest[0])) || rest[1] != ' ' {
		return title
	}
	return rest[2:]
}

func allDigits(s string) bool {
	return s != "" && strings.TrimLeftFunc(s, unicode.IsDigit) == ""
}

var dateShapes = []string{"2006-01-02", "2006_01_02", "2006.01.02", "20060102", "2006-01", "2006_01", "2006"}

func layoutPrefix(name, layout string) string {
	if len(name) < len(layout) || len(name) > len(layout) && unicode.IsDigit(rune(name[len(layout)])) {
		return ""
	}
	at, err := time.Parse(layout, name[:len(layout)])
	if err != nil || at.Year() < 1900 || at.Year() > 2199 {
		return ""
	}
	return name[:len(layout)]
}

type sequence struct {
	date    string
	prefix  string
	sep     string
	numbers []int
	width   int
	padded  bool
	rests   []string
}

func (s sequence) dateSep() string {
	if strings.ContainsAny(s.date, "_") {
		return "_"
	}
	if strings.Contains(s.date, ".") {
		return "."
	}
	return "-"
}

func (s sequence) next() string {
	number := strconv.Itoa(slices.Max(s.numbers) + 1)
	if s.padded {
		number = strings.Repeat("0", max(0, s.width-len(number))) + number
	}
	return number
}

func numbering(siblings []string) (sequence, bool) {
	for _, layout := range dateShapes {
		var seq sequence
		seq.date = layout
		for _, name := range siblings {
			if p := layoutPrefix(name, layout); p != "" {
				seq.rests = append(seq.rests, strings.TrimLeft(name[len(p):], "-_. "))
				seq.sep = separatorAfter(name[len(p):], seq.sep)
			}
		}
		if mostly(len(seq.rests), len(siblings)) {
			return seq, true
		}
	}
	var seq sequence
	widths := map[int]bool{}
	for _, name := range siblings {
		prefix, digits, rest, ok := numberedName(name)
		if !ok || len(seq.numbers) > 0 && !strings.EqualFold(prefix, seq.prefix) {
			continue
		}
		n, _ := strconv.Atoi(digits)
		seq.prefix, seq.numbers, seq.rests = prefix, append(seq.numbers, n), append(seq.rests, strings.TrimLeft(rest, "-_ "))
		seq.sep = separatorAfter(rest, seq.sep)
		widths[len(digits)] = true
		seq.width = max(seq.width, len(digits))
		seq.padded = seq.padded || len(digits) > 1 && digits[0] == '0'
	}
	if !mostly(len(seq.numbers), len(siblings)) || len(widths) > 1 && seq.padded || !contiguous(seq.numbers) {
		return sequence{}, false
	}
	return seq, true
}

func numberedName(name string) (prefix, digits, rest string, ok bool) {
	letters := strings.TrimLeftFunc(name, unicode.IsLetter)
	if letters != name {
		if letters == "" || letters[0] != '-' && letters[0] != '_' {
			return "", "", "", false
		}
		prefix, letters = name[:len(name)-len(letters)+1], letters[1:]
	}
	rest = strings.TrimLeftFunc(letters, unicode.IsDigit)
	digits = letters[:len(letters)-len(rest)]
	if digits == "" || len(digits) > 4 || rest != "" && rest[0] != '-' && rest[0] != '_' && rest[0] != ' ' {
		return "", "", "", false
	}
	return prefix, digits, rest, true
}

func separatorAfter(rest, seen string) string {
	if seen == "" && rest != "" && (rest[0] == '-' || rest[0] == '_') {
		return rest[:1]
	}
	return seen
}

func mostly(matching, all int) bool {
	return matching > 0 && matching*2 >= all
}

func contiguous(numbers []int) bool {
	sorted := slices.Compact(slices.Sorted(slices.Values(numbers)))
	return len(sorted) > 0 && sorted[len(sorted)-1]-sorted[0] == len(sorted)-1
}
