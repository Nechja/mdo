package core

import (
	"path"
	"slices"
	"strings"
	"time"

	"mdoffice/internal/plugin"
)

const templatesFolder = "templates"

func (p *Plugin) templateFiles() []string {
	root := p.h.VaultRoot()
	var files []string
	if entries, err := p.h.ListDir(path.Join(root, templatesFolder)); err == nil {
		for _, e := range entries {
			if !e.IsDir && strings.EqualFold(path.Ext(e.Name), ".md") {
				files = append(files, e.Path)
			}
		}
	}
	if note := p.h.Settings().Notes.Template; note != "" {
		file := path.Join(root, note)
		if info, err := p.h.FS().Stat(file); err == nil && !info.IsDir() && !slices.Contains(files, file) {
			files = append(files, file)
		}
	}
	return files
}

func (p *Plugin) newFromTemplate() {
	files := p.templateFiles()
	if len(files) == 0 {
		p.h.Toast(plugin.ToastInfo, "No templates yet. Notes in the "+templatesFolder+"/ folder show up here.")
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
	now := time.Now()
	content := strings.NewReplacer(
		"{{title}}", templateTitle(file),
		"{{date}}", now.Format(p.h.Settings().DateFormat),
		"{{time}}", now.Format("15:04"),
	).Replace(string(data))
	p.h.NewDocument(content)
}
