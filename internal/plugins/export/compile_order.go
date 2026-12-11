package export

import (
	"path"
	"slices"
	"strings"

	"mdoffice/internal/core/settings"
	"mdoffice/internal/plugin"
)

func (p *Plugin) rememberedOrder(folder string) map[string]int {
	order := map[string]int{}
	add := func(rel string) {
		if _, ok := order[path.Join(folder, rel)]; !ok {
			order[path.Join(folder, rel)] = len(order)
		}
	}
	switch list := p.folderTable(optionCompileOrder)[p.folderKey(folder)].(type) {
	case []string:
		for _, rel := range list {
			add(rel)
		}
	case []any:
		for _, item := range list {
			if rel, ok := item.(string); ok {
				add(rel)
			}
		}
	}
	return order
}

func (c *compilation) block(i int) int {
	end := i + 1
	for end < len(c.entries) && c.entries[end].depth > c.entries[i].depth {
		end++
	}
	return end
}

func (c *compilation) move(delta int) {
	i := c.list.Selected()
	if i < 0 || i >= len(c.entries) {
		return
	}
	depth := c.entries[i].depth
	end := c.block(i)
	var first, mid, last int
	switch {
	case delta < 0:
		j := i - 1
		for j >= 0 && c.entries[j].depth > depth {
			j--
		}
		if j < 0 || c.entries[j].depth != depth {
			return
		}
		first, mid, last = j, i, end
	default:
		if end >= len(c.entries) || c.entries[end].depth != depth {
			return
		}
		first, mid, last = i, end, c.block(end)
	}
	moved := slices.Concat(c.entries[mid:last], c.entries[first:mid])
	copy(c.entries[first:last], moved)
	selected := first
	if delta > 0 {
		selected = first + last - mid
	}
	c.warning = ""
	c.list.SetRows(c.rows())
	c.list.SetSelected(selected)
}

func (c *compilation) title() string {
	if title := strings.TrimSpace(c.p.stringOption(optionCompileTitle, "")); title != "" {
		return title
	}
	if notes := c.chosen(); len(notes) > 0 {
		if fm, ok := c.p.frontMatter(notes[0]); ok {
			return strings.TrimSpace(fm.Title)
		}
	}
	return ""
}

func (c *compilation) askTitle() {
	p := c.p
	p.h.Prompt(plugin.PromptOptions{
		Title: "Set Title", Label: "Title for the title page of compiled notes (kept in this folder's settings)", Initial: p.stringOption(optionCompileTitle, ""),
		OnAccept: func(value string) {
			value = strings.TrimSpace(value)
			if !plugin.CanKeepFolderSettings(p.h) || p.folderFileExists() {
				p.storeTitle(value)
				return
			}
			if !p.h.SharedRepository() {
				p.ensureFolderFile()
				p.storeTitle(value)
				return
			}
			p.h.Confirm(plugin.ConfirmOptions{
				Title:   "Keep the Title in This Folder",
				Message: "Keep the title in a .mdo file in this folder? .mdo will be added to this shared repository, so everyone who works in it gets these settings. Only for Me keeps it in your own settings.",
				Buttons: []plugin.Button{{Label: "Add .mdo"}, {Label: "Only for Me"}, {Label: "Cancel", Default: true}},
				OnChoice: func(i int) {
					switch i {
					case 0:
						p.ensureFolderFile()
						p.storeTitle(value)
					case 1:
						p.storeTitle(value)
					}
				},
			})
		},
	})
}

func (p *Plugin) storeTitle(value string) {
	if err := p.h.SetOption(optionCompileTitle, value); err != nil {
		p.h.Toast(plugin.ToastError, "Could not save the title: "+err.Error())
	}
}

func (p *Plugin) folderFileExists() bool {
	_, err := p.h.FS().Stat(path.Join(p.h.VaultRoot(), settings.FolderFile))
	return err == nil
}

func (p *Plugin) ensureFolderFile() {
	file := path.Join(p.h.VaultRoot(), settings.FolderFile)
	if _, err := p.h.FS().Stat(file); err == nil {
		return
	}
	if err := p.h.FS().WriteFile(file, []byte(settings.Folder{}.TOML())); err != nil {
		p.h.Toast(plugin.ToastError, "Could not write "+settings.FolderFile+": "+plugin.ErrorReason(err))
	}
}
