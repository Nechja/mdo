package mathlines

import (
	"mdoffice/internal/core/locale"
	"mdoffice/internal/core/settings"
	"mdoffice/internal/core/sheet"
	"mdoffice/internal/core/templates"
	"mdoffice/internal/icons"
	"mdoffice/internal/plugin"
)

const (
	ID     = "mathlines"
	viewID = ID + ".grid"

	optionInlineValues   = "inline_values"
	optionMaxDecimals    = "max_decimals"
	optionMaxColumnWidth = "max_column_width"
	optionTrace          = "trace_references"
)

type Plugin struct {
	h      plugin.Host
	locale locale.Locale

	states  map[int]*docState
	dirty   map[int]plugin.Document
	refresh func()
	grids   map[int]*gridView

	inline         bool
	maxDecimals    int
	maxColumnWidth int
	traceByDefault bool

	commands     []gridCommand
	startAtData  bool
	startAt      *sheet.Ref
	lastFind     string
	hinted       tableHint
	shortSeen    map[int]map[shortKey]int
	shortFlagged map[int]map[shortKey]bool
	follow       map[int][]followOffer
	remembered   map[string]int
	considered   map[int]bool
	quitting     bool
	own          int
}

type tableHint struct {
	doc, first int
	set        bool
}

func New() *Plugin {
	return &Plugin{grids: map[int]*gridView{}, shortSeen: map[int]map[shortKey]int{}, shortFlagged: map[int]map[shortKey]bool{}, considered: map[int]bool{}, follow: map[int][]followOffer{}}
}

func (p *Plugin) Manifest() plugin.Manifest {
	return plugin.Manifest{ID: ID, Name: "Mathlines", Description: "Spreadsheets: markdown tables with formulas, inline results and a grid view", Remembers: []string{sheetHintShown}}
}

func (p *Plugin) Activate(h plugin.Host) {
	p.h = h
	p.locale = locale.FromEnv(h.Getenv, "LC_NUMERIC")
	p.declareOptions()
	p.readOptions()
	h.AddSettingsListener(func(settings.Settings) { p.optionsChanged() })
	p.registerInline()
	h.AddView(plugin.ViewSpec{
		ID: viewID, Name: "Mathlines", Description: "Spreadsheets with formulas", Icon: icons.Sheet,
		NewCommand:  commandNewDocument,
		OpenCommand: commandOpen,
		Available:   p.viewAvailable,
		Detected:    p.hasTables,
		Open:        p.openGrid,
	})
	plugin.TemplateKindsOf(h).Register(h, string(templates.Sheet), func(d plugin.Document) string { p.openCreated(d); return "" })
	p.registerCommands()
	p.registerMenus()
	h.AddDocumentListener(p.reopenGrid)
	h.AddQuitHook(func(done func()) {
		p.quitting = true
		done()
	})
	p.registerCompareNotes()
	h.Post(p.considerActiveGrid)
}

func optionInt(value any, fallback int) int {
	switch v := value.(type) {
	case int:
		return v
	case int64:
		return int(v)
	case float64:
		return int(v)
	}
	return fallback
}

func (p *Plugin) readOptions() {
	p.inline, p.maxDecimals, p.maxColumnWidth, p.traceByDefault = true, sheet.DefaultMaxDecimals, defaultMaxColumn, true
	p.inline = p.h.Options().Bool(optionInlineValues, p.inline)
	p.traceByDefault = p.h.Options().Bool(optionTrace, p.traceByDefault)
	if v, ok := p.h.Options().Value(optionMaxDecimals); ok {
		p.maxDecimals = min(max(0, optionInt(v, p.maxDecimals)), 10)
	}
	if v, ok := p.h.Options().Value(optionMaxColumnWidth); ok {
		p.maxColumnWidth = min(max(minColumnWidth, optionInt(v, p.maxColumnWidth)), maxManualColumn)
	}
}

func (p *Plugin) optionsChanged() {
	inline, decimals, width := p.inline, p.maxDecimals, p.maxColumnWidth
	p.readOptions()
	if inline == p.inline && decimals == p.maxDecimals && width == p.maxColumnWidth {
		return
	}
	for _, d := range p.h.Documents() {
		p.recompute(d)
	}
	for _, g := range p.grids {
		g.adopt(p.tables(g.doc), g.table)
	}
}

func (p *Plugin) numbers(lines []string) sheet.Option {
	return sheet.WithNumbers(sheet.DocumentNumbers(lines, p.locale))
}

func (p *Plugin) tables(d plugin.Document) *tableSet {
	lines := d.Buffer().Lines()
	return parseTables(lines, p.maxDecimals, sheet.WithTabWidth(d.Buffer().Options().TabWidth), p.numbers(lines))
}

func (p *Plugin) activeGrid() *gridView {
	d := p.h.ActiveDocument()
	if d == nil || p.h.ActiveViewID(d) != viewID {
		return nil
	}
	return p.grids[d.ID()]
}

func (p *Plugin) hasTables(d plugin.Document) bool {
	if !d.Markdown().IsMarkdown() {
		return false
	}
	if st := p.states[d.ID()]; st != nil && st.version == d.Buffer().Version() {
		return st.set.count() > 0
	}
	return p.tables(d).count() > 0
}

func (p *Plugin) viewAvailable(d plugin.Document, line int) bool {
	return d.Markdown().IsMarkdown()
}

func (p *Plugin) fail(action string, err error) bool {
	if err != nil {
		p.h.Toast(plugin.ToastError, action+": "+err.Error())
		return false
	}
	return true
}
