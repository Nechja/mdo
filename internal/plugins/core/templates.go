package core

import (
	"fmt"
	"path"
	"slices"
	"strings"
	"time"
	"unicode"

	"mdoffice/internal/core/buffer"
	"mdoffice/internal/core/datefmt"
	"mdoffice/internal/core/filename"
	"mdoffice/internal/core/notetmpl"
	"mdoffice/internal/core/settings"
	"mdoffice/internal/core/templates"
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
	p.offerTemplatesFolder("New from Template", func() { p.openGallery("") })
}

func (p *Plugin) offerTemplatesFolder(title string, then func()) {
	if p.candidateDeclined || len(p.templateFiles()) > 0 {
		then()
		return
	}
	folder, ok := p.templatesCandidate()
	if !ok {
		then()
		return
	}
	p.h.Confirm(plugin.ConfirmOptions{
		Title:   title,
		Message: "No templates of your own yet. Use " + folder + "/ as your templates?\nIts notes look like templates to fill in.",
		Buttons: []plugin.Button{{Label: "Use " + folder + "/", Default: true}, {Label: "Not Now"}},
		OnChoice: func(choice int) {
			switch choice {
			case 0:
				if p.useTemplatesFolder(folder) {
					then()
				}
			case 1:
				p.candidateDeclined = true
				then()
			}
		},
	})
}

func (p *Plugin) templatesCandidate() (string, bool) {
	var notes []string
	for _, file := range p.h.Files() {
		if rel := p.h.RelPath(file); vault.IsNote(file) && !strings.HasPrefix(rel, "/") {
			notes = append(notes, rel)
		}
	}
	return notetmpl.TemplateFolder(notes, p.h.Settings().Notes.TemplatesDir(), func(rel string) (string, bool) {
		data, err := p.h.FS().ReadFile(path.Join(p.h.VaultRoot(), rel))
		return string(data), err == nil
	})
}

func (p *Plugin) useTemplatesFolder(folder string) bool {
	if file := path.Join(p.h.VaultRoot(), settings.FolderFile); plugin.CanKeepFolderSettings(p.h) && !p.h.SharedRepository() && !p.exists(file) {
		if err := p.h.FS().WriteFile(file, []byte(settings.Folder{}.TOML())); err != nil {
			p.fail("Settings", err)
		}
	}
	if err := p.h.UpdateSettings(func(s *settings.Settings) { s.Notes.TemplatesFolder = folder }); err != nil {
		p.fail("Settings", err)
		return false
	}
	return true
}

func templateTitle(file string) string { return strings.TrimSuffix(path.Base(file), path.Ext(file)) }

func (p *Plugin) createFromTemplate(file string) {
	t, err := p.readTemplate(file)
	if err != nil {
		p.fail("New from Template", err)
		return
	}
	p.useTemplate(t)
}

func (p *Plugin) readTemplate(file string) (templates.Template, error) {
	data, err := p.h.FS().ReadFile(file)
	if err != nil {
		return templates.Template{}, err
	}
	t := templates.Parse(templateTitle(file), string(data))
	t.ID = file
	if !t.Kind.Known() {
		t.Kind = templates.Note
	}
	return t, nil
}

func (p *Plugin) useTemplate(t templates.Template) {
	if t.Kind == templates.Learn {
		d := p.h.NewDocument(t.Body)
		p.h.RevealPosition(d, buffer.Pos{})
		p.h.FocusEditor()
		return
	}
	p.askFields(t.Name, notetmpl.Fields(t.Body), map[string]string{}, func(values map[string]string) {
		p.fillTemplate(t, values)
	})
}

func (p *Plugin) askFields(name string, fields []string, values map[string]string, done func(map[string]string)) {
	if len(fields) == 0 {
		done(values)
		return
	}
	field, memory := fields[0], p.templateMemory()
	label := fieldLabel(field)
	if recent := memory.Answers[field]; len(recent) > 0 {
		label += "  (Tab: " + strings.Join(recent, ", ") + ")"
	}
	p.h.Prompt(plugin.PromptOptions{
		Title:       "New from Template · " + name,
		Label:       label,
		Placeholder: fieldLabel(field),
		Complete:    func(typed string) []string { return memory.suggestions(field, typed) },
		OnAccept: func(value string) {
			values[field] = strings.TrimSpace(value)
			p.askFields(name, fields[1:], values, done)
		},
	})
}

func fieldLabel(field string) string {
	label := strings.TrimSpace(strings.ReplaceAll(strings.ReplaceAll(field, "_", " "), "-", " "))
	if label == "" {
		return field
	}
	return strings.ToUpper(label[:1]) + label[1:]
}

func (p *Plugin) templateKey(t templates.Template) string {
	if t.Builtin {
		return builtinKey + t.ID
	}
	return p.h.RelPath(t.ID)
}

const builtinKey = "built-in:"

func (p *Plugin) fillTemplate(t templates.Template, values map[string]string) {
	text, folder := t.Body, t.Folder
	extra := map[string]string{}
	memory := p.templateMemory()
	for field, value := range values {
		if field != "title" {
			extra[field] = value
			memory.remember(field, value)
		}
	}
	if notetmpl.Uses(text, "open_tasks") {
		extra["open_tasks"] = openTasks(p.h)
	}
	content, cursor := notetmpl.Fill(text, notetmpl.Values{Title: values["title"], Now: time.Now(), DateFormat: notetmpl.DateFormat(p.h.Settings()), Language: datefmt.Language(p.h.Getenv), Extra: extra})
	if content != "" && !strings.HasSuffix(content, "\n") {
		content += "\n"
	}
	key := p.templateKey(t)
	if dir := p.placeForNewNote(); folder == "" && dir != "" {
		folder = strings.TrimPrefix(strings.TrimPrefix(dir, p.h.VaultRoot()), "/")
	} else if folder == "" {
		folder = memory.Folders[key]
	}
	name := noteFileName(firstHeading(content))
	if name == "" {
		name = noteFileName(values["title"])
	}
	if name == "" || p.h.VaultRoot() == "" {
		p.saveTemplateMemory()
		d := p.h.NewDocument(content)
		if hint := p.openMade(d, t, content, cursor); hint != "" {
			p.h.Toast(plugin.ToastInfo, hint)
		}
		return
	}
	target := p.freeNotePath(path.Join(p.h.VaultRoot(), folder), name)
	d, err := p.writeNewNote(target, content)
	if err != nil {
		p.fail("New from Template", err)
		return
	}
	memory.Folders[key] = p.h.RelPath(path.Dir(target))
	memory.madeBy[d.ID()] = key
	p.saveTemplateMemory()
	message := "New " + t.Name + " note in " + p.folderLabel(path.Dir(target))
	if hint := p.openMade(d, t, content, cursor); hint != "" {
		message += ". " + hint
	}
	p.h.SetStatusMessage("Created " + p.h.RelPath(target))
	p.h.ToastWithAction(plugin.ToastInfo, message,
		plugin.ToastAction{Label: "Move…", Run: func() { p.h.RunChosenCommand("file.move") }})
}

func (p *Plugin) openMade(d plugin.Document, t templates.Template, content string, cursor int) string {
	p.h.RevealPosition(d, templateCaret(content, cursor))
	if t.Kind == templates.Note {
		return ""
	}
	return plugin.TemplateKindsOf(p.h).Open(string(t.Kind), d)
}

func openTasks(h plugin.Host) string {
	list := plugin.OpenTasksOf(h).List
	if list == nil {
		return ""
	}
	if lines := list(); len(lines) > 0 {
		return strings.Join(lines, "\n") + "\n"
	}
	return ""
}

func (p *Plugin) placeForNewNote() string {
	if p.tree != nil && p.tree.focused {
		return p.tree.targetDir()
	}
	d := p.h.ActiveDocument()
	if d == nil || d.Untitled() || !p.inVault(d.Path()) {
		return ""
	}
	notes := p.h.Settings().Notes
	if rel := p.h.RelPath(d.Path()); notes.InTemplates(rel) || strings.HasPrefix(d.Path(), plugin.ExportsDir(p.h)+"/") {
		return ""
	}
	return path.Dir(d.Path())
}

func (p *Plugin) writeNewNote(target, content string) (plugin.Document, error) {
	if err := p.h.CheckDerivedWrite(target); err != nil {
		return nil, err
	}
	if err := p.h.CreateNote(target, []byte(content)); err != nil {
		return nil, err
	}
	p.h.Vault().Update(target, content)
	return p.h.OpenDocument(target)
}

func (p *Plugin) freeNotePath(folder, name string) string {
	dated := name + " " + time.Now().Format("2006-01-02")
	for _, candidate := range []string{name, dated} {
		if target := path.Join(folder, candidate+".md"); !p.exists(target) {
			return target
		}
	}
	for n := 2; ; n++ {
		if target := path.Join(folder, fmt.Sprintf("%s %d.md", dated, n)); !p.exists(target) {
			return target
		}
	}
}

func (p *Plugin) exists(file string) bool {
	_, err := p.h.FS().Stat(file)
	return err == nil
}

func noteFileName(title string) string {
	var b strings.Builder
	space := false
	for _, r := range strings.TrimLeft(title, "# ") {
		switch {
		case strings.ContainsRune(`/\:*?"<>|`+"`[]{}#^~", r), unicode.IsControl(r), unicode.IsSpace(r):
			space = b.Len() > 0
		default:
			if space {
				b.WriteByte(' ')
				space = false
			}
			b.WriteRune(r)
		}
	}
	name := strings.Trim(b.String(), ". ")
	if runes := []rune(name); len(runes) > 60 {
		name = strings.TrimSpace(string(runes[:60]))
	}
	if name == "" || filename.Unportable(name+".md", "file") != "" {
		return ""
	}
	return name
}

func firstHeading(content string) string {
	for _, line := range strings.Split(content, "\n") {
		if strings.HasPrefix(line, "# ") {
			return strings.TrimSpace(line[2:])
		}
	}
	return ""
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
	p.offerTemplatesFolder("Save as Template", func() { p.promptSaveAsTemplate(d) })
}

func (p *Plugin) promptSaveAsTemplate(d plugin.Document) {
	folder := p.templatesFolder()
	name := templateTitle(d.Name())
	if d.Untitled() {
		name = "Template"
	}
	p.h.Prompt(plugin.PromptOptions{
		Title: "Save as Template",
		Label: "Template name, saved in " + p.h.RelPath(folder) + "/. Any {{word}} in the text, like {{client}}, becomes a question when you use it; " +
			"{{title}}, {{date}} and {{cursor}} fill themselves in. A folder: line in the --- block at the top says where new notes go.",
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
			p.saveTemplateWithTitleCheck(d, templatePath(folder, value))
		},
	})
}

func (p *Plugin) saveTemplateWithTitleCheck(d plugin.Document, target string) {
	text := d.Buffer().Text()
	line, heading := titleHeading(text)
	if line < 0 {
		p.writeTemplate(d, target, text)
		return
	}
	p.h.Confirm(plugin.ConfirmOptions{
		Title:   "Save as Template",
		Message: "Use the heading \"" + heading + "\" as the title? New notes from this template then ask for a title and put it there.",
		Buttons: []plugin.Button{{Label: "Use the Heading as the Title", Default: true}, {Label: "Keep the Heading"}},
		OnChoice: func(choice int) {
			switch choice {
			case 0:
				lines := strings.Split(text, "\n")
				lines[line] = "# {{title}}"
				p.writeTemplate(d, target, strings.Join(lines, "\n"))
			case 1:
				p.writeTemplate(d, target, text)
			}
		},
	})
}

func (p *Plugin) writeTemplate(d plugin.Document, target, text string) {
	if err := p.h.CheckDerivedWrite(target); err != nil {
		p.fail("Save as Template", err)
		return
	}
	if d.Untitled() {
		p.becomeTemplate(d, target, text)
		return
	}
	if err := p.h.CreateFile(target); err != nil {
		p.fail("Save as Template", err)
		return
	}
	if text != "" && !strings.HasSuffix(text, "\n") {
		text += "\n"
	}
	if err := p.h.FS().WriteFile(target, []byte(text)); err != nil {
		p.fail("Save as Template", err)
		return
	}
	p.h.Toast(plugin.ToastInfo, "Saved template "+p.h.RelPath(target))
}

func (p *Plugin) becomeTemplate(d plugin.Document, target, text string) {
	if _, err := p.h.FS().Stat(path.Dir(target)); err != nil {
		if err := p.h.CreateFolder(path.Dir(target)); err != nil {
			p.fail("Save as Template", err)
			return
		}
	}
	if text != d.Buffer().Text() {
		if err := d.ReplaceLines(0, d.Buffer().LineCount()-1, strings.Split(text, "\n")); err != nil {
			p.fail("Save as Template", err)
			return
		}
	}
	if err := p.h.SaveDocumentAs(d, target); err != nil {
		return
	}
	p.h.Toast(plugin.ToastInfo, "Saved template "+p.h.RelPath(target))
}

func titleHeading(text string) (int, string) {
	inFrontMatter := false
	for i, line := range strings.Split(text, "\n") {
		trimmed := strings.TrimSpace(line)
		if i == 0 && trimmed == "---" {
			inFrontMatter = true
			continue
		}
		if inFrontMatter {
			inFrontMatter = trimmed != "---"
			continue
		}
		if heading, ok := strings.CutPrefix(trimmed, "# "); ok {
			if heading = strings.TrimSpace(heading); heading == "" || strings.Contains(heading, "{{") {
				return -1, ""
			}
			return i, heading
		}
	}
	return -1, ""
}

func templatePath(folder, name string) string {
	name = strings.TrimSpace(name)
	if !strings.EqualFold(path.Ext(name), ".md") {
		name += ".md"
	}
	return path.Join(folder, name)
}
