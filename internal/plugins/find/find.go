package find

import (
	"regexp"
	"strings"
	"time"

	"mdoffice/internal/core/buffer"
	"mdoffice/internal/core/settings"
	"mdoffice/internal/plugin"
)

const (
	ID = "find"

	commandFind            = "find.find"
	commandReplace         = "find.replace"
	commandReplaceEnhanced = "find.replace-enhanced"
	commandNext            = "find.next"
	commandPrevious        = "find.previous"
	commandUseSelection    = "find.use-selection"

	optionWrap    = "wrap"
	optionSeed    = "seed_from_cursor"
	optionHistory = "history"

	defaultHistory   = 50
	largeDocLines    = 5000
	matchLimit       = 9999
	searchDelay      = 150 * time.Millisecond
	editMenuGroup    = 50
	interceptorOrder = 900
)

type flags struct {
	matchCase bool
	wholeWord bool
	regex     bool
	keepCase  bool
}

type Plugin struct {
	h              plugin.Host
	flags          flags
	lastQuery      string
	lastReplace    string
	findHistory    *history
	replaceHistory *history
	bar            *bar
	s              *session
	searchSoon     func()
	recountSoon    func()
	keys           *keyRules
	selfEdit       bool
	lastInserted   string
	autoRegex      bool
}

func New() *Plugin { return &Plugin{} }

func (p *Plugin) Manifest() plugin.Manifest {
	return plugin.Manifest{ID: ID, Name: "Find & Replace", Description: "Incremental find and replace in the Write editor"}
}

func (p *Plugin) Activate(h plugin.Host) {
	p.h = h
	p.declareOptions()
	p.findHistory = newHistory(p.historyLimit())
	p.replaceHistory = newHistory(p.historyLimit())
	p.searchSoon = h.Debounce(searchDelay, p.searchNow)
	p.recountSoon = h.Debounce(searchDelay, p.recountNow)
	p.registerCommands()
	h.AddMenuItems(plugin.MenuEdit, editMenuGroup,
		plugin.CommandItem(commandFind), plugin.CommandItem(commandReplace),
		plugin.CommandItem(commandNext), plugin.CommandItem(commandPrevious),
		plugin.CommandItem(commandUseSelection))
	h.AddDecorator(p.decorate)
	h.AddDocumentListener(p.documentEvent)
	h.AddKeyInterceptor(interceptorOrder, p.interceptReplaceKey)
	h.AddSettingsListener(func(settings.Settings) { p.keys = nil })
}

func (p *Plugin) registerCommands() {
	searchable := func() bool { return p.target() != nil }
	add := func(id, title string, run func(), keys ...string) {
		p.h.AddCommand(plugin.Command{ID: id, Title: title, Category: "Find", Keys: keys, Enabled: searchable, Run: run})
	}
	add(commandFind, "Find…", func() { p.open(false) }, "ctrl+f")
	add(commandReplace, "Replace…", func() { p.open(true) }, "ctrl+r")
	add(commandNext, "Find Next", func() { p.findStep(true) }, "f3")
	add(commandPrevious, "Find Previous", func() { p.findStep(false) }, "shift+f3")
	add(commandUseSelection, "Use Selection for Find", p.useSelection, "ctrl+f3")
	p.h.AddCommand(plugin.Command{
		ID: commandReplaceEnhanced, Title: "Replace…", Category: "Find", Keys: []string{"ctrl+shift+h"},
		Hidden: true, Enabled: searchable, Run: func() { p.open(true) },
	})
}

func (p *Plugin) enhancedKeyboard() bool { return p.h.CommandKeys(commandReplaceEnhanced) != "" }

func (p *Plugin) interceptReplaceKey(d plugin.Document, e plugin.KeyEvent) bool {
	if e.Key != "ctrl+h" || !p.enhancedKeyboard() || p.target() == nil {
		return false
	}
	p.open(true)
	return true
}

func (p *Plugin) boolOption(key string, fallback bool) bool {
	if v, ok := p.h.Option(key); ok {
		if b, ok := v.(bool); ok {
			return b
		}
	}
	return fallback
}

func (p *Plugin) historyLimit() int {
	v, _ := p.h.Option(optionHistory)
	switch n := v.(type) {
	case int64:
		return max(1, int(n))
	case int:
		return max(1, n)
	case float64:
		return max(1, int(n))
	}
	return defaultHistory
}

func (p *Plugin) wraps() bool { return p.boolOption(optionWrap, true) }

func (p *Plugin) target() plugin.Document {
	d := p.h.ActiveDocument()
	if d == nil || p.h.ActiveViewID(d) != "" {
		return nil
	}
	return d
}

func (p *Plugin) findOptions() buffer.FindOptions {
	o := buffer.FindOptions{Regex: p.flags.regex, WholeWord: p.flags.wholeWord}
	if p.flags.matchCase {
		o.Case = buffer.CaseSensitive
	}
	return o
}

func (p *Plugin) seed(d plugin.Document, fromCursor bool) (text string, multiline bool) {
	b := d.Buffer()
	if b.HasSelection() {
		r := b.Selection().Range()
		if r.Start.Line != r.End.Line {
			return "", true
		}
		return p.literal(b.SelectedText()), false
	}
	if !fromCursor || !p.boolOption(optionSeed, true) {
		return "", false
	}
	return p.literal(b.WordAt(b.Cursor())), false
}

func (p *Plugin) literal(text string) string {
	if p.flags.regex {
		return regexp.QuoteMeta(text)
	}
	return text
}

func (p *Plugin) open(withReplace bool) {
	d := p.target()
	if d == nil {
		return
	}
	fresh := p.bar == nil
	seed, multiline := p.seed(d, fresh)
	if seed != "" && p.autoRegex {
		p.dropAutoRegex()
		seed, multiline = p.seed(d, fresh)
	}
	if fresh {
		p.showBar(d)
	}
	if p.s.doc.ID() != d.ID() {
		p.retarget(d)
	}
	b := p.bar
	b.expanded = withReplace || (!fresh && b.expanded)
	if multiline {
		p.setScope(d.Buffer().Selection().Range())
	}
	if seed != "" {
		b.find.SetValue(seed)
	}
	b.find.SelectAll()
	b.focused, b.item = true, itemFind
	if withReplace && b.find.Value() != "" {
		b.item = itemReplace
		b.replace.SelectAll()
	}
	p.h.FocusEditor()
	p.findHistory.rewind()
	p.replaceHistory.rewind()
	p.rebuildQuery()
	p.searchNow()
}

func (p *Plugin) showBar(d plugin.Document) {
	b := newBar(p)
	b.find.SetValue(p.lastQuery)
	b.replace.SetValue(p.lastReplace)
	p.bar, p.s = b, &session{doc: d}
	p.dock(b, plugin.AnchorEditorTopRight)
}

func (p *Plugin) dock(b *bar, anchor plugin.Anchor) {
	if b.handle != nil {
		b.moving = true
		b.handle.Close()
		b.moving = false
	}
	b.anchor = anchor
	b.handle = p.h.OpenOverlay(plugin.Overlay{
		Component: b, Anchor: anchor, KeepOnEsc: true, Measure: b.measure,
		OnClose: func() {
			if p.bar == b && !b.moving {
				p.bar, p.s = nil, nil
			}
		},
	})
}

func (p *Plugin) flipDock() {
	anchor := plugin.AnchorEditorBottomRight
	if p.bar.anchor == anchor {
		anchor = plugin.AnchorEditorTopRight
	}
	p.bar.flipped = true
	p.dock(p.bar, anchor)
}

func (p *Plugin) close(selectMatch bool) {
	b, s := p.bar, p.s
	if b == nil {
		return
	}
	p.findHistory.add(b.find.Value())
	p.lastReplace = b.replace.Value()
	p.bar, p.s = nil, nil
	b.handle.Close()
	buf := s.doc.Buffer()
	if selectMatch && s.hasCurrent && s.onCurrent(buf) {
		buf.SetSelection(buffer.Selection{Anchor: s.current.Start, Head: s.current.End})
	}
	p.h.FocusEditor()
}

func (p *Plugin) syncTarget() {
	if p.s == nil {
		return
	}
	d := p.target()
	switch {
	case d == nil:
		p.close(false)
	case d.ID() != p.s.doc.ID():
		p.retarget(d)
	}
}

func (p *Plugin) retarget(d plugin.Document) {
	p.s = &session{doc: d, generation: p.s.generation}
	p.rebuildQuery()
	p.recountNow()
}

func (p *Plugin) documentEvent(e plugin.DocumentEvent) {
	if p.s == nil {
		return
	}
	switch e.Kind {
	case plugin.DocumentActivated:
		p.syncTarget()
	case plugin.DocumentClosed:
		p.h.Post(p.syncTarget)
	case plugin.DocumentChanged:
		if e.Doc.ID() == p.s.doc.ID() {
			p.documentEdited(e.Change)
		}
	}
}

func (p *Plugin) useSelection() {
	d := p.target()
	if d == nil {
		return
	}
	text, multiline := p.seed(d, true)
	if text != "" && p.autoRegex {
		p.dropAutoRegex()
		text, multiline = p.seed(d, true)
	}
	if text == "" {
		if multiline {
			p.h.SetStatusMessage("Find uses a selection within one line")
		}
		return
	}
	p.lastQuery = text
	p.findHistory.add(text)
	if p.bar != nil {
		p.bar.find.SetValue(text)
		p.queryChanged()
		return
	}
	p.h.SetStatusMessage("Find: " + strings.TrimSpace(text))
}

func (p *Plugin) findStep(forward bool) {
	if p.target() == nil {
		return
	}
	if p.s != nil {
		p.syncTarget()
	}
	switch {
	case p.s != nil:
		p.findHistory.add(p.s.pattern)
		p.step(forward)
	case p.lastQuery == "":
		p.open(false)
	default:
		p.stepWithoutBar(forward)
	}
}

func (p *Plugin) stepWithoutBar(forward bool) {
	d := p.target()
	q, err := buffer.Compile(p.lastQuery, p.findOptions())
	if err != nil {
		p.h.SetStatusMessage(patternProblem(err))
		return
	}
	b := d.Buffer()
	selected := b.Selection().Range()
	var r buffer.Range
	var ok bool
	switch {
	case !forward:
		r, ok = prevMatch(b, q, selected.Start, wholeDocument(b), p.wraps())
	case selected.Empty():
		r, ok = nextMatch(b, q, selected.Start, wholeDocument(b), p.wraps())
	default:
		r, ok = nextAfter(b, q, selected, wholeDocument(b), p.wraps())
	}
	if ok && forward && r.Empty() && selected.Empty() && r.Start == selected.Start {
		r, ok = nextAfter(b, q, r, wholeDocument(b), p.wraps())
	}
	if !ok {
		p.h.SetStatusMessage("No results for " + p.lastQuery)
		return
	}
	b.SetSelection(buffer.Selection{Anchor: r.Start, Head: r.End})
	if _, _, visible := p.h.CursorScreenPosition(); !visible {
		p.h.RevealRange(d, r)
	}
}
