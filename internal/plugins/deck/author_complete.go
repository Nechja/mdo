package deck

import (
	"strings"

	"mdoffice/internal/core/buffer"
	"mdoffice/internal/core/fuzzy"
	"mdoffice/internal/icons"
	"mdoffice/internal/plugin"
	"mdoffice/internal/plugins/deck/slide"
)

type authorKind int

const (
	authorName authorKind = iota
	authorValue
	authorDeckKey
	authorDeckValue
)

type authorContext struct {
	kind  authorKind
	line  int
	start int
	key   string
}

type authorCompletion struct {
	shown        bool
	shownDoc     int
	shownAt      authorContext
	dismissed    bool
	dismissedDoc int
	dismissedAt  authorContext
	dismissedPre string
	lastEmpty    bool
}

const authorCompletionLimit = 40

func nameText(s string) bool {
	for i := 0; i < len(s); i++ {
		if !directiveNameByte(s[i]) {
			return false
		}
	}
	return true
}

func multiWord(key string) bool {
	switch strings.TrimPrefix(key, "_") {
	case "bg", "background", "backgroundcolor", "background-color", "band", "bands", "stripe", "stripes", "class":
		return true
	}
	return false
}

func valueStart(line string, from, col int, key string) (int, bool) {
	start := directiveSkipSpaces(line, from)
	if start > col {
		return col, true
	}
	for i := col - 1; i >= start; i-- {
		if directiveValueSeparator(line[i]) {
			return i + 1, multiWord(key)
		}
	}
	return start, true
}

func slideDirectiveContext(line string, col int) (authorContext, bool) {
	before := line[:col]
	open := strings.LastIndex(before, directiveOpen)
	if open < 0 || strings.TrimSpace(line[:open]) != "" {
		return authorContext{}, false
	}
	inner := open + len(directiveOpen)
	segment := before[inner:]
	if strings.Contains(segment, directiveClose) {
		return authorContext{}, false
	}
	nameStart := directiveSkipSpaces(before, inner)
	rest := before[nameStart:]
	colon := strings.IndexByte(rest, ':')
	if colon < 0 {
		if !nameText(rest) {
			return authorContext{}, false
		}
		if nameStart == inner && !strings.Contains(" "+directiveClose, strings.TrimSpace(line[col:])) {
			return authorContext{}, false
		}
		return authorContext{kind: authorName, start: inner}, true
	}
	key := strings.ToLower(strings.TrimSpace(rest[:colon]))
	if !nameText(key) || key == "" {
		return authorContext{}, false
	}
	start, ok := valueStart(line, nameStart+colon+1, col, key)
	return authorContext{kind: authorValue, start: start, key: key}, ok
}

func underDeck(lines func(int) string, line int) bool {
	for i := line - 1; i >= 1; i-- {
		text := lines(i)
		if strings.TrimSpace(text) == "" {
			continue
		}
		if text[0] != ' ' && text[0] != '\t' {
			return strings.EqualFold(strings.TrimSpace(text), "deck:")
		}
	}
	return false
}

func deckKeyContext(line string, col int) (authorContext, bool) {
	before := line[:col]
	indent := directiveSkipSpaces(before, 0)
	if indent == 0 {
		return authorContext{}, false
	}
	rest := before[indent:]
	colon := strings.IndexByte(rest, ':')
	if colon < 0 {
		if !nameText(rest) {
			return authorContext{}, false
		}
		return authorContext{kind: authorDeckKey, start: indent}, true
	}
	key := strings.ToLower(strings.TrimSpace(rest[:colon]))
	if !nameText(key) || key == "" {
		return authorContext{}, false
	}
	start, ok := valueStart(line, indent+colon+1, col, key)
	return authorContext{kind: authorDeckValue, start: start, key: key}, ok
}

func (p *Plugin) authorContextAt(d plugin.Document, pos buffer.Pos) (authorContext, bool) {
	b := d.Buffer()
	line := b.Line(pos.Line)
	if pos.Col > len(line) || !strings.Contains(line[:pos.Col], "<!--") && line == strings.TrimLeft(line, " \t") && !insideComment(d, pos.Line, line) {
		return authorContext{}, false
	}
	if !d.Markdown().IsMarkdown() || inFence(d, pos.Line) {
		return authorContext{}, false
	}
	st := p.state(d)
	if !st.isDeck() {
		return authorContext{}, false
	}
	var ctx authorContext
	var ok bool
	if st.onSlide(pos.Line) {
		ctx, ok = slideDirectiveContext(line, pos.Col)
	} else if st.meta.Deck && pos.Line > 0 && underDeck(b.Line, pos.Line) {
		ctx, ok = deckKeyContext(line, pos.Col)
	}
	ctx.line = pos.Line
	return ctx, ok
}

type author struct {
	p     *Plugin
	state authorCompletion
}

func (p *Plugin) registerCompletion() {
	a := &author{p: p}
	p.h.AddTextInputObserver(a.completeDirective)
}

func (a *author) completeDirective(d plugin.Document, _ string) {
	p := a.p
	b := d.Buffer()
	if b.HasSelection() {
		return
	}
	cur := b.Cursor()
	ctx, ok := p.authorContextAt(d, cur)
	if !ok {
		return
	}
	query := strings.TrimSpace(b.Line(cur.Line)[ctx.start:cur.Col])
	if ctx.kind == authorDeckKey && query == "" {
		return
	}
	state := &a.state
	if p.h.CompletionVisible() && (!state.shown || state.shownDoc == d.ID() && state.shownAt == ctx) {
		return
	}
	if state.dismissed && state.dismissedDoc == d.ID() && state.dismissedAt == ctx && state.dismissedPre == b.Line(cur.Line)[:ctx.start] {
		return
	}
	if len(p.authorItems(ctx, query)) == 0 {
		return
	}
	a.showAuthorCompletion(d, ctx)
}

func (a *author) showAuthorCompletion(d plugin.Document, ctx authorContext) {
	p := a.p
	state := &a.state
	state.dismissed = false
	state.shown, state.shownDoc, state.shownAt = true, d.ID(), ctx
	prefix := d.Buffer().Line(ctx.line)[:ctx.start]
	p.h.ShowCompletion(plugin.Completion{
		Doc: d, Start: buffer.Pos{Line: ctx.line, Col: ctx.start},
		Items: func(query string) []plugin.CompletionItem {
			var items []plugin.CompletionItem
			if now, ok := p.authorContextAt(d, d.Buffer().Cursor()); ok && now == ctx {
				items = p.authorItems(ctx, strings.TrimSpace(query))
			}
			state.lastEmpty = len(items) == 0
			return items
		},
		Accept: func(item plugin.CompletionItem, _ string) {
			state.shown = false
			a.acceptAuthor(d, ctx, item)
		},
		Cancel: func() {
			state.shown = false
			if !state.lastEmpty {
				state.dismissed, state.dismissedDoc, state.dismissedAt, state.dismissedPre = true, d.ID(), ctx, prefix
			}
		},
	})
}

type authorChoice struct {
	name    string
	valued  bool
	closing bool
}

func (p *Plugin) authorOptions(ctx authorContext) []plugin.CompletionItem {
	var out []plugin.CompletionItem
	switch ctx.kind {
	case authorName:
		for _, n := range slide.DirectiveNames() {
			valued := n.Name != "pause" && n.Name != "column"
			out = append(out, plugin.CompletionItem{Label: n.Name, Detail: n.Detail, Data: authorChoice{name: n.Name, valued: valued}})
		}
	case authorDeckKey:
		for _, n := range slide.DeckKeys() {
			out = append(out, plugin.CompletionItem{Label: n.Name, Detail: n.Detail, Data: authorChoice{name: n.Name, valued: true}})
		}
	case authorValue:
		for _, v := range slide.DirectiveValues(strings.TrimPrefix(ctx.key, "_")) {
			out = append(out, plugin.CompletionItem{Label: v, Detail: valueDetail(ctx.key, v), Data: authorChoice{name: v, closing: true}})
		}
	case authorDeckValue:
		values := slide.DirectiveValues(ctx.key)
		if ctx.key == "theme" {
			values = p.themeNames()
		}
		for _, v := range values {
			out = append(out, plugin.CompletionItem{Label: v, Detail: valueDetail(ctx.key, v), Data: authorChoice{name: v}})
		}
	}
	return out
}

func valueDetail(key, value string) string {
	if strings.TrimPrefix(key, "_") == "layout" {
		return layoutDescription(value)
	}
	return ""
}

func (p *Plugin) authorItems(ctx authorContext, query string) []plugin.CompletionItem {
	options := p.authorOptions(ctx)
	ranked := fuzzy.RankFunc(query, len(options), func(i int) string { return options[i].Label }, authorCompletionLimit)
	items := make([]plugin.CompletionItem, 0, len(ranked))
	for _, r := range ranked {
		item := options[r.Index]
		item.Positions = r.Positions
		item.Icon, item.HasIcon = icons.Deck, true
		items = append(items, item)
	}
	return items
}

func (a *author) acceptAuthor(d plugin.Document, ctx authorContext, item plugin.CompletionItem) {
	p := a.p
	choice, ok := item.Data.(authorChoice)
	if !ok {
		return
	}
	b := d.Buffer()
	cur := b.Cursor()
	line := b.Line(cur.Line)
	if cur.Line != ctx.line || cur.Col < ctx.start || cur.Col > len(line) {
		return
	}
	insert := choice.name
	if ctx.kind == authorName && (ctx.start == 0 || line[ctx.start-1] != ' ') {
		insert = " " + insert
	}
	end := cur.Col
	rest := line[end:]
	cursorAfter := -1
	switch {
	case choice.valued:
		insert += ": "
		if strings.HasPrefix(rest, ":") {
			end++
			rest = rest[1:]
		}
		trimmed := strings.TrimLeft(rest, " ")
		if ctx.kind == authorName && !strings.HasPrefix(trimmed, directiveClose) && !strings.Contains(rest, directiveClose) {
			cursorAfter = len(insert)
			insert += " " + directiveClose
		}
	case choice.closing || ctx.kind == authorName:
		if i := strings.Index(rest, directiveClose); i >= 0 {
			cursorAfter = len(insert) + i + len(directiveClose)
		} else {
			insert += " " + directiveClose
			if strings.TrimSpace(rest) == "" {
				end = len(line)
			}
		}
	}
	if cursorAfter < 0 {
		cursorAfter = len(insert)
	}
	b.BreakUndo()
	edit := buffer.Edit{Range: buffer.Range{Start: buffer.Pos{Line: cur.Line, Col: ctx.start}, End: buffer.Pos{Line: cur.Line, Col: end}}, Text: insert}
	if err := d.Apply([]buffer.Edit{edit}); err != nil {
		p.report("Deck", err)
		return
	}
	b.MoveTo(buffer.Pos{Line: cur.Line, Col: ctx.start + cursorAfter}, false)
	b.BreakUndo()
	if !choice.valued {
		return
	}
	next, ok := p.authorContextAt(d, b.Cursor())
	if ok && (next.kind == authorValue || next.kind == authorDeckValue) && len(p.authorItems(next, "")) > 0 {
		a.showAuthorCompletion(d, next)
	}
}
