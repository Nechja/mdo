package core

import (
	"cmp"
	"path/filepath"
	"slices"
	"strings"

	"mdoffice/internal/core/filename"
	"mdoffice/internal/core/markdown"
	"mdoffice/internal/core/settings"
	"mdoffice/internal/plugin"
)

const (
	newCommand      = "file.new"
	newNoteCommand  = "file.new-note"
	newCodeCommand  = "file.new-code"
	favouriteBoost  = 2
	folderLangBoost = 3
)

var favouriteLanguages = []string{"Go", "Bash"}

func (p *Plugin) registerNewCommands() {
	p.h.AddCommand(plugin.Command{
		ID: newCommand, Title: "New File", Category: "File", Keys: []string{"ctrl+n"},
		Keywords: []string{"blank", "document", "memo", "letter", "note", "new note", "page", "spec", "create file", "add file"}, Run: p.newFile,
	})
	p.h.AddCommand(plugin.Command{
		ID: newNoteCommand, Title: "New Note", Category: "File", Enabled: p.h.CodeProject,
		Keywords: []string{"blank", "document", "memo", "note", "page"}, Run: p.newNote,
	})
	p.h.AddCommand(plugin.Command{
		ID: newCodeCommand, Title: "New Code File…", Category: "File",
		Keywords: []string{"new code", "code file", "script", "new go", "new shell", "source file", "language"},
		Run:      p.pickCodeLanguage,
	})
}

func (p *Plugin) newFile() {
	if p.h.CodeProject() {
		p.newFilePrompt()
		return
	}
	p.newNote()
}

func (p *Plugin) newNote() { p.h.NewDocument("") }

func (p *Plugin) newFilePrompt() {
	p.h.Prompt(plugin.PromptOptions{
		Title:       "New File",
		Label:       "Name with extension. Tab completes folders.",
		Placeholder: "cmd/tool/main.go",
		Validate:    p.newFileProblem,
		Complete:    p.completePath,
		OnAccept: func(value string) {
			if p.newFileProblem(value) != "" {
				return
			}
			target := p.absolute(strings.TrimSpace(value))
			if err := p.h.CreateNote(target, nil); err != nil {
				p.fail("New File", err)
				return
			}
			_, err := p.h.OpenDocument(target)
			p.fail("Open", err)
		},
	})
}

func (p *Plugin) newFileProblem(value string) string {
	if problem := requireName(value); problem != "" {
		return problem
	}
	value = strings.TrimSpace(value)
	target := p.absolute(value)
	if rel := p.h.RelPath(target); filepath.IsAbs(rel) || rel == "." || strings.HasPrefix(filepath.ToSlash(rel), "../") {
		return "Outside this folder"
	}
	if problem := filename.Unportable(filepath.Base(target), "file"); problem != "" {
		return problem
	}
	if _, err := p.h.FS().Stat(target); err == nil {
		return "Already exists"
	}
	return ""
}

func (p *Plugin) pickCodeLanguage() {
	langs := codeLanguages(markdown.Languages(), p.folderLanguages())
	items := make([]plugin.PickItem, len(langs))
	for i, lang := range langs {
		items[i] = codeLanguageItem(lang.name, lang.boost)
	}
	p.h.Pick(plugin.PickOptions{
		Title: "New Code File", Placeholder: "Language", Items: items,
		OnAccept: func(item plugin.PickItem) {
			d := p.h.NewDocument("")
			if s, ok := d.(languageSetter); ok {
				s.SetLanguage(item.Data.(string))
			} else {
				d.Markdown().SetLanguage(item.Data.(string))
			}
			p.h.Redraw()
		},
	})
}

func codeLanguageItem(lang string, boost int) plugin.PickItem {
	label := markdown.LanguageLabel(lang)
	filter := label + " " + strings.Join(markdown.Aliases(lang), " ")
	if ext := markdown.Extension(lang); ext != "" {
		filter += " " + ext
	}
	return plugin.PickItem{Label: label, Hint: markdown.Extension(lang), FilterText: filter, Boost: boost, Data: lang}
}

func (p *Plugin) folderLanguages() map[string]int {
	if !p.h.CodeProject() {
		return nil
	}
	counts := map[string]int{}
	for _, file := range p.h.Files() {
		if !settings.SourceFile(file) {
			continue
		}
		if lang := markdown.DetectLanguage(file, ""); lang != markdown.LanguageMarkdown && lang != markdown.LanguageText {
			counts[lang]++
		}
	}
	return counts
}

type rankedLanguage struct {
	name  string
	boost int
}

func codeLanguages(all []string, folder map[string]int) []rankedLanguage {
	var mine []string
	for lang := range folder {
		mine = append(mine, lang)
	}
	slices.SortFunc(mine, func(a, b string) int {
		return cmp.Or(cmp.Compare(folder[b], folder[a]), cmp.Compare(strings.ToLower(a), strings.ToLower(b)))
	})
	out := make([]rankedLanguage, 0, len(all)+1)
	seen := map[string]bool{}
	add := func(lang string, boost int) {
		if !seen[lang] {
			seen[lang] = true
			out = append(out, rankedLanguage{lang, boost})
		}
	}
	for _, lang := range mine {
		add(lang, folderLangBoost)
	}
	for _, lang := range favouriteLanguages {
		add(lang, favouriteBoost)
	}
	rest := append(slices.Clone(all), markdown.LanguageText)
	slices.SortStableFunc(rest, func(a, b string) int {
		return cmp.Compare(strings.ToLower(markdown.LanguageLabel(a)), strings.ToLower(markdown.LanguageLabel(b)))
	})
	for _, lang := range rest {
		add(lang, 0)
	}
	return out
}
