package core

import (
	"path"
	"slices"
	"strings"
	"time"

	"mdoffice/internal/core/buffer"
	"mdoffice/internal/core/notetmpl"
	"mdoffice/internal/core/vault"
	"mdoffice/internal/plugin"
)

func (p *Plugin) templatesFolder() string {
	notes := p.h.Settings().Notes
	root := p.h.VaultRoot()
	if notes.TemplatesFolder == "" {
		if entries, err := p.h.ListDir(root); err == nil {
			for _, e := range entries {
				if e.IsDir && strings.EqualFold(e.Name, notes.TemplatesDir()) {
					return e.Path
				}
			}
		}
	}
	return path.Join(root, notes.TemplatesDir())
}

func (p *Plugin) templateFiles() []string {
	notes := p.h.Settings().Notes
	var files []string
	for _, file := range p.h.Files() {
		if vault.IsNote(file) && notes.InTemplates(p.h.RelPath(file)) {
			files = append(files, file)
		}
	}
	if note := notes.Template; note != "" {
		file := path.Join(p.h.VaultRoot(), note)
		if info, err := p.h.FS().Stat(file); err == nil && !info.IsDir() && !slices.Contains(files, file) {
			files = append(files, file)
		}
	}
	return files
}

func (p *Plugin) newFromTemplate() {
	files := p.templateFiles()
	if len(files) == 0 {
		p.h.Toast(plugin.ToastInfo, "No templates yet. Notes in the "+p.h.RelPath(p.templatesFolder())+"/ folder show up here; Save as Template… adds one.")
		return
	}
	icons := p.h.Icons()
	items := make([]plugin.PickItem, len(files))
	for i, file := range files {
		items[i] = plugin.PickItem{
			Label: templateTitle(file), Detail: p.h.RelPath(file), FilterText: p.h.RelPath(file),
			Icon: icons.ForFile(file), HasIcon: true, Data: file,
		}
	}
	p.h.Pick(plugin.PickOptions{
		Title:       "New from Template",
		Placeholder: "Pick a template",
		Items:       items,
		Preview:     p.previewFile,
		OnAccept:    func(item plugin.PickItem) { p.createFromTemplate(item.Data.(string)) },
	})
}

func templateTitle(file string) string { return strings.TrimSuffix(path.Base(file), path.Ext(file)) }

func (p *Plugin) createFromTemplate(file string) {
	data, err := p.h.FS().ReadFile(file)
	if err != nil {
		p.fail("New from Template", err)
		return
	}
	text := string(data)
	if !notetmpl.Uses(text, "title") {
		p.fillTemplate(text, "")
		return
	}
	p.h.Prompt(plugin.PromptOptions{
		Title:       "New from Template",
		Label:       "Title for the new " + templateTitle(file) + " note.",
		Placeholder: "Title",
		OnAccept:    func(title string) { p.fillTemplate(text, strings.TrimSpace(title)) },
	})
}

func (p *Plugin) fillTemplate(text, title string) {
	content, cursor := notetmpl.Fill(text, notetmpl.Values{Title: title, Now: time.Now(), DateFormat: p.h.Settings().DateFormat})
	d := p.h.NewDocument(content)
	p.h.RevealPosition(d, templateCaret(content, cursor))
}

func templateCaret(content string, cursor int) buffer.Pos {
	lines := strings.Split(content, "\n")
	if cursor >= 0 {
		before := content[:cursor]
		return buffer.Pos{Line: strings.Count(before, "\n"), Col: len(before) - strings.LastIndexByte(before, '\n') - 1}
	}
	inFrontMatter := len(lines) > 0 && strings.TrimSpace(lines[0]) == "---"
	heading := -1
	for i, line := range lines {
		trimmed := strings.TrimSpace(line)
		if inFrontMatter {
			inFrontMatter = i == 0 || trimmed != "---"
			continue
		}
		if emptyPlaceholder(trimmed) {
			return buffer.Pos{Line: i, Col: len(line)}
		}
		if heading < 0 && strings.HasPrefix(trimmed, "#") {
			heading = i
		}
	}
	if heading >= 0 {
		return buffer.Pos{Line: heading, Col: len(lines[heading])}
	}
	return buffer.Pos{}
}

func emptyPlaceholder(line string) bool {
	switch {
	case strings.Trim(line, "#") == "" && strings.HasPrefix(line, "#"):
		return true
	case line == "-" || line == "*" || line == "- [ ]":
		return true
	}
	return strings.HasSuffix(line, ":") && !strings.Contains(line, "://")
}

func (p *Plugin) saveAsTemplate(d plugin.Document) {
	folder := p.templatesFolder()
	name := templateTitle(d.Name())
	if d.Untitled() {
		name = "Template"
	}
	p.h.Prompt(plugin.PromptOptions{
		Title:   "Save as Template",
		Label:   "Template name, saved in " + p.h.RelPath(folder) + "/. Use {{title}}, {{date}} and {{cursor}} in the text.",
		Initial: name,
		Validate: func(value string) string {
			if problem := requireName(value); problem != "" {
				return problem
			}
			if strings.Contains(value, "/") {
				return "Enter a name, not a path"
			}
			if _, err := p.h.FS().Stat(templatePath(folder, value)); err == nil {
				return "A template with that name already exists"
			}
			return ""
		},
		OnAccept: func(value string) {
			target := templatePath(folder, value)
			if err := p.h.CheckDerivedWrite(target); err != nil {
				p.fail("Save as Template", err)
				return
			}
			text := d.Buffer().Text()
			if err := p.h.CreateFile(target); err != nil {
				p.fail("Save as Template", err)
				return
			}
			p.fail("Save as Template", p.h.FS().WriteFile(target, []byte(text)))
			p.h.SetStatusMessage("Saved template " + p.h.RelPath(target))
		},
	})
}

func templatePath(folder, name string) string {
	name = strings.TrimSpace(name)
	if !strings.EqualFold(path.Ext(name), ".md") {
		name += ".md"
	}
	return path.Join(folder, name)
}
