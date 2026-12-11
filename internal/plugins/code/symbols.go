package code

import (
	"context"
	"strings"
	"time"

	"mdoffice/internal/core/buffer"
	cc "mdoffice/internal/core/code"
	"mdoffice/internal/core/markdown"
	"mdoffice/internal/plugin"
)

const (
	projectSymbolLimit  = 200
	projectSymbolFiles  = 20_000
	projectSymbolBytes  = 1 << 20
	workspaceSymbolWait = 3 * time.Second
	breadcrumbDelay     = 120 * time.Millisecond
)

type outline struct {
	docID   int
	version uint64
	symbols []cc.Symbol
}

type symbolState struct {
	outline    outline
	project    []cc.Symbol
	projectFor time.Time
	building   bool
	refresh    func()
}

func (p *Plugin) registerSymbols() {
	p.h.AddCommand(plugin.Command{
		ID: "code.go-to-symbol", Title: "Go to Symbol in File…", Category: "Go", Keys: []string{"ctrl+shift+o", "alt+m"},
		Scope: plugin.ScopeEditor, Enabled: p.codeActive, Run: p.goToSymbol,
	})
	p.h.AddCommand(plugin.Command{
		ID: "code.go-to-project-symbol", Title: "Go to Symbol in Project…", Category: "Go", Keys: []string{"ctrl+t"},
		Scope: plugin.ScopeEditor, Enabled: p.codeActive, Run: p.goToProjectSymbol,
	})
}

func (p *Plugin) symbolsOf(d plugin.Document) []cc.Symbol {
	o := &p.syms.outline
	v := d.Buffer().Version()
	if o.docID == d.ID() && o.version == v && o.symbols != nil {
		return o.symbols
	}
	syms := cc.Symbols(d.Markdown().Language(), d.Buffer().Lines())
	for i := range syms {
		syms[i].Path = d.Path()
	}
	*o = outline{docID: d.ID(), version: v, symbols: append([]cc.Symbol{}, syms...)}
	return o.symbols
}

func (p *Plugin) goToSymbol() { p.goToSymbolIn(nil) }

func (p *Plugin) goToSymbolIn(scope *cc.Symbol) {
	d := p.activeCode()
	if d == nil {
		return
	}
	origin := d.Buffer().Selection()
	var syms []cc.Symbol
	for _, s := range p.symbolsOf(d) {
		if inScope(s, scope) {
			syms = append(syms, s)
		}
	}
	if len(syms) == 0 && scope != nil {
		syms = p.symbolsOf(d)
		scope = nil
	}
	title := "Go to Symbol in " + d.Name()
	if scope != nil {
		title = "Go to Symbol in " + scope.Name
	}
	if len(syms) == 0 {
		p.h.SetStatusMessage("No symbols found in " + d.Name())
		return
	}
	items := make([]plugin.PickItem, len(syms))
	current := -1
	cursor := d.Buffer().Cursor().Line
	for i, s := range syms {
		items[i] = symbolItem(p, s, false)
		if s.Range.Start.Line <= cursor && cursor <= s.Range.End.Line {
			current = i
		}
	}
	if current >= 0 {
		items[current].Current = true
	}
	accepted := false
	p.h.Pick(plugin.PickOptions{
		Title: title, Placeholder: plural(len(syms), "symbol") + " · type to filter", Items: items,
		OnHighlight: func(item plugin.PickItem) {
			if s, ok := item.Data.(cc.Symbol); ok {
				p.h.RevealRange(d, s.Select)
			}
		},
		OnAccept: func(item plugin.PickItem) {
			accepted = true
			if s, ok := item.Data.(cc.Symbol); ok {
				d.Buffer().SetSelection(origin)
				p.jump(d.Path(), s.Select, landOnName)
			}
		},
		OnCancel: func() {
			if !accepted {
				d.Buffer().SetSelection(origin)
				p.h.RevealPosition(d, origin.Head)
			}
		},
	})
}

func symbolItem(p *Plugin, s cc.Symbol, withPath bool) plugin.PickItem {
	detail := s.Kind.Label()
	if s.Container != "" {
		detail += " in " + s.Container
	}
	hint := ""
	if withPath {
		hint = p.rel(s.Path) + ":" + itoa(s.Select.Start.Line+1)
	} else {
		hint = itoa(s.Select.Start.Line + 1)
	}
	label := strings.Repeat("  ", min(s.Depth, 6)) + s.Name
	return plugin.PickItem{Label: label, Detail: detail, Hint: hint, Data: s, FilterText: s.Name}
}

func (p *Plugin) goToProjectSymbol() {
	d := p.activeCode()
	var picker plugin.Picker
	query := ""
	render := func() {
		if picker == nil {
			return
		}
		ranked := cc.RankSymbols(query, p.syms.project, projectSymbolLimit)
		items := make([]plugin.PickItem, len(ranked))
		for i, r := range ranked {
			items[i] = symbolItem(p, r.Symbol, true)
			items[i].Label = r.Symbol.Name
			items[i].Positions = r.Positions
		}
		picker.SetItems(items)
		picker.SetBusy(p.syms.building)
	}
	ask := func() {}
	if d != nil {
		ask = func() { p.workspaceSymbols(d, query, func(syms []cc.Symbol) { p.mergeProjectSymbols(syms); render() }) }
	}
	picker = p.h.Pick(plugin.PickOptions{
		Title: "Go to Symbol in Project", Placeholder: "Type a function, type or method name", Unfiltered: true,
		EmptyText: "No matching symbols",
		OnQuery: func(q string, pk plugin.Picker) {
			picker, query = pk, q
			render()
			ask()
		},
		Preview: func(item plugin.PickItem) []string {
			s := item.Data.(cc.Symbol)
			return p.previewAround(cc.Candidate{Path: s.Path, Pos: s.Select.Start})
		},
		OnAccept: func(item plugin.PickItem) {
			s := item.Data.(cc.Symbol)
			p.jump(s.Path, s.Select, landOnName)
		},
	})
	p.buildProjectSymbols(render)
}

func (p *Plugin) mergeProjectSymbols(extra []cc.Symbol) {
	seen := map[cc.Place]bool{}
	for _, s := range p.syms.project {
		seen[cc.Place{Path: s.Path, Pos: s.Select.Start}] = true
	}
	for _, s := range extra {
		if key := (cc.Place{Path: s.Path, Pos: s.Select.Start}); !seen[key] {
			seen[key] = true
			p.syms.project = append(p.syms.project, s)
		}
	}
}

func (p *Plugin) workspaceSymbols(d plugin.Document, query string, done func([]cc.Symbol)) {
	if query == "" {
		return
	}
	c := p.lsp.clientFor(d)
	if c == nil || c.state != serverReady || c.server == nil {
		return
	}
	server := c.server
	plugin.Async(p.h, func() ([]cc.Symbol, error) {
		ctx, cancel := context.WithTimeout(context.Background(), workspaceSymbolWait)
		defer cancel()
		return server.WorkspaceSymbols(ctx, query)
	}, func(syms []cc.Symbol, err error) {
		if err == nil && len(syms) > 0 {
			done(syms)
		}
	})
}

func (p *Plugin) buildProjectSymbols(then func()) {
	if p.syms.building || (p.syms.project != nil && p.index.fresh() && !p.syms.projectFor.Before(p.index.built)) {
		then()
		return
	}
	p.syms.building = true
	then()
	buffers := p.openBuffers()
	readFile := p.h.FS().ReadFile
	p.index.with(func(files []string) {
		built := p.index.built
		plugin.Async(p.h, func() ([]cc.Symbol, error) {
			return scanProjectSymbols(files, buffers, readFile), nil
		}, func(syms []cc.Symbol, _ error) {
			p.syms.building = false
			p.syms.project, p.syms.projectFor = syms, built
			then()
		})
	})
}

func scanProjectSymbols(files []string, buffers map[string][]string, readFile func(string) ([]byte, error)) []cc.Symbol {
	var out []cc.Symbol
	for i, file := range files {
		if i >= projectSymbolFiles {
			break
		}
		lines, ok := buffers[file]
		if !ok {
			data, err := readFile(file)
			if err != nil || len(data) > projectSymbolBytes || cc.LooksBinary(data) {
				continue
			}
			lines = cc.SplitLines(string(data))
		}
		lang := markdown.DetectLanguage(file, lineAt(lines, 0))
		if lang == markdown.LanguageMarkdown || lang == markdown.LanguageText || !navigable(lang) {
			continue
		}
		for _, s := range cc.Symbols(lang, lines) {
			if s.Kind == cc.SymbolKey || s.Kind == cc.SymbolField {
				continue
			}
			s.Path = file
			out = append(out, s)
		}
	}
	return out
}

func navigable(lang string) bool {
	switch strings.ToLower(lang) {
	case "yaml", "toml", "json", "ini", "xml", "html", "css", "csv":
		return false
	}
	return true
}

func (p *Plugin) registerBreadcrumbs() {
	p.syms.refresh = p.h.Throttle(breadcrumbDelay, func() {
		if d := p.activeCode(); d != nil {
			p.symbolsOf(d)
			p.h.Redraw()
		}
	})
	p.h.AddBreadcrumbProvider(p.crumbs)
}

func (p *Plugin) crumbs(d plugin.Document, pos buffer.Pos) []plugin.Crumb {
	if !isCode(d) || d.Path() == "" {
		return nil
	}
	file := plugin.Crumb{Text: p.rel(d.Path()), Icon: p.h.Icons().ForFile(d.Path()), HasIcon: true, Run: func() { p.goToSymbolIn(nil) }}
	out := []plugin.Crumb{file}
	if d.Buffer().LineCount() > maxBreadcrumbLines {
		return out
	}
	for _, s := range breadcrumbs(p.outlineOf(d), pos) {
		scope := s
		out = append(out, plugin.Crumb{Text: s.Name, Run: func() { p.goToSymbolIn(&scope) }})
	}
	return out
}

func (p *Plugin) outlineOf(d plugin.Document) []cc.Symbol {
	o := &p.syms.outline
	if o.docID == d.ID() && o.version != d.Buffer().Version() && d.Buffer().LineCount() > syncOutlineLines {
		return o.symbols
	}
	return p.symbolsOf(d)
}

const maxBreadcrumbLines = 20_000

const syncOutlineLines = 3000

func breadcrumbs(syms []cc.Symbol, at buffer.Pos) []cc.Symbol {
	var chain []cc.Symbol
	depth := -1
	for _, s := range syms {
		if s.Kind == cc.SymbolField || s.Kind == cc.SymbolVariable && s.Depth > 0 {
			continue
		}
		if s.Range.Start.Line <= at.Line && at.Line <= s.Range.End.Line && s.Depth > depth {
			if len(chain) == 0 && s.Container != "" {
				chain = append(chain, cc.Symbol{Name: s.Container, Depth: -1})
			}
			chain = append(chain, s)
			depth = s.Depth
		}
	}
	return chain
}

func inScope(s cc.Symbol, scope *cc.Symbol) bool {
	if scope == nil {
		return true
	}
	if scope.Depth < 0 {
		return s.Container == scope.Name || s.Name == scope.Name
	}
	if s.Name == scope.Name && s.Range == scope.Range {
		return false
	}
	return !s.Range.Start.Before(scope.Range.Start) && !scope.Range.End.Before(s.Range.End)
}
