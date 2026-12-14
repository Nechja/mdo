package core

import (
	"fmt"
	"strings"

	"mdoffice/internal/core/buffer"
	"mdoffice/internal/core/templates"
	"mdoffice/internal/icons"
	"mdoffice/internal/plugin"
)

const (
	newFromTemplateCommand = "file.new-from-template"
	toursCommand           = "help.tours"
	editCopyKey            = "ctrl+e"
)

var kindIcons = map[templates.Kind]icons.Name{
	templates.Note: icons.Write, templates.Sheet: icons.Sheet, templates.Deck: icons.Deck,
	templates.Diagram: icons.Diagram, templates.Learn: icons.Info,
}

func (p *Plugin) registerGallery() {
	p.h.AddCommand(plugin.Command{
		ID: toursCommand, Title: "Tours…", Category: "Help",
		Keywords: []string{"tour", "learn", "tutorial", "example", "how to", "walkthrough"},
		Run:      func() { p.openGallery(templates.Learn) },
	})
}

func (p *Plugin) newMenu() []plugin.MenuItem {
	return []plugin.MenuItem{
		{Command: newCommand, Title: "File…", Visible: p.h.CodeProject},
		{Command: newCommand, Title: "Note", Visible: func() bool { return !p.h.CodeProject() }},
		{Command: newNoteCommand, Title: "Note", Visible: p.h.CodeProject},
		{Command: newCodeCommand, Title: "Code File…"},
		{Command: "mathlines.new-document", Title: "Spreadsheet…"},
		{Command: "deck.new-presentation", Title: "Presentation…"},
		{Command: "diagrams.new-document", Title: "Diagram…"},
		{Command: "pixels.new-document", Title: "Drawing…"},
		plugin.Separator(),
		{Command: newFromTemplateCommand, Title: "From Template…"},
	}
}

func (p *Plugin) galleryTemplates() []templates.Template {
	var user []templates.Template
	for _, file := range p.templateFiles() {
		if t, err := p.readTemplate(file); err == nil {
			user = append(user, t)
		}
	}
	return templates.Merge(user, templates.Builtins())
}

func (p *Plugin) openGallery(only templates.Kind) {
	list := p.galleryTemplates()
	title, placeholder := "New from Template", "Pick a template, or type to find one"
	if only != "" {
		list = templates.OfKind(list, only)
		title, placeholder = "Tours", "Pick a tour"
	}
	items := make([]plugin.PickItem, len(list))
	for i, t := range list {
		detail := t.Description
		if !t.Builtin {
			detail = strings.TrimSuffix("yours · "+t.Description, " · ")
		}
		items[i] = plugin.PickItem{
			Label: t.Name, Detail: detail, Section: t.Kind.Group(), Icon: kindIcons[t.Kind], HasIcon: true,
			FilterText: t.Name + " " + t.Kind.Group() + " " + t.Description, Data: t,
		}
	}
	var highlighted templates.Template
	if len(list) > 0 {
		highlighted = list[0]
	}
	p.h.Pick(plugin.PickOptions{
		Title: title, Placeholder: placeholder, Items: items,
		Preview:     p.galleryPreview,
		OnHighlight: func(item plugin.PickItem) { highlighted = item.Data.(templates.Template) },
		Actions:     []plugin.PickAction{{Label: "Edit a Copy", Key: editCopyKey, Run: func() { p.editTemplate(highlighted) }}},
		OnAccept:    func(item plugin.PickItem) { p.useTemplate(item.Data.(templates.Template)) },
		EmptyText:   "No template by that name",
	})
}

func (p *Plugin) galleryPreview(item plugin.PickItem) []string {
	t, ok := item.Data.(templates.Template)
	if !ok {
		return nil
	}
	lines := wrapWords(t.Description, previewWidth)
	if t.Builtin {
		lines = append(lines, "Comes with the app.")
	} else {
		lines = append(lines, wrapWords("Yours, in "+p.h.RelPath(t.ID)+". Ctrl+E opens it.", previewWidth)...)
	}
	return append(append(lines, ""), strings.Split(strings.TrimSuffix(t.Body, "\n"), "\n")...)
}

const previewWidth = 28

func wrapWords(text string, width int) []string {
	var lines []string
	line := ""
	for _, word := range strings.Fields(text) {
		if line != "" && len([]rune(line))+1+len([]rune(word)) > width {
			lines = append(lines, line)
			line = ""
		}
		line = strings.TrimSpace(line + " " + word)
	}
	if line != "" {
		lines = append(lines, line)
	}
	return lines
}

func (p *Plugin) editTemplate(t templates.Template) {
	switch {
	case t.ID == "":
		return
	case !t.Builtin:
		d, err := p.h.OpenDocument(t.ID)
		if err == nil {
			p.h.RevealPosition(d, buffer.Pos{})
		}
		p.fail("Edit a Copy", err)
		return
	case p.h.VaultRoot() == "":
		p.h.Toast(plugin.ToastWarn, "Open a folder first; your own templates are kept in it")
		return
	}
	folder := p.templatesFolder()
	if _, err := p.h.FS().Stat(folder); err == nil {
		p.copyTemplate(t, folder)
		return
	}
	p.h.Confirm(plugin.ConfirmOptions{
		Title:   "Edit a Copy",
		Message: "Your own templates go in a folder called " + p.h.RelPath(folder) + "/. Make that folder and put a copy of " + t.Name + " in it?",
		Buttons: []plugin.Button{{Label: "Make the Folder", Default: true}, {Label: "Cancel"}},
		OnChoice: func(choice int) {
			if choice != 0 {
				return
			}
			if err := p.h.CreateFolder(folder); err != nil {
				p.fail("Edit a Copy", err)
				return
			}
			p.copyTemplate(t, folder)
		},
	})
}

func (p *Plugin) copyTemplate(t templates.Template, folder string) {
	target := templatePath(folder, t.Name)
	for n := 2; p.exists(target); n++ {
		target = templatePath(folder, fmt.Sprintf("%s %d", t.Name, n))
	}
	if err := p.h.CreateNote(target, []byte(t.Source)); err != nil {
		p.fail("Edit a Copy", err)
		return
	}
	d, err := p.h.OpenDocument(target)
	if err != nil {
		p.fail("Edit a Copy", err)
		return
	}
	p.h.RevealPosition(d, buffer.Pos{})
	p.h.Toast(plugin.ToastInfo, "Copied "+t.Name+" to "+p.h.RelPath(target)+". New notes from it use your copy now.")
}
