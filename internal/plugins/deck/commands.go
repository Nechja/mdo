package deck

import (
	"strconv"

	"mdoffice/internal/core/buffer"
	"mdoffice/internal/plugin"
)

const starterDeck = `# Presentation title

## A subtitle worth reading

Your name

---

## First point

- One idea per slide
- Press F5 to present, Esc to come back
- Alt+Shift+N adds a slide after this one

<!-- notes: Speaker notes live in comments like this one. -->

---

## Second point

1. Slides are separated by --- lines
2. Everything stays plain markdown
3. Set Talk Length… adds a timer to rehearse against
`

const (
	cmdPresent         = ID + ".present"
	cmdPresentCurrent  = ID + ".present-current"
	cmdOverview        = ID + ".overview"
	cmdNewSlide        = ID + ".new-slide"
	cmdDuplicateSlide  = ID + ".duplicate-slide"
	cmdDeleteSlide     = ID + ".delete-slide"
	cmdMoveSlideUp     = ID + ".move-slide-up"
	cmdMoveSlideDown   = ID + ".move-slide-down"
	cmdNewPresentation = ID + ".new-presentation"
	cmdExportHTML      = ID + ".export-html"
	cmdExportPDF       = ID + ".export-pdf"
	cmdTogglePanel     = ID + ".toggle-panel"
	cmdFocusPanel      = ID + ".focus-panel"
	cmdFixSlideBreak   = ID + ".fix-slide-break"
	cmdFixDirective    = ID + ".fix-directive"
	cmdSlideLayout     = ID + ".slide-layout"
	cmdSlideBackground = ID + ".slide-background"
	cmdNewExample      = ID + ".new-example-presentation"
	cmdSlideElement    = ID + ".slide-element"
	cmdSlideFromLayout = ID + ".new-slide-from-layout"
	cmdSlideTransition = ID + ".slide-transition"
	cmdDeckStyle       = ID + ".deck-style"
	cmdExportSlides    = ID + ".export"
	category           = "Deck"
)

func (p *Plugin) hasDocument() bool {
	d := p.h.ActiveDocument()
	return d != nil && d.Markdown().IsMarkdown()
}

func (p *Plugin) plainDocument() bool { return p.hasDocument() && !p.writingClearDeck() }

func (p *Plugin) writing() bool {
	d := p.h.ActiveDocument()
	if d == nil || !d.Markdown().IsMarkdown() {
		return false
	}
	view := p.h.ActiveViewID(d)
	return view == "" || view == viewID
}

func (p *Plugin) writingDeck() bool {
	if !p.writing() {
		return false
	}
	st := p.state(p.h.ActiveDocument())
	return st.count() >= 2 || st.meta.Deck
}

func (p *Plugin) writingClearDeck() bool {
	if !p.writing() {
		return false
	}
	d := p.h.ActiveDocument()
	return p.decks[d.ID()] || p.state(d).clearlyDeck()
}

func (p *Plugin) documentCommand(id, title string, run func(d plugin.Document), keys ...string) {
	p.slideCommand(id, title, p.hasDocument, run, keys...)
}

func (p *Plugin) slideCommand(id, title string, enabled func() bool, run func(d plugin.Document), keys ...string) {
	p.categorized(category, id, title, enabled, run, keys...)
}

var commandKeywords = map[string][]string{
	cmdDeckStyle:    {"theme", "look", "colours", "colors"},
	cmdFromDocument: {"convert", "slides", "deck", "presentation"},
	cmdSlideElement: {"speaker notes", "notes"},
}

var preferredInDecks = map[string]bool{cmdExportSlides: true, cmdExportHTML: true, cmdExportPDF: true}

func (p *Plugin) categorized(group, id, title string, enabled func() bool, run func(d plugin.Document), keys ...string) {
	var preferred func() bool
	if preferredInDecks[id] {
		preferred = p.writingClearDeck
	}
	p.h.AddCommand(plugin.Command{
		ID: id, Title: title, Category: group, Keys: keys, Keywords: commandKeywords[id], Enabled: enabled, Preferred: preferred,
		Run: func() {
			if d := p.h.ActiveDocument(); d != nil {
				run(d)
			}
		},
	})
}

func (p *Plugin) registerCommands() {
	p.documentCommand(cmdPresent, "Present from First Slide", func(plugin.Document) { p.present(startAtFirst) }, "f5")
	p.documentCommand(cmdPresentCurrent, "Present from Current Slide", func(plugin.Document) { p.present(startAtLine) }, "shift+f5")
	p.documentCommand(cmdOverview, "Slide Overview", func(plugin.Document) { p.present(startInOverview) })
	p.slideCommand(cmdNewSlide, "New Slide", p.writing, func(d plugin.Document) { p.newSlide(d, p.currentSlide(d)) }, "alt+shift+n")
	p.slideCommand(cmdDuplicateSlide, "Duplicate Slide", p.writingDeck, func(d plugin.Document) { p.duplicateSlide(d, p.currentSlide(d)) })
	p.slideCommand(cmdDeleteSlide, "Delete Slide", p.writingDeck, func(d plugin.Document) { p.deleteSlide(d, p.currentSlide(d)) }, "alt+shift+x")
	p.slideCommand(cmdMoveSlideUp, "Move Slide Up", p.writingDeck, func(d plugin.Document) { p.moveSlide(d, p.currentSlide(d), -1) })
	p.slideCommand(cmdMoveSlideDown, "Move Slide Down", p.writingDeck, func(d plugin.Document) { p.moveSlide(d, p.currentSlide(d), 1) })
	p.documentCommand(cmdExportHTML, "Export Slides as HTML", p.exportHTML)
	p.documentCommand(cmdExportPDF, "Export Slides as PDF", p.exportPDF)
	p.h.AddCommand(plugin.Command{ID: cmdExportSlides, Title: "Export Slides…", Category: category, Hidden: true, Enabled: p.hasDocument, Run: func() { p.h.RunCommand("export.open") }})
	p.slideCommand(cmdFromDocument, "New Presentation from This Document…", p.plainDocument, p.newFromDocument)
	p.slideCommand(cmdFixSlideBreak, "Turn Heading Underline into Slide Break", p.underlineAtCursor, p.fixSlideBreakAtCursor)
	p.h.AddContextMenu(plugin.ContextEditor, func(ctx plugin.ContextInfo) []plugin.MenuItem {
		if ctx.Doc == nil {
			return nil
		}
		line, ok := p.underlineNear(ctx.Doc, ctx.Pos.Line)
		if !ok {
			return nil
		}
		return []plugin.MenuItem{plugin.ActionItem("Make This a Slide Break", func() { p.fixSlideBreak(ctx.Doc, line) })}
	})
	p.categorized(plugin.MenuFormat, cmdFixDirective, "Fix Slide Directive", p.fixableAtCursor, func(d plugin.Document) { p.applyDirectiveFix(d, d.Buffer().Cursor().Line) })
	p.h.AddContextMenu(plugin.ContextEditor, p.fixMenu)
	p.categorized(plugin.MenuFormat, cmdSlideLayout, "Slide Layout…", p.writing, p.pickLayout)
	p.categorized(plugin.MenuFormat, cmdSlideBackground, "Slide Background…", p.writing, p.pickBackground)
	a := &author{p: p}
	a.snip.p = p
	a.registerCompletion()
	a.snip.register()
	p.categorized(plugin.MenuInsert, cmdSlideFromLayout, "New Slide from Layout…", p.writing, a.pickNewSlide)
	p.categorized(plugin.MenuInsert, cmdSlideElement, "Slide Element…", p.writing, a.pickElement)
	p.categorized(plugin.MenuFormat, cmdSlideTransition, "Slide Transition…", p.writing, a.pickTransition)
	p.categorized(plugin.MenuFormat, cmdDeckStyle, "Deck Style…", p.writing, a.pickDeckStyle)
	p.h.AddContextMenu(plugin.ContextEditor, a.slideMenu)
	p.h.AddHoverProvider(p.directiveHover)
	p.h.AddCommand(plugin.Command{ID: cmdNewPresentation, Title: "New Presentation", Category: category, Keywords: []string{"deck", "slides"}, Run: p.newPresentation})
	p.h.AddCommand(plugin.Command{ID: cmdNewExample, Title: "New Example Presentation", Category: category, Run: p.newExamplePresentation})
	p.h.AddCommand(plugin.Command{
		ID: cmdTogglePanel, Title: "Slides Panel", Category: category,
		Checked: func() bool { return p.h.PanelVisible(panelID) },
		Run:     func() { p.h.TogglePanel(panelID) },
	})
	p.h.AddCommand(plugin.Command{ID: cmdFocusPanel, Title: "Focus Slides Panel", Category: category, Run: func() { p.h.FocusPanel(panelID) }})
}

func (p *Plugin) registerMenus() {
	h := p.h
	h.AddMenuItems(plugin.MenuFile, 12, plugin.CommandItem(cmdNewPresentation), plugin.CommandItem(cmdNewExample))
	h.AddMenuItems(plugin.MenuEdit, 35, p.inDecks(plugin.CommandItem(cmdDeleteSlide)))
	h.AddMenuItems(plugin.MenuFormat, 70, p.inDecks(plugin.Submenu("Slides",
		plugin.CommandItem(cmdDeckStyle), plugin.CommandItem(cmdSlideTransition), plugin.CommandItem(cmdSlideLayout), plugin.CommandItem(cmdSlideBackground),
	)))
	fromLayout := plugin.CommandItem(cmdSlideFromLayout)
	fromLayout.Title = "Slide from Layout…"
	h.AddMenuItems(plugin.MenuInsert, 60, plugin.CommandItem(cmdNewSlide), fromLayout, plugin.CommandItem(cmdSlideElement))
	presentItem := plugin.CommandItem(cmdPresent)
	presentItem.Title = "Present"
	h.AddMenuItems(plugin.MenuView, 24, presentItem, plugin.CommandItem(cmdTogglePanel))
	h.AddMenuItems(plugin.MenuGo, 20, plugin.CommandItem(cmdFocusPanel))
	h.AddMenuItems(plugin.MenuTools, 30, plugin.Submenu("Deck",
		plugin.CommandItem(cmdPresent), plugin.CommandItem(cmdPresentCurrent), plugin.CommandItem(cmdOverview),
		plugin.Separator(),
		plugin.CommandItem(cmdNewSlide), plugin.CommandItem(cmdSlideFromLayout), plugin.CommandItem(cmdDuplicateSlide), plugin.CommandItem(cmdDeleteSlide),
		plugin.CommandItem(cmdMoveSlideUp), plugin.CommandItem(cmdMoveSlideDown), plugin.CommandItem(cmdFixSlideBreak),
		plugin.Separator(),
		plugin.CommandItem(cmdSlideElement), plugin.CommandItem(cmdSlideLayout), plugin.CommandItem(cmdSlideBackground),
		plugin.CommandItem(cmdSlideTransition), plugin.CommandItem(cmdDeckStyle), plugin.CommandItem(cmdFixDirective), plugin.CommandItem(cmdTalkLength),
		plugin.Separator(),
		plugin.CommandItem(cmdTogglePanel), plugin.CommandItem("export.open"), plugin.CommandItem(cmdNewPresentation), plugin.CommandItem(cmdFromDocument), plugin.CommandItem(cmdNewExample),
	))
}

func (p *Plugin) inDecks(item plugin.MenuItem) plugin.MenuItem {
	item.Visible = p.writingClearDeck
	return item
}

func (p *Plugin) underlineAtCursor() bool {
	d := p.h.ActiveDocument()
	if d == nil || !p.writing() {
		return false
	}
	_, ok := p.underlineNear(d, d.Buffer().Cursor().Line)
	return ok
}

func (p *Plugin) fixSlideBreakAtCursor(d plugin.Document) {
	line, ok := p.underlineNear(d, d.Buffer().Cursor().Line)
	if !ok {
		p.h.SetStatusMessage("No heading underline at the cursor")
		return
	}
	p.fixSlideBreak(d, line)
}

func (p *Plugin) currentSlide(d plugin.Document) int {
	return p.fresh(d).slideAt(d.Buffer().Cursor().Line)
}

func (p *Plugin) present(mode startMode) {
	d := p.h.ActiveDocument()
	if d == nil {
		return
	}
	if p.h.ActiveViewID(d) == viewID {
		return
	}
	p.start = mode
	p.report("Deck", p.h.OpenView(d, viewID, d.Buffer().Cursor().Line))
	p.start = startAtLine
}

func (p *Plugin) newPresentation() {
	d := p.h.NewDocument(starterDeck)
	p.decks[d.ID()] = true
	title := "Presentation title"
	p.h.RevealRange(d, buffer.Range{Start: buffer.Pos{Col: 2}, End: buffer.Pos{Col: 2 + len(title)}})
	p.h.FocusEditor()
}

func (p *Plugin) apply(d plugin.Document, e lineEdit) bool {
	if err := d.ReplaceLines(e.First, e.Last, e.Lines); err != nil {
		p.report("Deck", err)
		return false
	}
	line := min(e.Cursor, d.Buffer().LineCount()-1)
	if e.SelectTo > e.SelectFrom {
		p.h.RevealRange(d, buffer.Range{Start: buffer.Pos{Line: line, Col: e.SelectFrom}, End: buffer.Pos{Line: line, Col: e.SelectTo}})
		return true
	}
	p.h.RevealPosition(d, buffer.Pos{Line: line})
	return true
}

func (p *Plugin) validSlide(st *docState, k int) bool { return k >= 0 && k < st.count() }

func (p *Plugin) newSlide(d plugin.Document, k int) {
	st := p.fresh(d)
	if !p.validSlide(st, k) {
		return
	}
	e := newSlideEdit(st.lines, st.slides, k)
	if p.apply(d, e) {
		p.title = titlePlaceholder{doc: d.ID(), line: e.Cursor, version: d.Buffer().Version(), set: true}
		p.h.FocusEditor()
		p.say(d, "Added slide "+itoa(k+2))
	}
}

func (p *Plugin) duplicateSlide(d plugin.Document, k int) {
	st := p.fresh(d)
	if !p.validSlide(st, k) {
		return
	}
	if p.apply(d, duplicateSlideEdit(st.lines, st.slides, k)) {
		p.say(d, "Duplicated slide "+itoa(k+1))
	}
}

func (p *Plugin) deleteSlide(d plugin.Document, k int) {
	st := p.fresh(d)
	if !p.validSlide(st, k) {
		return
	}
	e, ok := deleteSlideEdit(st.lines, st.slides, k)
	if !ok {
		p.h.Toast(plugin.ToastInfo, "The only slide is already empty")
		return
	}
	if p.apply(d, e) {
		p.say(d, "Deleted slide "+itoa(k+1))
	}
}

func (p *Plugin) moveSlide(d plugin.Document, k, delta int) bool {
	st := p.fresh(d)
	if !p.validSlide(st, k) {
		return false
	}
	e, ok := moveSlideEdit(st.lines, st.slides, k, delta)
	if !ok {
		return false
	}
	if !p.apply(d, e) {
		return false
	}
	p.say(d, "Moved slide "+itoa(k+1)+" to "+itoa(k+delta+1))
	return true
}

func (p *Plugin) say(d plugin.Document, text string) {
	p.h.SetStatusMessage(text)
	p.said = saidStatus{doc: d.ID(), version: d.Buffer().Version(), set: true}
}

func (p *Plugin) unsayAfterChange(d plugin.Document) {
	if p.said.set && p.said.doc == d.ID() && p.said.version != d.Buffer().Version() {
		p.said = saidStatus{}
		p.h.SetStatusMessage("")
	}
}

func itoa(n int) string { return strconv.Itoa(n) }
