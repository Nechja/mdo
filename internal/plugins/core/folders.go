package core

import (
	"path/filepath"

	"mdoffice/internal/icons"
	"mdoffice/internal/plugin"
)

const (
	openFolderCommand  = "file.open-folder"
	openRecentCommand  = "file.open-recent"
	recentFilesShown   = 10
	recentFoldersShown = 5
)

func (p *Plugin) registerFolderCommands() {
	p.h.AddCommand(plugin.Command{
		ID: openFolderCommand, Title: "Open Folder…", Category: "File",
		Keywords: []string{"open folder", "switch folder", "change folder", "recent folders", "vault", "workspace", "directory", "project"},
		Run:      p.openFolderPrompt,
	})
	p.h.AddCommand(plugin.Command{
		ID: openRecentCommand, Title: "Open Recent…", Category: "File",
		Keywords: []string{"recent folders", "recent files", "switch folder", "vault", "workspace"},
		Run:      p.pickRecent,
	})
}

func (p *Plugin) openFolderPrompt() {
	p.h.Prompt(plugin.PromptOptions{
		Title:       "Open Folder",
		Label:       "Folder (Tab completes)",
		Placeholder: "~/Notes",
		Validate:    func(v string) string { _, problem := plugin.TypedFolder(p.h, v); return problem },
		Complete:    func(v string) []string { return plugin.CompleteFolder(p.h, v) },
		OnAccept: func(v string) {
			if dir, problem := plugin.TypedFolder(p.h, v); problem == "" {
				p.h.OpenFolder(dir)
			}
		},
	})
}

func (p *Plugin) recentFiles() []string {
	var out []string
	for _, file := range p.h.RecentFiles() {
		if info, err := p.h.FS().Stat(file); err == nil && !info.IsDir() {
			out = append(out, file)
		}
	}
	return out
}

func (p *Plugin) recentLabel(file string) string {
	if rel := p.h.RelPath(file); !filepath.IsAbs(rel) {
		return rel
	}
	return plugin.ShortPath(p.h, file)
}

func (p *Plugin) recentMenu() []plugin.MenuItem {
	var items []plugin.MenuItem
	for i, f := range plugin.RecentFolders(p.h) {
		if i == recentFoldersShown {
			break
		}
		dir := f.Path
		items = append(items, plugin.ActionItem(f.Short, func() { p.h.OpenFolder(dir) }))
	}
	files := p.recentFiles()
	if len(items) > 0 && len(files) > 0 {
		items = append(items, plugin.Separator())
	}
	for i, file := range files {
		if i == recentFilesShown {
			break
		}
		target := file
		items = append(items, plugin.ActionItem(p.recentLabel(file), func() {
			_, err := p.h.OpenDocument(target)
			p.fail("Open", err)
		}))
	}
	if len(items) == 0 {
		return []plugin.MenuItem{{Title: "Nothing recent", Enabled: func() bool { return false }}}
	}
	return append(items, plugin.Separator(), plugin.ActionItem("More…", p.pickRecent))
}

type recentFolder string

func (p *Plugin) pickRecent() {
	var items []plugin.PickItem
	for _, f := range plugin.RecentFolders(p.h) {
		items = append(items, plugin.PickItem{Label: f.Name, Detail: f.Short, Section: "Folders", Icon: icons.Folder, HasIcon: true, Data: recentFolder(f.Path)})
	}
	for _, file := range p.recentFiles() {
		items = append(items, plugin.PickItem{Label: p.recentLabel(file), Section: "Files", Icon: p.h.Icons().ForFile(file), HasIcon: true, Data: file})
	}
	p.h.Pick(plugin.PickOptions{
		Title: "Open Recent", Placeholder: "Search recent", Items: items, EmptyText: "Nothing recent",
		OnAccept: func(item plugin.PickItem) {
			switch v := item.Data.(type) {
			case recentFolder:
				p.h.OpenFolder(string(v))
			case string:
				_, err := p.h.OpenDocument(v)
				p.fail("Open", err)
			}
		},
	})
}
