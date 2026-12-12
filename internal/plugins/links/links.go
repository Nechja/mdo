package links

import (
	"path"
	"strings"

	"mdoffice/internal/core/vault"
	"mdoffice/internal/plugin"
)

const ID = "links"

type Plugin struct {
	h         plugin.Host
	sync      *vaultSync
	trail     *trail
	walk      trailState
	finder    *finder
	graph     *graphView
	lines     lineCache
	refs      refCache
	counts    backlinkCounts
	backlinks *backlinksPanel
	complete  completionState
	open      func(target string) error
}

func New() *Plugin { return &Plugin{} }

func (p *Plugin) Manifest() plugin.Manifest {
	return plugin.Manifest{ID: ID, Name: "Links", Description: "Wikilinks, backlinks, note search and the local graph"}
}

func (p *Plugin) Activate(h plugin.Host) {
	p.h = h
	p.open = h.Opener().Open
	p.registerSync()
	p.registerTrail()
	p.registerDecorations()
	p.registerFollow()
	p.registerCompletion()
	p.registerHover()
	p.registerBacklinks()
	p.registerFinder()
	p.registerVaultReplace()
	p.registerGraph()
	p.registerPickers()
	p.registerEmbed()
	p.registerMenus()
	p.registerStatus()
}

func (p *Plugin) command(id, title string, run func(), keys ...string) {
	p.h.AddCommand(plugin.Command{ID: ID + "." + id, Title: title, Category: "Links", Keys: keys, Run: run})
}

func (p *Plugin) registerMenus() {
	h := p.h
	h.AddMenuItems(plugin.MenuEdit, 55, plugin.CommandItem(ID+".rename-target"))
	h.AddMenuItems(plugin.MenuGo, 30,
		plugin.CommandItem(ID+".follow"), plugin.CommandItem(ID+".back"), plugin.CommandItem(ID+".forward"))
	h.AddMenuItems(plugin.MenuGo, 40,
		plugin.CommandItem(ID+".search"), plugin.CommandItem(ID+".notes"), plugin.CommandItem(ID+".tags"),
		plugin.CommandItem(ID+".headings"), plugin.CommandItem(ID+".open-tasks"), plugin.CommandItem(ID+".graph"))
	h.AddMenuItems(plugin.MenuGo, 50,
		plugin.CommandItem(ID+".orphans"), plugin.CommandItem(ID+".unresolved"))
	h.AddMenuItems(plugin.MenuView, 25, plugin.CommandItem(ID+".backlinks"))
}

func (p *Plugin) inVault(file string) bool {
	root := p.h.VaultRoot()
	return file != "" && vault.IsNote(file) && strings.HasPrefix(file, root+"/")
}

func (p *Plugin) sourcePath(d plugin.Document) string {
	if d.Path() != "" {
		return d.Path()
	}
	return path.Join(p.h.VaultRoot(), d.Name()+".md")
}

func (p *Plugin) noteTitle(file string) string {
	if info, ok := p.h.Vault().Note(file); ok {
		return info.Title
	}
	return strings.TrimSuffix(path.Base(file), path.Ext(file))
}

func (p *Plugin) relNoExt(file string) string {
	rel := p.h.RelPath(file)
	if vault.IsNote(rel) {
		return rel[:len(rel)-3]
	}
	return rel
}

func (p *Plugin) activeNote() (plugin.Document, bool) {
	d := p.h.ActiveDocument()
	if d == nil || !p.inVault(d.Path()) {
		return nil, false
	}
	return d, true
}

func plural(n int, noun string) string {
	if n == 1 {
		return "1 " + noun
	}
	return itoa(n) + " " + noun + "s"
}
