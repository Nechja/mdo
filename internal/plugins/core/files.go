package core

import (
	"maps"
	"path"
	"slices"
	"strings"

	"mdoffice/internal/core/buffer"
	"mdoffice/internal/core/vault"
	"mdoffice/internal/plugin"
)

func (p *Plugin) registerFileCommands() {
	p.h.AddCommand(plugin.Command{
		ID: "file.new", Title: "New File", Category: "File", Keys: []string{"ctrl+n"},
		Keywords: []string{"blank", "document", "memo", "letter", "note", "new note", "page", "spec"}, Run: func() { p.h.NewDocument("") },
	})
	p.command("file.open", "Open File…", "File", p.openFilePrompt, "ctrl+o")
	p.command("file.quick-open", "Quick Open…", "File", p.quickOpen, "ctrl+p")
	p.h.AddCommand(plugin.Command{
		ID: newFromTemplateCommand, Title: "New from Template…", Category: "File", Keys: []string{"ctrl+shift+n"},
		Keywords: []string{"template", "gallery", "starter", "invoice", "letter", "memo", "boilerplate", "meeting notes", "project plan"},
		Run:      p.newFromTemplate,
	})
	p.h.AddCommand(plugin.Command{
		ID: "file.save-as-template", Title: "Save as Template…", Category: "File",
		Keywords: []string{"boilerplate"}, Enabled: p.hasDocument,
		Run: func() { p.saveAsTemplate(p.h.ActiveDocument()) },
	})
	p.h.AddCommand(plugin.Command{
		ID: "file.duplicate", Title: "Duplicate File…", Category: "File",
		Keywords: []string{"copy file", "clone", "duplicate as"}, Enabled: p.canDuplicateActive, Run: p.duplicateActive,
		Preferred: func() bool { return p.h.CommandEnabled(deckDuplicateSlide) },
	})
	p.documentCommand("file.save", "Save", "File", func(d plugin.Document) { _ = p.h.SaveDocument(d) }, "ctrl+s")
	p.documentCommand("file.save-as", "Save As…", "File", p.h.PromptSaveAs, "ctrl+shift+s", "f12")
	p.command("file.save-all", "Save All", "File", p.saveAll, "ctrl+alt+s")
	p.documentCommand("file.reload", "Reload from Disk", "File", func(d plugin.Document) {
		p.fail("Reload", p.h.ReloadDocument(d))
	})
	p.h.AddCommand(plugin.Command{
		ID: "file.close", Title: "Close Tab", Category: "File", Keys: []string{"ctrl+w"},
		Enabled: func() bool { return p.h.TabCount() > 0 },
		Run:     func() { p.h.CloseTab(p.h.ActiveTab()) },
	})
	p.h.AddCommand(plugin.Command{
		ID: "file.close-others", Title: "Close Other Tabs", Category: "File",
		Enabled: func() bool { return p.h.TabCount() > 1 },
		Run:     func() { p.closeTabs(func(index, active int) bool { return index != active }) },
	})
	p.h.AddCommand(plugin.Command{
		ID: "file.close-right", Title: "Close Tabs to the Right", Category: "File",
		Enabled: func() bool { return p.h.ActiveTab() < p.h.TabCount()-1 },
		Run:     func() { p.closeTabs(func(index, active int) bool { return index > active }) },
	})
	p.h.AddCommand(plugin.Command{
		ID: "file.close-all", Title: "Close All Tabs", Category: "File",
		Enabled: func() bool { return p.h.TabCount() > 0 },
		Run:     func() { p.closeTabs(func(int, int) bool { return true }) },
	})
	p.command("file.quit", "Quit", "File", p.h.Quit, "ctrl+q")
}

const deckDuplicateSlide = "deck.duplicate-slide"

func (p *Plugin) saveAll() {
	for _, d := range p.h.Documents() {
		if d.Modified() && !d.Untitled() {
			_ = p.h.SaveDocument(d)
		}
	}
}

func (p *Plugin) completePath(value string) []string {
	dir, prefix := path.Split(value)
	entries, err := p.h.ListDir(p.absolute(dir))
	if err != nil {
		return nil
	}
	var out []string
	for _, e := range entries {
		if !strings.HasPrefix(strings.ToLower(e.Name), strings.ToLower(prefix)) {
			continue
		}
		candidate := dir + e.Name
		if e.IsDir {
			candidate += "/"
		}
		out = append(out, candidate)
	}
	return out
}

func (p *Plugin) absolute(rel string) string {
	if strings.HasPrefix(rel, "/") {
		return path.Clean(rel)
	}
	return path.Join(p.h.VaultRoot(), rel)
}

func requireName(value string) string {
	switch value = strings.TrimSpace(value); {
	case value == "":
		return "Enter a name"
	case strings.HasSuffix(value, "/"):
		return "That is a folder"
	}
	return ""
}

func (p *Plugin) requireFile(value string) string {
	if problem := requireName(value); problem != "" {
		return problem
	}
	if info, err := p.h.FS().Stat(p.absolute(strings.TrimSpace(value))); err == nil && info.IsDir() {
		return "That is a folder"
	}
	return ""
}

func (p *Plugin) openFilePrompt() {
	p.h.Prompt(plugin.PromptOptions{
		Title:       "Open File",
		Label:       "Path inside this folder. Tab completes; a new name creates the file.",
		Placeholder: "notes/idea.md",
		Validate:    p.requireFile,
		Complete:    p.completePath,
		OnAccept: func(value string) {
			_, err := p.h.OpenDocument(p.absolute(strings.TrimSpace(value)))
			p.fail("Open", err)
		},
	})
}

func (p *Plugin) quickOpen() {
	icons := p.h.Icons()
	var items []plugin.PickItem
	seen := map[string]bool{}
	add := func(file, section string) {
		if seen[file] {
			return
		}
		seen[file] = true
		rel := p.h.RelPath(file)
		item := plugin.PickItem{Label: rel, Section: section, Icon: icons.ForFile(file), HasIcon: true, Data: file}
		if aliases := p.aliases(file); len(aliases) > 0 {
			item.FilterText = rel + " " + strings.Join(aliases, " ")
			item.Detail = strings.Join(aliases, ", ")
		}
		items = append(items, item)
	}
	root := p.h.VaultRoot() + "/"
	for _, file := range p.h.RecentFiles() {
		if _, err := p.h.FS().Stat(file); err == nil && strings.HasPrefix(file, root) && len(items) < 5 {
			add(file, "Recent")
		}
	}
	picker := p.h.Pick(plugin.PickOptions{
		Title:       "Quick Open",
		Placeholder: "Search files by name",
		Items:       items,
		EmptyText:   "No matching files",
		Preview:     p.previewFile,
		Bonus:       p.quickOpenBonus,
		OnAccept: func(item plugin.PickItem) {
			_, err := p.h.OpenDocument(item.Data.(string))
			p.fail("Open", err)
		},
	})
	recent, recentSeen := items, seen
	picker.SetBusy(true)
	p.h.FilesAsync(func(files []string) {
		items, seen = slices.Clip(recent), maps.Clone(recentSeen)
		exports := plugin.ExportsDir(p.h) + "/"
		for _, file := range files {
			if !strings.HasPrefix(file, exports) || vault.IsNote(file) {
				add(file, "Files")
			}
		}
		picker.SetItems(items)
		picker.SetBusy(false)
	})
}

func (p *Plugin) aliases(file string) []string {
	if !vault.IsNote(file) {
		return nil
	}
	info, _ := p.h.Vault().Note(file)
	return info.Aliases
}

const (
	exactNameBonus  = 1000
	exactAliasBonus = 800
)

func (p *Plugin) quickOpenBonus(query string, item plugin.PickItem) int {
	file, _ := item.Data.(string)
	query = strings.ToLower(strings.TrimSpace(query))
	base := strings.ToLower(path.Base(file))
	if query == base || query == strings.TrimSuffix(base, strings.ToLower(path.Ext(base))) {
		return exactNameBonus
	}
	for _, alias := range p.aliases(file) {
		if strings.ToLower(alias) == query {
			return exactAliasBonus
		}
	}
	return 0
}

const previewLines = 40

func (p *Plugin) previewFile(item plugin.PickItem) []string {
	file, _ := item.Data.(string)
	for _, d := range p.h.Documents() {
		if d.Path() == file {
			return headLines(d.Buffer())
		}
	}
	data, err := p.h.FS().ReadFile(file)
	if err != nil {
		return []string{err.Error()}
	}
	if len(data) > 16<<10 {
		data = data[:16<<10]
	}
	lines := strings.Split(strings.ReplaceAll(string(data), "\r\n", "\n"), "\n")
	return lines[:min(len(lines), previewLines)]
}

func headLines(b *buffer.Buffer) []string {
	n := min(b.LineCount(), previewLines)
	lines := make([]string, n)
	for i := range lines {
		lines[i] = b.Line(i)
	}
	return lines
}

func (p *Plugin) recentFilesMenu() []plugin.MenuItem {
	var items []plugin.MenuItem
	for _, file := range p.h.RecentFiles() {
		if len(items) == 10 {
			break
		}
		if info, err := p.h.FS().Stat(file); err != nil || info.IsDir() {
			continue
		}
		target := file
		items = append(items, plugin.ActionItem(p.h.RelPath(file), func() {
			_, err := p.h.OpenDocument(target)
			p.fail("Open", err)
		}))
	}
	if len(items) == 0 {
		items = append(items, plugin.MenuItem{Title: "No recent files", Enabled: func() bool { return false }})
	}
	return items
}
