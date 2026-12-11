package deck

import (
	"fmt"
	"mdoffice/internal/core/locale"
	"mdoffice/internal/core/sheet"
	"mdoffice/internal/core/templates"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"

	"mdoffice/internal/core/buffer"
	"mdoffice/internal/core/markdown"
	"mdoffice/internal/core/theme"
	"mdoffice/internal/icons"
	"mdoffice/internal/plugin"
	"mdoffice/internal/plugins/deck/slide"
)

const (
	ID            = "deck"
	viewID        = ID + ".present"
	panelID       = ID + ".slides"
	smallDocument = 2000
	rescanDelay   = 200 * time.Millisecond
	longSlide     = 200
	parsedLimit   = 2000
	pagesLimit    = 1500
)

type startMode int

const (
	startAtLine startMode = iota
	startAtFirst
	startInOverview
)

type Plugin struct {
	h       plugin.Host
	docs    map[int]*docState
	parsed  map[parsedKey]*slide.Slide
	pages   map[pageKey]*slide.Page
	panel   *slidesPanel
	start   startMode
	refresh func()
	said    saidStatus
	title   titlePlaceholder

	stage           *presenter
	payloads        map[uint32][]byte
	payloadBytes    int
	pictureStates   map[string]*pictureState
	pictureEpoch    uint64
	picturesChecked time.Time
	pinnedBytes     int
	exported        map[string]bool
	decks           map[int]bool
	diagrams        map[string]*drawnDiagram
	drawing         int
	embeds          map[string][]string
}

type titlePlaceholder struct {
	doc     int
	line    int
	version uint64
	set     bool
}

type saidStatus struct {
	doc     int
	version uint64
	set     bool
}

type docState struct {
	dir       string
	path      string
	version   uint64
	lines     []string
	meta      slide.Meta
	slides    []markdown.Slide
	styles    []slide.Style
	numbers   locale.Locale
	queued    bool
	scanning  bool
	presented bool
}

type parsedKey struct {
	text    string
	first   bool
	align   slide.Align
	numbers sheet.NumberStyle
	build   string
}

type pageKey struct {
	slide         *slide.Slide
	width, height int
	theme         *theme.Theme
	icons         string
	thumbnail     bool
	byline        string
	dir           string
	style         slide.Style
	pictures      uint64
}

func New() *Plugin {
	return &Plugin{docs: map[int]*docState{}, parsed: map[parsedKey]*slide.Slide{}, pages: map[pageKey]*slide.Page{}, payloads: map[uint32][]byte{}, pictureStates: map[string]*pictureState{}, exported: map[string]bool{}, decks: map[int]bool{}, diagrams: map[string]*drawnDiagram{}, embeds: map[string][]string{}}
}

func (p *Plugin) Manifest() plugin.Manifest {
	return plugin.Manifest{ID: ID, Name: "Deck", Description: "Presentations: markdown slides separated by --- lines"}
}

func (p *Plugin) Activate(h plugin.Host) {
	p.h = h
	p.refresh = h.Debounce(rescanDelay, p.rescanStale)
	h.AddView(plugin.ViewSpec{
		ID: viewID, Name: "Deck", Description: "Slide shows you can present", Icon: icons.Deck, NewCommand: cmdNewPresentation,
		Available: func(d plugin.Document, _ int) bool { return d.Markdown().IsMarkdown() },
		Open:      func(d plugin.Document, line int) plugin.DocumentView { return p.openPresenter(d, line) },
	})
	plugin.TemplateKindsOf(h).Handle(string(templates.Deck), p.openCreated)
	h.AddDocumentListener(func(e plugin.DocumentEvent) {
		switch e.Kind {
		case plugin.DocumentClosed:
			delete(p.docs, e.Doc.ID())
			delete(p.decks, e.Doc.ID())
		case plugin.DocumentChanged:
			p.unsayAfterChange(e.Doc)
			p.documentChanged(e.Doc, e.Change)
		case plugin.DocumentSaved:
			p.forgetEmbeds()
		}
	})
	h.AddVaultListener(p.forgetEmbeds)
	h.AddKeyInterceptor(titleKeyPriority, p.typeOverTitle)
	h.AddPasteInterceptor(p.pasteOverTitle)
	p.registerCommands()
	p.registerTalkLength()
	p.registerMenus()
	p.registerPanel()
	h.AddDecorator(p.decorateLine)
	h.AddStatusSegment(plugin.StatusSegment{
		ID: ID + ".position", Side: plugin.SideRight, Priority: plugin.StatusPriorityDocumentPart,
		Text:    p.statusText,
		OnClick: func() { p.present(startInOverview) },
	})
}

func snapshot(b *buffer.Buffer) []string {
	lines := make([]string, b.LineCount())
	for i := range lines {
		lines[i] = b.Line(i)
	}
	return lines
}

func (p *Plugin) compute(d plugin.Document) *docState {
	b := d.Buffer()
	st := &docState{version: b.Version(), lines: snapshot(b), dir: documentDir(d), path: d.Path(), numbers: p.numbers()}
	st.outline()
	p.docs[d.ID()] = st
	return st
}

func (p *Plugin) state(d plugin.Document) *docState {
	st := p.outlined(d)
	st.presented = p.decks[d.ID()]
	return st
}

func (p *Plugin) outlined(d plugin.Document) *docState {
	st := p.docs[d.ID()]
	b := d.Buffer()
	if st != nil && st.version == b.Version() {
		return st
	}
	if b.LineCount() <= smallDocument {
		return p.compute(d)
	}
	if st == nil {
		st = &docState{dir: documentDir(d), path: d.Path(), numbers: p.numbers(), version: b.Version() - 1, lines: snapshot(b), meta: slide.Meta{Paginate: true}, slides: []markdown.Slide{{Last: b.LineCount() - 1}}}
		p.docs[d.ID()] = st
	}
	p.queue(st)
	return st
}

func (p *Plugin) queue(st *docState) {
	if !st.queued {
		st.queued = true
		p.refresh()
	}
}

func (p *Plugin) fresh(d plugin.Document) *docState {
	st := p.docs[d.ID()]
	if st == nil || st.version != d.Buffer().Version() {
		st = p.compute(d)
	}
	st.presented = p.decks[d.ID()]
	return st
}

func (p *Plugin) documentChanged(d plugin.Document, c buffer.Change) {
	st := p.docs[d.ID()]
	b := d.Buffer()
	if st == nil || b.LineCount() <= smallDocument && len(st.lines) <= smallDocument {
		return
	}
	if !st.patch(b, c) {
		delete(p.docs, d.ID())
		return
	}
	st.queued = true
	p.refresh()
}

func (st *docState) patch(b *buffer.Buffer, c buffer.Change) bool {
	first, oldLast, newLast := c.FirstLine, c.OldLastLine, c.NewLastLine
	if first < 0 || oldLast < first-1 || newLast < first-1 || oldLast >= len(st.lines) || newLast >= b.LineCount() {
		return false
	}
	if len(st.lines)+newLast-oldLast != b.LineCount() {
		return false
	}
	changed := make([]string, newLast-first+1)
	for i := range changed {
		changed[i] = b.Line(first + i)
	}
	st.lines = slices.Replace(st.lines, first, oldLast+1, changed...)
	delta := newLast - oldLast
	if delta == 0 {
		return true
	}
	for i := range st.slides {
		s := &st.slides[i]
		switch {
		case s.First > oldLast:
			s.First += delta
			s.Last += delta
		case s.Last >= oldLast:
			s.Last = max(s.Last+delta, s.First-1)
		}
	}
	return true
}

func (p *Plugin) rescanStale() {
	for _, d := range p.h.Documents() {
		st := p.docs[d.ID()]
		if st == nil || st.scanning || st.version == d.Buffer().Version() {
			continue
		}
		p.rescan(d, st)
	}
}

func (p *Plugin) rescan(d plugin.Document, st *docState) {
	b := d.Buffer()
	id := d.ID()
	next := &docState{dir: documentDir(d), path: d.Path(), version: b.Version(), lines: snapshot(b), numbers: p.numbers()}
	st.scanning = true
	plugin.Async(p.h, func() (*docState, error) {
		next.outline()
		return next, nil
	}, func(next *docState, _ error) {
		if p.docs[id] != st {
			return
		}
		st.scanning = false
		if d.Buffer().Version() != next.version {
			p.refresh()
			return
		}
		p.docs[id] = next
		p.h.Redraw()
	})
}

func (st *docState) outline() {
	st.meta, st.slides = slide.Outline(st.lines, st.numbers)
	st.styles = slide.StyleCascade(st.lines, st.slides, st.meta)
}

func (st *docState) inherited(i int) slide.Style {
	if i < 0 || i >= len(st.styles) {
		return st.meta.Style
	}
	return st.styles[i]
}

func (st *docState) slideAt(line int) int {
	return markdown.SlideAt(st.slides, line)
}

func (st *docState) count() int { return len(st.slides) }

func (p *Plugin) slideTitle(st *docState, i int) string {
	if i < 0 || i >= len(st.slides) {
		return ""
	}
	if t := st.slides[i].Title; t != "" {
		return t
	}
	if s := p.parsedSlide(st, i, true); s != nil && s.Title != "" {
		return s.Title
	}
	return "Empty slide"
}

func (st *docState) separatorSlide(line int) (int, bool) {
	i := sort.Search(len(st.slides), func(i int) bool { return st.slides[i].First > line })
	if i < 1 || i >= len(st.slides) || st.slides[i].First != line+1 {
		return 0, false
	}
	return i, true
}

func (p *Plugin) parsedSlide(st *docState, index int, preview bool) *slide.Slide {
	if index < 0 || index >= len(st.slides) {
		return nil
	}
	body := p.withEmbeds(st, slide.Body(st.lines, st.slides[index]))
	if preview && len(body) > longSlide {
		body = body[:longSlide]
	}
	inherited := st.inherited(index)
	key := parsedKey{text: strings.Join(body, "\n"), first: index == 0, align: st.meta.Align, numbers: st.meta.Numbers, build: inherited.Value(slide.KeyBuild)}
	s, ok := p.parsed[key]
	if !ok {
		if len(p.parsed) >= parsedLimit {
			p.parsed = map[parsedKey]*slide.Slide{}
			p.pages = map[pageKey]*slide.Page{}
		}
		s = slide.ParseOne(body, index, st.slides[index], st.meta, inherited)
		p.parsed[key] = s
	}
	return s
}

func (p *Plugin) page(st *docState, index, width, height int, thumbnail bool) *slide.Page {
	s := p.parsedSlide(st, index, thumbnail)
	if s == nil {
		return nil
	}
	p.recheckPictures(false)
	th := p.h.Theme()
	style := p.styleOf(st, index)
	key := pageKey{slide: s, width: width, height: height, theme: th, icons: p.h.Icons().Kind(), thumbnail: thumbnail, dir: st.dir, style: style, pictures: p.pictureEpoch}
	if index == 0 {
		key.byline = st.meta.Author + "\x00" + st.meta.Date
	}
	page, ok := p.pages[key]
	if !ok {
		if len(p.pages) >= pagesLimit {
			p.pages = map[pageKey]*slide.Page{}
		}
		page = slide.Render(s, slide.Options{Width: width, Height: height, Theme: th, Icons: p.h.Icons(), Meta: st.meta, Style: style, Thumbnail: thumbnail, Picture: p.pictureResolver(st.dir), Diagram: p.drawDiagram})
		p.pages[key] = page
	}
	return page
}

func (p *Plugin) styleOf(st *docState, index int) slide.Style {
	inherited := st.inherited(index)
	if s := p.parsedSlide(st, index, false); s != nil {
		return s.Spot.Over(inherited)
	}
	return inherited
}

func (p *Plugin) deckTheme(meta slide.Meta) (*theme.Theme, bool) {
	name := strings.TrimSpace(meta.Theme)
	if name == "" {
		return nil, false
	}
	themes := p.h.Themes()
	dark := p.h.Theme().Dark
	if p.stage != nil && !p.stage.closed {
		dark = p.stage.dark
	}
	explicit := strings.HasSuffix(name, "-dark") || strings.HasSuffix(name, "-light")
	if t, ok := themes.Get(theme.CounterpartID(name, dark)); ok && !explicit {
		return t, true
	}
	if t, ok := themes.Get(theme.NormalizeID(name)); ok {
		return t, true
	}
	for _, id := range []string{theme.CounterpartID(name, dark), theme.CounterpartID(name, !dark)} {
		if t, ok := themes.Get(id); ok {
			return t, true
		}
	}
	return nil, false
}

func (p *Plugin) statusText() string {
	d := p.h.ActiveDocument()
	if d == nil || !d.Markdown().IsMarkdown() {
		return ""
	}
	st := p.state(d)
	if st.count() < 2 {
		return ""
	}
	return fmt.Sprintf("Slide %d/%d", st.slideAt(d.Buffer().Cursor().Line)+1, st.count())
}

const underlineAdvice = "heading underline, not a slide break"

func dashes(line string) bool {
	t := strings.TrimSpace(line)
	return len(t) >= 3 && strings.Trim(t, "-") == ""
}

func (p *Plugin) underlineAt(d plugin.Document, st *docState, line int) bool {
	if line < 1 || line >= len(st.lines) || !dashes(st.lines[line]) {
		return false
	}
	if d.Markdown().Info(line).Block != markdown.BlockSetextUnderline {
		return false
	}
	return st.clearlyDeck() || headingFollows(st.lines, line+1)
}

func headingFollows(lines []string, from int) bool {
	for _, line := range lines[min(from, len(lines)):] {
		if t := strings.TrimSpace(line); t != "" {
			return strings.HasPrefix(t, "# ") || strings.HasPrefix(t, "## ") || strings.HasPrefix(t, "### ")
		}
	}
	return false
}

func (p *Plugin) underlineNear(d plugin.Document, line int) (int, bool) {
	st := p.fresh(d)
	for _, candidate := range []int{line, line + 1} {
		if p.underlineAt(d, st, candidate) {
			return candidate, true
		}
	}
	return 0, false
}

func (p *Plugin) fixSlideBreak(d plugin.Document, line int) {
	b := d.Buffer()
	if line < 1 || line >= b.LineCount() {
		return
	}
	if err := d.ReplaceLines(line, line, []string{"", b.Line(line)}); err != nil {
		p.report("Deck", err)
		return
	}
	p.h.RevealPosition(d, buffer.Pos{Line: line + 1})
	p.h.FocusEditor()
	p.say(d, fmt.Sprintf("Slide %d now starts after this line", p.fresh(d).slideAt(line+2)+1))
}

func (p *Plugin) warn(text string) plugin.LineDecorations {
	if text == "" {
		return plugin.LineDecorations{}
	}
	return plugin.LineDecorations{
		EndOfLine: []plugin.Annotation{{Text: text, Role: theme.GutterWarning}},
		Gutter:    []plugin.GutterMark{{Glyph: p.h.Icons().Glyph(icons.Warning), Role: theme.GutterWarning}},
	}
}

func (p *Plugin) directiveProblem(d plugin.Document, st *docState, line int) string {
	if line < 0 || line >= len(st.lines) {
		return ""
	}
	text := st.lines[line]
	if !strings.Contains(text, "<!--") && !strings.Contains(text, ":") || inFence(d, line) {
		return ""
	}
	if len(st.slides) > 0 && line < st.slides[0].First {
		if !st.meta.Deck {
			return ""
		}
		key, value, problem := slide.MetaProblem(text)
		if key == "theme" && value != "" && st.meta.Theme == value {
			if _, ok := p.deckTheme(st.meta); !ok {
				return "unknown theme " + strconv.Quote(value) + ", the current theme is used"
			}
		}
		return problem
	}
	if !strings.Contains(text, "<!--") {
		return ""
	}
	return slide.DirectiveProblem(text)
}

func (p *Plugin) decorateLine(d plugin.Document, line int) plugin.LineDecorations {
	if !d.Markdown().IsMarkdown() {
		return plugin.LineDecorations{}
	}
	st := p.state(d)
	index, ok := st.separatorSlide(line)
	if !ok {
		if p.underlineAt(d, st, line) {
			return p.warn(underlineAdvice + " " + slide.GlyphsFor(p.h.Icons()).Separator + " add a blank line above")
		}
		dec := p.warn(p.directiveProblem(d, st, line))
		dec.Merge(p.directiveSpans(d, st, line))
		return dec
	}
	g := slide.GlyphsFor(p.h.Icons())
	label := fmt.Sprintf("Slide %d %s %s", index+1, g.Separator, p.shorten(p.slideTitle(st, index), 48))
	return plugin.LineDecorations{EndOfLine: []plugin.Annotation{
		{Text: label, Role: theme.TextMuted},
		{Text: strings.Repeat(g.Rule, 400), Role: theme.MDHorizontalRule},
	}}
}

func (p *Plugin) shorten(s string, limit int) string {
	r := []rune(s)
	if len(r) <= limit {
		return s
	}
	return strings.TrimSpace(string(r[:limit-1])) + p.h.Icons().Glyph(icons.Ellipsis)
}

func (p *Plugin) report(action string, err error) {
	if err != nil {
		p.h.Toast(plugin.ToastError, action+": "+err.Error())
	}
}

func (p *Plugin) numbers() locale.Locale {
	if p.h == nil {
		return locale.Locale{}
	}
	return locale.FromEnv(p.h.Getenv, "LC_NUMERIC")
}
