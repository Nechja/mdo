package notetmpl

import (
	"path"
	"slices"
	"strings"
	"unicode"
)

const sampled = 20

func HasFields(text string) bool {
	for {
		open := strings.Index(text, "{{")
		if open < 0 {
			return false
		}
		end := strings.Index(text[open+2:], "}}")
		if end < 0 {
			return false
		}
		name, _, _ := strings.Cut(strings.TrimSpace(text[open+2:open+2+end]), ":")
		if fieldName(strings.TrimSpace(name)) {
			return true
		}
		text = text[open+4+end:]
	}
}

func fieldName(name string) bool {
	if name == "" {
		return false
	}
	for _, r := range name {
		if !unicode.IsLetter(r) && !unicode.IsDigit(r) && !strings.ContainsRune("_- ", r) {
			return false
		}
	}
	return true
}

func TemplateFolder(notes []string, preferred string, read func(rel string) (string, bool)) (string, bool) {
	byFolder := map[string][]string{}
	for _, rel := range notes {
		top, name, nested := strings.Cut(rel, "/")
		if !nested || strings.Contains(name, "/") || strings.HasPrefix(top, ".") || !strings.EqualFold(path.Ext(name), ".md") {
			continue
		}
		byFolder[top] = append(byFolder[top], rel)
	}
	folders := make([]string, 0, len(byFolder))
	for top := range byFolder {
		folders = append(folders, top)
	}
	slices.Sort(folders)
	for _, top := range folders {
		if strings.EqualFold(top, preferred) {
			return top, true
		}
	}
	for _, top := range folders {
		files := byFolder[top]
		slices.Sort(files)
		seen, with, sample := 0, 0, files[:min(len(files), sampled)]
		for _, rel := range sample {
			if (seen-with)*2 > len(sample) {
				break
			}
			if text, ok := read(rel); ok {
				seen++
				if HasFields(text) {
					with++
				}
			}
		}
		if with > 0 && with*2 >= seen {
			return top, true
		}
	}
	return "", false
}
