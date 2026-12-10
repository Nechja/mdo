package code

import (
	"path/filepath"
	"strconv"
	"strings"

	cc "mdoffice/internal/core/code"
	"mdoffice/internal/core/markdown"
	"mdoffice/internal/plugin"
)

const ID = "code"

type Plugin struct {
	h         plugin.Host
	servers   cc.LanguageServers
	index     *index
	history   cc.History
	results   *resultsPanel
	lsp       *clients
	view      *viewMode
	brace     *braces
	nav       navState
	syms      symbolState
	docked    bool
	foldState foldCache
	problems  bool
}

func New(servers cc.LanguageServers) *Plugin { return &Plugin{servers: servers} }

func (p *Plugin) Manifest() plugin.Manifest {
	return plugin.Manifest{ID: ID, Name: "Code", Description: "Code reading: project search, go to definition, references, symbols, language servers"}
}

func (p *Plugin) Activate(h plugin.Host) {
	p.h = h
	p.declareOptions()
	p.index = newIndex(p)
	p.lsp = newClients(p)
	p.registerResults()
	p.registerNavigation()
	p.registerSearch()
	p.registerSymbols()
	p.registerLanguageServers()
	p.registerTrust()
	p.registerViewMode()
	p.registerBraces()
	p.registerBreadcrumbs()
	p.registerDiagnostics()
	p.registerQuickOpen()
	p.registerDisplay()
	p.registerGoMenu()
}

func (p *Plugin) registerGoMenu() {
	top := func(id string) plugin.MenuItem { return plugin.MenuItem{Command: id, Visible: p.codeActive} }
	p.h.AddMenuItems(plugin.MenuGo, 5,
		top("code.go-to-definition"), top("code.peek-definition"), top("code.find-references"),
		plugin.MenuItem{Separator: true, Visible: p.codeActive},
		top("code.go-to-symbol"), top("code.go-to-project-symbol"), top("code.quick-open"),
		plugin.MenuItem{Command: "code.find-in-project", Title: "Search Project Files…", Visible: p.codeActive},
		plugin.MenuItem{Separator: true, Visible: p.codeActive},
		top("code.back"), top("code.forward"), top("code.jump-to-bracket"),
	)
	nav := plugin.Submenu("Code Navigation",
		plugin.CommandItem("code.go-to-definition"),
		plugin.CommandItem("code.peek-definition"),
		plugin.CommandItem("code.find-references"),
		plugin.Separator(),
		plugin.CommandItem("code.back"),
		plugin.CommandItem("code.forward"),
		plugin.Separator(),
		plugin.CommandItem("code.go-to-symbol"),
		plugin.CommandItem("code.go-to-project-symbol"),
		plugin.CommandItem("code.quick-open"),
		plugin.CommandItem("code.jump-to-bracket"),
	)
	nav.Visible = func() bool { return !p.codeActive() && p.codeProject() }
	p.h.AddMenuItems(plugin.MenuGo, 10, nav)
}

func isCode(d plugin.Document) bool {
	if d == nil {
		return false
	}
	return sourceLanguage(d.Markdown().Language())
}

var notSource = map[string]bool{
	markdown.LanguageMarkdown: true, markdown.LanguageText: true, "markdown": true, "md": true,
	"plaintext": true, "plain text": true, "txt": true,
	"diff": true, "patch": true, "udiff": true, "git diff": true,
	"log": true, "logs": true,
}

func sourceLanguage(lang string) bool {
	return !notSource[strings.ToLower(strings.TrimSpace(lang))]
}

func (p *Plugin) activeCode() plugin.Document {
	if d := p.h.ActiveDocument(); isCode(d) {
		return d
	}
	return nil
}

func (p *Plugin) codeActive() bool { return p.activeCode() != nil }

func (p *Plugin) developerItem(id string) plugin.MenuItem {
	return plugin.MenuItem{Command: id, Visible: func() bool { return plugin.DeveloperItems(p.h) }}
}

func (p *Plugin) codeProject() bool {
	root := p.h.VaultRoot()
	if root == "" {
		return false
	}
	for _, markers := range rootMarkers {
		for _, name := range markers {
			if _, err := p.h.FS().Stat(filepath.Join(root, name)); err == nil {
				return true
			}
		}
	}
	return false
}

func snapshot(d plugin.Document) []string {
	b := d.Buffer()
	lines := make([]string, b.LineCount())
	for i := range lines {
		lines[i] = b.Line(i)
	}
	return lines
}

func (p *Plugin) rel(path string) string {
	root := strings.TrimRight(p.h.VaultRoot(), "/") + "/"
	if strings.HasPrefix(path, root) {
		return path[len(root):]
	}
	return p.h.RelPath(path)
}

func (p *Plugin) openBuffers() map[string][]string {
	out := map[string][]string{}
	for _, d := range p.h.Documents() {
		if d.Path() != "" && d.Modified() {
			out[d.Path()] = snapshot(d)
		}
	}
	return out
}

func plural(n int, noun string) string {
	if n == 1 {
		return "1 " + noun
	}
	return strconv.Itoa(n) + " " + noun + "s"
}

func itoa(n int) string { return strconv.Itoa(n) }
