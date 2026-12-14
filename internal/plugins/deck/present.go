package deck

import (
	"fmt"
	"strings"
	"time"

	"mdoffice/internal/core/buffer"
	"mdoffice/internal/core/settings"
	"mdoffice/internal/core/theme"
	"mdoffice/internal/icons"
	"mdoffice/internal/plugin"
	"mdoffice/internal/plugins/deck/slide"
	"mdoffice/internal/ui/draw"
	"mdoffice/internal/ui/keys"
	"mdoffice/internal/ui/widget"
)

type presentMode int

const (
	modeSlides presentMode = iota
	modeOverview
	modeHelp
)

const (
	transitionDuration   = 220 * time.Millisecond
	frameInterval        = 33 * time.Millisecond
	messageDuration      = 2 * time.Second
	footerRows           = 2
	minNotesSideWidth    = 100
	scrollFrameMinHeight = 6
)

type transition struct {
	from          *slide.Page
	fromTop       int
	step, scroll  int
	started       time.Time
	forward       bool
	width, height int
	spec          slide.Transition
	seed          uint64
}

type reveal struct {
	index, step int
	effect      string
	started     time.Time
}

type presenter struct {
	p    *Plugin
	doc  plugin.Document
	mode presentMode
	back presentMode

	index, step, scroll int
	blank               bool
	notes               bool
	jump                string
	message             string
	messageSeq          int
	timerStart          time.Time
	timerBanked         time.Duration
	timerPaused         bool
	trans               *transition
	reveal              *reveal
	seed                uint64
	boot                bootState
	dark                bool
	animating           bool
	clockRunning        bool
	closed              bool
	deckTheme           string
	themed              bool

	slideArea      draw.Rect
	hintUp         draw.Rect
	hintDown       draw.Rect
	scrollPage     int
	stepShown      bool
	maxScroll      int
	notesArea      draw.Rect
	notesHintUp    draw.Rect
	notesHintDown  draw.Rect
	notesPage      int
	notesScroll    int
	notesFocused   bool
	notesMaxScroll int
	fromOverview   bool
	anchored       bool
	anchorFirst    int
	anchorLast     int
	anchorText     string
	anchorTitle    string
	overview       overviewState
	help           helpState
	preview        *stagePreview
	previewOpened  bool
	previewPage    *slide.Page
	previewKey     string
}

func (p *Plugin) openPresenter(d plugin.Document, line int) plugin.DocumentView {
	v := &presenter{p: p, doc: d, timerStart: time.Now(), dark: p.h.Theme().Dark}
	p.decks[d.ID()] = true
	st := p.fresh(d)
	switch p.start {
	case startAtFirst:
		v.index = 0
	default:
		v.index = st.slideAt(line)
	}
	if p.start == startInOverview {
		v.mode = modeOverview
		v.overview.selected = v.index
		v.overview.reveal = true
	}
	p.stage = v
	p.recheckPictures(true)
	v.applyDeckTheme(st)
	return v
}

func (v *presenter) FullScreen() bool { return true }

func (v *presenter) state() *docState {
	st := v.p.fresh(v.doc)
	v.index = min(max(v.index, 0), max(st.count()-1, 0))
	return st
}

func (v *presenter) applyDeckTheme(st *docState) {
	meta := st.meta
	if v.preview != nil {
		if v.preview.Theme != "" {
			meta.Theme = v.preview.Theme
		}
		if v.preview.Look != "" {
			meta.Look = v.preview.Look
		}
	}
	key := meta.Theme + "\x00" + meta.Look
	if key == v.deckTheme {
		return
	}
	v.deckTheme = key
	switch t, ok := v.p.deckTheme(meta); {
	case meta.Look == lookZerocool:
		v.p.h.PreviewTheme(zerocool())
		v.themed = true
	case ok:
		v.p.h.PreviewTheme(t)
		v.themed = true
	case v.themed:
		v.p.h.PreviewTheme(nil)
		v.themed = false
	}
}

func (v *presenter) remember(st *docState) {
	v.anchored = v.index >= 0 && v.index < st.count()
	if !v.anchored {
		return
	}
	sp := st.slides[v.index]
	v.anchorFirst, v.anchorLast = sp.First, sp.Last
	v.anchorText, v.anchorTitle = slideText(st, v.index), sp.Title
}

func (v *presenter) relocate(st *docState, c buffer.Change) int {
	if !v.anchored || st.count() == 0 {
		return v.index
	}
	switch {
	case c.FirstLine > v.anchorLast:
		return st.slideAt(v.anchorFirst)
	case c.OldLastLine < v.anchorFirst-1:
		return st.slideAt(v.anchorFirst + c.NewLastLine - c.OldLastLine)
	}
	if index, ok := st.nearestWithText(v.anchorText, v.index); ok && v.anchorText != "" {
		return index
	}
	best, found := v.index, false
	for i, sp := range st.slides {
		if v.anchorTitle == "" || sp.Title != v.anchorTitle {
			continue
		}
		if !found || abs(i-v.index) < abs(best-v.index) {
			best, found = i, true
		}
	}
	return best
}

func (v *presenter) DocumentChanged(c buffer.Change) {
	fresh := v.p.fresh(v.doc)
	if index := v.relocate(fresh, c); index != v.index {
		v.index, v.scroll, v.notesScroll = index, 0, 0
	}
	st := v.state()
	v.remember(st)
	v.applyDeckTheme(st)
	v.trans = nil
	v.step = min(v.step, v.steps(st)-1)
}

func (v *presenter) Close() {
	if v.closed {
		return
	}
	v.closed = true
	if v.p.stage == v {
		v.p.stage = nil
	}
	v.p.releasePictures()
	if v.themed {
		v.p.h.PreviewTheme(nil)
	}
	st := v.state()
	if st.count() == 0 {
		return
	}
	sp, line := st.slides[v.index], v.doc.Buffer().Cursor().Line
	if line < sp.First || line > sp.Last {
		v.p.h.RevealPosition(v.doc, buffer.Pos{Line: firstContentLine(st.lines, sp)})
	}
}

func (v *presenter) exit() {
	v.p.h.CloseView(v.doc)
	v.p.h.FocusEditor()
}

func (v *presenter) steps(st *docState) int {
	if s := v.p.parsedSlide(st, v.index, false); s != nil {
		return max(1, s.Steps)
	}
	return 1
}

func (v *presenter) reducedMotion() bool { return v.p.h.Settings().UI.ReducedMotion }

func (v *presenter) currentPage(st *docState) (*slide.Page, int) {
	a := v.slideArea
	if a.Empty() {
		return nil, 0
	}
	page := v.pageFor(st, a.W, a.H)
	if page == nil || page.MaxScroll() == 0 || a.H < scrollFrameMinHeight {
		return page, 0
	}
	return v.pageFor(st, a.W, a.H-2), 1
}

func (v *presenter) show(index, step int, forward bool) {
	st := v.state()
	index = min(max(index, 0), st.count()-1)
	if index != v.index {
		v.reveal = nil
		spec := v.transitionFor(st, index)
		v.begin(st, spec, forward)
	}
	if index != v.index {
		v.notesScroll = 0
		v.notesFocused = false
	}
	v.index, v.scroll = index, 0
	v.step = min(max(step, 0), v.steps(st)-1)
	v.remember(st)
}

func (v *presenter) transitionFor(st *docState, index int) slide.Transition {
	value := v.p.styleOf(st, index).Value(slide.KeyTransition)
	if v.preview != nil && v.preview.Style.Value(slide.KeyTransition) != "" {
		value = v.preview.Style.Value(slide.KeyTransition)
	}
	if value == "" && v.look() == "zerocool" {
		value = zerocoolTransitions[index%len(zerocoolTransitions)]
	}
	spec, _ := slide.ParseTransition(value)
	return cheapen(spec, v.remote())
}

func (v *presenter) begin(st *docState, spec slide.Transition, forward bool) {
	if v.reducedMotion() || v.mode != modeSlides || v.blank || spec.Name == "none" {
		return
	}
	page, top := v.currentPage(st)
	if page == nil {
		return
	}
	v.seed++
	v.trans = &transition{
		from: page, fromTop: top, step: v.step, scroll: v.scroll, started: time.Now(), forward: forward,
		width: v.slideArea.W, height: v.slideArea.H, spec: spec, seed: v.seed*0x9e37 + uint64(time.Now().UnixNano()),
	}
	v.animate()
}

func (v *presenter) replay(value string) {
	st := v.state()
	spec, _ := slide.ParseTransition(value)
	spec = cheapen(spec, v.remote())
	if spec.Name == "none" || v.reducedMotion() {
		v.trans = nil
		return
	}
	v.trans = nil
	v.trans = &transition{fromTop: 0, started: time.Now(), forward: true, width: v.slideArea.W, height: v.slideArea.H, spec: spec, seed: uint64(time.Now().UnixNano())}
	if v.index > 0 && !v.slideArea.Empty() {
		v.trans.from = v.p.page(st, v.index-1, v.slideArea.W, v.slideArea.H, false)
	}
	v.animate()
}

func (v *presenter) skip() bool {
	busy := v.trans != nil || v.reveal != nil || !v.boot.done
	v.trans, v.reveal, v.boot.done = nil, nil, true
	return busy
}

func (v *presenter) animate() {
	if v.animating || v.closed {
		return
	}
	v.animating = true
	interval := frameEvery(v.remote())
	if v.trans == nil && v.reveal == nil && v.boot.done {
		interval = idleFrame
	}
	v.p.h.After(interval, func() {
		v.animating = false
		if (v.trans != nil || v.reveal != nil || v.looping()) && !v.closed {
			v.animate()
		}
	})
}

func (v *presenter) runClock() {
	if v.clockRunning || v.closed {
		return
	}
	v.clockRunning = true
	v.p.h.After(time.Second, func() {
		v.clockRunning = false
		if v.notes && !v.closed {
			v.runClock()
		}
	})
}

func (v *presenter) next() {
	st := v.state()
	switch {
	case v.step < v.steps(st)-1:
		v.step++
		v.stepShown = false
		v.startReveal(st)
	case v.index < st.count()-1:
		v.show(v.index+1, 0, true)
	default:
		v.say(endOfDeck)
	}
}

const endOfDeck = "End of the deck · click again or press Esc to go back"

func (v *presenter) atEnd() bool {
	st := v.state()
	return v.index >= st.count()-1 && v.step >= v.steps(st)-1
}

func (v *presenter) previous() {
	switch {
	case v.step > 0:
		v.step--
	case v.index > 0:
		v.show(v.index-1, 1<<20, false)
	}
}

func (v *presenter) say(text string) {
	v.message = text
	v.messageSeq++
	seq := v.messageSeq
	v.p.h.After(messageDuration, func() {
		if v.messageSeq == seq {
			v.message = ""
		}
	})
}

func (v *presenter) cycleTheme(direction int) {
	h := v.p.h
	next := h.Themes().Next(h.Theme().ID)
	if direction < 0 {
		next = h.Themes().Prev(h.Theme().ID)
	}
	h.PreviewTheme(next)
	v.themed = true
	v.say("Theme: " + next.Name)
}

func (v *presenter) elapsed() time.Duration {
	if v.timerPaused {
		return v.timerBanked
	}
	return v.timerBanked + time.Since(v.timerStart)
}

func (v *presenter) toggleTimer() {
	if v.timerPaused {
		v.timerStart = time.Now()
		v.timerPaused = false
		v.say("Timer running")
		return
	}
	v.timerBanked = v.elapsed()
	v.timerPaused = true
	v.say("Timer paused at " + clockText(v.timerBanked))
}

func (v *presenter) resetTimer() {
	v.timerBanked = 0
	v.timerStart = time.Now()
	v.say("Timer reset")
}

func (v *presenter) toggleNotes() {
	v.notes = !v.notes
	v.trans = nil
	if v.notes {
		v.runClock()
	}
}

func (v *presenter) pickSlide() {
	st := v.state()
	items := make([]plugin.PickItem, st.count())
	for i := range items {
		items[i] = plugin.PickItem{
			Label: fmt.Sprintf("%d  %s", i+1, v.p.slideTitle(st, i)), Icon: icons.Deck, HasIcon: true,
			Current: i == v.index, Data: i,
		}
	}
	v.p.h.Pick(plugin.PickOptions{
		Title: "Go to Slide", Placeholder: "Slide title or number", Items: items,
		OnAccept: func(item plugin.PickItem) { v.show(item.Data.(int), 0, item.Data.(int) >= v.index) },
	})
}

func (v *presenter) presetNavKey(key string) string {
	switch settings.NormalizeKeymap(v.p.h.Settings().Keymap) {
	case settings.KeymapThePro:
		switch key {
		case "alt+l", "alt+j":
			return "right"
		case "alt+h", "alt+k":
			return "left"
		}
	case settings.KeymapTheWizard:
		switch key {
		case "ctrl+f", "ctrl+n":
			return "right"
		case "ctrl+b", "ctrl+p":
			return "left"
		}
	}
	return key
}

func (v *presenter) HandleKey(e plugin.KeyEvent) bool {
	switch v.mode {
	case modeHelp:
		return v.helpKey(e)
	case modeOverview:
		return v.overviewKey(e)
	}
	v.fromOverview = false
	v.skip()
	if v.jump != "" && v.jumpKey(e) {
		return true
	}
	if v.blank {
		v.blank = false
		return true
	}
	switch v.presetNavKey(keys.Normalize(e.Key)) {
	case "right", "space", "enter", "pgdown":
		v.next()
	case "left", "backspace", "pgup":
		v.previous()
	case "down":
		v.scrollSlideOrNotes(1)
	case "up":
		v.scrollSlideOrNotes(-1)
	case "shift+down":
		v.focusNotes()
		v.scrollNotes(1)
	case "shift+up":
		v.focusNotes()
		v.scrollNotes(-1)
	case "home":
		v.show(0, 0, false)
	case "end":
		v.show(1<<20, 0, true)
	case "esc":
		v.exit()
	case "f8":
		v.cycleTheme(1)
	case "shift+f8":
		v.cycleTheme(-1)
	case "f5", "shift+f5":
	default:
		return v.textKey(e)
	}
	return true
}

func (v *presenter) textKey(e plugin.KeyEvent) bool {
	switch e.Text {
	case "q", "Q":
		v.exit()
	case "g", "G":
		v.pickSlide()
	case "o", "O":
		v.openOverview()
	case "n", "N":
		v.toggleNotes()
	case "b", "B", ".":
		v.blank = true
		v.trans = nil
	case "t", "T":
		v.cycleTheme(1)
	case "p", "P":
		v.toggleTimer()
	case "r", "R":
		v.resetTimer()
	case "]":
		v.focusNotes()
		v.scrollNotes(1)
	case "[":
		v.focusNotes()
		v.scrollNotes(-1)
	case "?", "h", "H":
		v.openHelp()
	case "0", "1", "2", "3", "4", "5", "6", "7", "8", "9":
		v.jump += e.Text
	default:
		return e.Text != ""
	}
	return true
}

func (v *presenter) jumpKey(e plugin.KeyEvent) bool {
	switch {
	case e.Key == "enter":
		target := 0
		fmt.Sscanf(v.jump, "%d", &target)
		v.jump = ""
		if target >= 1 {
			v.show(target-1, 0, target-1 >= v.index)
		}
	case e.Key == "esc":
		v.jump = ""
	case e.Key == "backspace":
		v.jump = v.jump[:len(v.jump)-1]
	case len(e.Text) == 1 && e.Text[0] >= '0' && e.Text[0] <= '9':
		if len(v.jump) < 5 {
			v.jump += e.Text
		}
	default:
		v.jump = ""
		return false
	}
	return true
}

func (v *presenter) scrollBy(delta int) bool {
	next := min(max(v.scroll+delta, 0), v.maxScroll)
	moved := next != v.scroll
	v.scroll = next
	return moved
}

func (v *presenter) scrollNotes(delta int) bool {
	if !v.notes {
		return false
	}
	next := min(max(v.notesScroll+delta, 0), v.notesMaxScroll)
	moved := next != v.notesScroll
	v.notesScroll = next
	return moved
}

func (v *presenter) focusNotes() {
	v.notesFocused = v.notes
}

func (v *presenter) scrollSlideOrNotes(delta int) {
	if v.notes && v.notesFocused {
		v.scrollNotes(delta)
		return
	}
	if !v.scrollBy(delta) {
		v.scrollNotes(delta)
	}
}

func (v *presenter) HandleMouse(e plugin.MouseEvent) bool {
	switch v.mode {
	case modeHelp:
		return v.helpMouse(e)
	case modeOverview:
		return v.overviewMouse(e)
	}
	if v.blank {
		if e.Action != draw.MousePress && e.Action != draw.MouseWheel {
			return false
		}
		v.blank = false
		return true
	}
	if e.Action == draw.MousePress || e.Action == draw.MouseWheel {
		v.skip()
	}
	if e.Action == draw.MousePress {
		repeat := v.fromOverview && e.Clicks > 1
		v.fromOverview = false
		if repeat {
			return true
		}
	}
	if e.Action == draw.MouseWheel && v.notes && v.notesArea.Contains(e.X, e.Y) {
		v.notesFocused = true
		v.scrollNotes(e.WheelY)
		return true
	}
	switch e.Action {
	case draw.MousePress:
		switch e.Button {
		case draw.ButtonLeft:
			v.notesFocused = v.notes && v.notesArea.Contains(e.X, e.Y)
			switch {
			case v.progressClick(e):
			case v.hintClick(e):
			case v.notesFocused:
			case v.atEnd() && v.message == endOfDeck:
				v.exit()
			default:
				v.next()
			}
		case draw.ButtonRight:
			v.previous()
		}
	case draw.MouseWheel:
		if e.WheelY > 0 && !v.scrollBy(1) {
			v.next()
		}
		if e.WheelY < 0 && !v.scrollBy(-1) {
			v.previous()
		}
	default:
		return false
	}
	return true
}

func (v *presenter) progressClick(e plugin.MouseEvent) bool {
	width, height := v.p.h.ScreenSize()
	if e.Y != height-1 || width <= 0 {
		return false
	}
	st := v.state()
	target := min(e.X*st.count()/width, st.count()-1)
	v.show(target, 0, target >= v.index)
	return true
}

func (v *presenter) Draw(c draw.Canvas, focused bool) {
	st := v.state()
	if !v.anchored {
		v.remember(st)
	}
	bg := c.StyleOn(theme.Text, theme.EditorBG)
	c.Clear(bg)
	v.step = min(v.step, v.steps(st)-1)
	if v.blank {
		return
	}
	if v.mode == modeSlides && v.bootActive(st) {
		v.drawBoot(c, st)
		return
	}
	if v.mode == modeOverview || (v.mode == modeHelp && v.back == modeOverview) {
		v.drawOverview(c, st)
	} else {
		v.drawStage(c, st)
	}
	if v.mode == modeHelp {
		v.drawHelp(c)
	}
}

func (v *presenter) drawStage(c draw.Canvas, st *docState) {
	stage := c.Bounds()
	footer := footerRows
	if stage.H < 8 {
		footer = 1
	}
	stage, bar := stage.SplitBottom(footer)
	if v.preview != nil && stage.H >= 16 {
		reserve := min(stage.H/2, 20)
		c.Fill(draw.Rect{X: stage.X, Y: stage.Y, W: stage.W, H: reserve}, c.StyleOn(theme.TextMuted, theme.EditorBG))
		stage = draw.Rect{X: stage.X, Y: stage.Y + reserve, W: stage.W, H: stage.H - reserve}
	}
	area := stage
	if v.notes {
		area = v.drawNotes(c, st, stage)
	}
	style := v.p.styleOf(st, v.index)
	header := strings.TrimSpace(style.Value(slide.KeyHeader))
	headerRow := draw.Rect{}
	if header != "" && area.H >= 10 {
		headerRow, area = draw.Rect{X: area.X, Y: area.Y, W: area.W, H: 1}, draw.Rect{X: area.X, Y: area.Y + 1, W: area.W, H: area.H - 1}
	}
	if area.W != v.slideArea.W || area.H != v.slideArea.H {
		v.trans = nil
	}
	v.slideArea = area
	v.hintUp, v.hintDown = draw.Rect{}, draw.Rect{}
	page, top := v.currentPage(st)
	if page == nil {
		return
	}
	v.maxScroll = shownMaxScroll(page, v.step)
	v.scrollPage = max(1, page.View()-1)
	if !v.stepShown {
		v.stepShown = true
		v.scroll = stepScroll(page, v.step, v.scroll)
	}
	v.scroll = min(v.scroll, v.maxScroll)
	if page.Painted() {
		v.paintSurface(c, page, headerRow, area, bar, top)
	}
	if !headerRow.Empty() {
		v.drawHeader(c.Sub(headerRow), page, header)
	}
	v.drawPage(c.Sub(area), page, top)
	v.zerocoolPost(c.Sub(area), st, page)
	v.drawPictures(c.Sub(area), page, top)
	v.drawScrollHints(c.Sub(area), area, page)
	v.drawFooter(c.Sub(bar), st, page, style)
}

func (v *presenter) paintSurface(c draw.Canvas, page *slide.Page, header, area, bar draw.Rect, top int) {
	fill := func(r draw.Rect, y int) {
		if !r.Empty() {
			c.Fill(r, page.Surface(y))
		}
	}
	fill(header, 0)
	if top > 0 {
		fill(draw.Rect{X: area.X, Y: area.Y, W: area.W, H: top}, 0)
		fill(draw.Rect{X: area.X, Y: area.Y + top + page.Height, W: area.W, H: max(0, area.H-top-page.Height)}, page.Height-1)
	}
	fill(bar, page.Height-1)
}

func (v *presenter) drawHeader(c draw.Canvas, page *slide.Page, text string) {
	st := c.StyleOn(theme.TextMuted, theme.EditorBG)
	if page.Painted() {
		st = page.Surface(0)
	}
	c.TextTruncated(2, 0, c.Width()-4, text, st)
}

func shownMaxScroll(page *slide.Page, step int) int {
	last := -1
	for i, row := range page.Rows {
		if row.Shows(step) {
			last = i
		}
	}
	return min(page.MaxScroll(), max(0, last+1-page.View()))
}

func stepScroll(page *slide.Page, step, scroll int) int {
	first, last := -1, -1
	for i, row := range page.Rows {
		if row.Reveals(step) {
			if first < 0 {
				first = i
			}
			last = i
		}
	}
	if first < 0 {
		return scroll
	}
	if last >= scroll+page.View() {
		scroll = min(first, last-page.View()+1)
	}
	if first < scroll {
		scroll = first
	}
	return min(max(scroll, 0), shownMaxScroll(page, step))
}

func (v *presenter) drawPage(c draw.Canvas, page *slide.Page, top int) {
	t := v.trans
	if t != nil && (v.reducedMotion() || time.Since(t.started) >= t.spec.Duration) {
		v.trans, t = nil, nil
	}
	if t == nil {
		page.Draw(c.Sub(draw.Rect{Y: top, W: page.Width, H: page.Height}), v.step, v.scroll)
		v.drawReveal(c, page, top)
		return
	}
	v.animate()
	bg := c.StyleOn(theme.Text, theme.EditorBG).BG
	source := func(p *slide.Page, pageTop, step, scroll int) cellSource {
		return func(x, y int) draw.Cell {
			if p == nil {
				return blankCell(bg)
			}
			cell, ok := p.Cell(x, y-pageTop, step, scroll)
			if !ok || cell.Width == 0 {
				if ok && cell.Width == 0 {
					return draw.Cell{}
				}
				return blankCell(bg)
			}
			if !cell.Style.BG.Set {
				cell.Style.BG = bg
			}
			return cell
		}
	}
	from := source(t.from, t.fromTop, t.step, t.scroll)
	to := source(page, top, v.step, v.scroll)
	progress := min(1, float64(time.Since(t.started))/float64(max(t.spec.Duration, time.Millisecond)))
	m := v.motion(t)
	m.frame(c.Width(), c.Height(), progress, from, to, func(x, y int, cell draw.Cell) {
		if cell.Width == 0 {
			return
		}
		c.Set(x, y, cell.Text, int(cell.Width), cell.Style)
	})
}

func (v *presenter) motion(t *transition) motion {
	th := v.p.h.Theme()
	m := motion{spec: t.spec, forward: t.forward, seed: t.seed, blocks: v.p.h.Icons().Kind() != icons.KindASCII}
	for _, c := range neonOf(th) {
		m.neon = append(m.neon, draw.FromThemeColor(c))
	}
	return m
}

func (v *presenter) drawScrollHints(c draw.Canvas, area draw.Rect, page *slide.Page) {
	if v.maxScroll == 0 && v.scroll == 0 {
		return
	}
	hint := c.StyleOn(theme.TextMuted, theme.EditorBG)
	bottom := hint
	if page.Painted() {
		hint, bottom = page.Surface(0), page.Surface(page.Height-1)
	}
	right := c.Width() - 1
	if v.scroll > 0 {
		w := c.TextRight(right, 0, c.Icon(icons.ScrollUp)+" more", hint)
		v.hintUp = draw.Rect{X: area.X + right - w, Y: area.Y, W: w, H: 1}
	}
	if v.scroll < v.maxScroll {
		w := c.TextRight(right, c.Height()-1, c.Icon(icons.ScrollDown)+" more", bottom)
		v.hintDown = draw.Rect{X: area.X + right - w, Y: area.Y + c.Height() - 1, W: w, H: 1}
	}
}

func (v *presenter) hintClick(e plugin.MouseEvent) bool {
	switch {
	case v.notes && v.notesHintDown.Contains(e.X, e.Y):
		v.scrollNotes(v.notesPage)
	case v.notes && v.notesHintUp.Contains(e.X, e.Y):
		v.scrollNotes(-v.notesPage)
	case v.hintDown.Contains(e.X, e.Y):
		v.scrollBy(v.scrollPage)
	case v.hintUp.Contains(e.X, e.Y):
		v.scrollBy(-v.scrollPage)
	default:
		return false
	}
	return true
}

func (v *presenter) footerText(style slide.Style, meta slide.Meta) string {
	switch {
	case v.jump != "":
		return "Go to slide " + v.jump
	case v.message != "":
		return v.p.h.Icons().Label(v.message)
	}
	return style.Footer(meta.Footer)
}

func (v *presenter) drawFooter(c draw.Canvas, st *docState, page *slide.Page, style slide.Style) {
	muted := c.StyleOn(theme.TextMuted, theme.EditorBG)
	strong := c.StyleOn(theme.Text, theme.EditorBG).With(draw.Bold)
	if page.Painted() {
		muted = page.Surface(page.Height - 1)
		strong = muted.With(draw.Bold)
	}
	width := c.Width()
	if c.Height() >= 2 {
		right := ""
		if style.Paginate(st.meta.Paginate) {
			right = fmt.Sprintf("%d / %d", v.index+1, st.count())
		}
		used := c.TextRight(width-2, 0, right, muted)
		text := v.footerText(style, st.meta)
		st2 := muted
		if v.jump != "" || v.message != "" {
			st2 = strong
		}
		c.TextTruncated(2, 0, width-used-6, text, st2)
	}
	v.drawProgress(c, c.Height()-1, st, page)
}

func (v *presenter) drawProgress(c draw.Canvas, y int, st *docState, page *slide.Page) {
	width := c.Width()
	g := slide.GlyphsFor(c.Icons())
	steps := v.steps(st)
	done := (float64(v.index) + float64(v.step+1)/float64(steps)) / float64(max(st.count(), 1))
	filled := min(width, max(1, int(done*float64(width)+0.5)))
	colors := c.Theme().StripeGradient(width)
	bg := c.StyleOn(theme.Text, theme.EditorBG).BG
	restFG := c.StyleOn(theme.Border, theme.EditorBG).FG.Mix(bg, 0.5)
	if page != nil && page.Painted() {
		surface := page.Surface(page.Height - 1)
		bg, restFG = surface.BG, surface.FG.Mix(surface.BG, 0.6)
	}
	rest := draw.Style{FG: restFG, BG: bg}
	for x := 0; x < width; x++ {
		st := rest
		if x < filled && x < len(colors) {
			st = draw.Style{FG: draw.FromThemeColor(colors[x]), BG: bg}
		}
		c.Set(x, y, g.Progress, 1, st)
	}
}

func (v *presenter) pace(st *docState) string {
	planned := st.meta.Duration
	if planned <= 0 || st.count() == 0 {
		return ""
	}
	spent := v.elapsed()
	left := "over by " + clockText(spent-planned)
	if spent <= planned {
		left = clockText(planned-spent) + " left"
	}
	due := planned * time.Duration(v.index) / time.Duration(st.count())
	state := "on pace"
	switch {
	case spent > due+planned/10+30*time.Second:
		state = "behind"
	case spent+planned/10+30*time.Second < due:
		state = "ahead"
	}
	return " · " + left + " · " + state
}

func clockText(d time.Duration) string {
	total := int(d / time.Second)
	return fmt.Sprintf("%02d:%02d:%02d", total/3600, total/60%60, total%60)
}

func (v *presenter) drawNotes(c draw.Canvas, st *docState, stage draw.Rect) draw.Rect {
	v.runClock()
	v.notesHintUp, v.notesHintDown = draw.Rect{}, draw.Rect{}
	if stage.W >= minNotesSideWidth {
		paneWidth := min(max(stage.W*2/5, 38), 64)
		area, pane := stage.SplitRight(paneWidth)
		v.notesArea = pane
		v.drawNotesPane(c.Sub(pane), st, true)
		return area
	}
	paneHeight := min(max(stage.H*2/5, 4), stage.H-3)
	if paneHeight < 3 {
		v.notesArea = draw.Rect{}
		return stage
	}
	area, pane := stage.SplitBottom(paneHeight)
	v.notesArea = pane
	v.drawNotesPane(c.Sub(pane), st, false)
	return area
}

func (v *presenter) notesText(st *docState) []string {
	s := v.p.parsedSlide(st, v.index, false)
	if s == nil || s.Notes == "" {
		return nil
	}
	return strings.Split(s.Notes, "\n")
}

func (v *presenter) drawNotesPane(c draw.Canvas, st *docState, side bool) {
	v.notesHintUp, v.notesHintDown = draw.Rect{}, draw.Rect{}
	surface := c.Style(theme.Sidebar)
	text := c.StyleOn(theme.Text, theme.Sidebar)
	muted := c.StyleOn(theme.TextMuted, theme.Sidebar)
	heading := c.StyleOn(theme.SidebarDirectory, theme.Sidebar).With(draw.Bold)
	c.Clear(surface)
	width, height := c.Size()
	g := slide.GlyphsFor(c.Icons())
	border := c.StyleOn(theme.Border, theme.Sidebar)
	x0, y := 2, 0
	if side {
		for row := 0; row < height; row++ {
			c.Set(0, row, g.Vertical, 1, border)
		}
		y = 1
	} else {
		c.FillWith(draw.Rect{W: width, H: 1}, g.Horizontal, border)
		y = 1
	}
	inner := width - x0 - 2
	timerY := height - 1
	if side {
		timerY = height - 2
	}
	elapsed := clockText(v.elapsed())
	timerLabel := "Elapsed "
	if v.timerPaused {
		timerLabel = "Paused "
	}
	clock := c.Icon(icons.Clock) + " " + time.Now().Format("15:04")
	timer, pace := timerLabel+elapsed, v.pace(st)
	bottom := timerY
	if draw.TextWidth(clock)+2+draw.TextWidth(timer+pace) <= width-2-x0 {
		timer += pace
	} else if pace != "" && timerY-1 > y {
		c.TextRight(width-2, timerY-1, strings.TrimPrefix(pace, " · "), text.With(draw.Bold))
		bottom--
	}
	c.Text(x0, timerY, clock, muted)
	c.TextRight(width-2, timerY, timer, text.With(draw.Bold))
	if side {
		bottom--
	}
	if side {
		previewHeight := min(max(height/3, 5), 12)
		c.Text(x0, y, "NEXT", heading)
		y++
		y = v.drawNextPreview(c, st, draw.Rect{X: x0, Y: y, W: inner, H: previewHeight}) + 1
	} else if next := v.nextTitle(st); next != "" {
		label := "Next: " + next
		c.TextTruncated(x0+draw.TextWidth(clock)+2, timerY, width-x0-draw.TextWidth(clock)-draw.TextWidth(timer)-6, label, muted)
	}
	if y >= bottom {
		return
	}
	if side {
		label := "NOTES"
		if v.notesFocused {
			label = "NOTES  Up/Down scroll here"
		}
		c.TextTruncated(x0, y, inner, label, heading)
		y++
	}
	lines := v.notesText(st)
	if len(lines) == 0 {
		v.notesMaxScroll, v.notesScroll = 0, 0
		c.TextTruncated(x0, y, inner, "No notes for this slide", muted.With(draw.Italic))
		return
	}
	var wrapped []string
	for _, line := range lines {
		wrapped = append(wrapped, widget.WrapText(slide.PlainInline(line), inner)...)
	}
	visible := bottom - y
	if len(wrapped) > visible && visible > 1 {
		visible--
	}
	v.notesMaxScroll = max(0, len(wrapped)-visible)
	v.notesScroll = min(max(v.notesScroll, 0), v.notesMaxScroll)
	for i := 0; i < visible && v.notesScroll+i < len(wrapped); i++ {
		c.Text(x0, y+i, wrapped[v.notesScroll+i], text)
	}
	v.notesPage = max(1, visible-1)
	if v.notesScroll > 0 {
		w := c.TextRight(width-1, y, c.Icon(icons.ScrollUp), muted)
		v.notesHintUp = draw.Rect{X: v.notesArea.X + width - 1 - w, Y: v.notesArea.Y + y, W: w, H: 1}
	}
	if v.notesScroll < v.notesMaxScroll {
		hintY := min(y+visible, bottom-1)
		w := c.TextRight(width-1, hintY, c.Icon(icons.ScrollDown)+" more", muted)
		v.notesHintDown = draw.Rect{X: v.notesArea.X + width - 1 - w, Y: v.notesArea.Y + hintY, W: w, H: 1}
	}
}

func (v *presenter) nextTitle(st *docState) string {
	if v.index+1 >= st.count() {
		return ""
	}
	return v.p.slideTitle(st, v.index+1)
}

func (v *presenter) drawNextPreview(c draw.Canvas, st *docState, r draw.Rect) int {
	paper := c.StyleOn(theme.Text, theme.EditorBG)
	c.Fill(r, paper)
	if v.index+1 >= st.count() {
		c.TextCentered(r, "End of the deck", c.StyleOn(theme.TextMuted, theme.EditorBG).With(draw.Italic))
		return r.Bottom()
	}
	if page := v.p.page(st, v.index+1, r.W, r.H, true); page != nil {
		page.Draw(c.Sub(r), 1<<20, 0)
	}
	return r.Bottom()
}

func (v *presenter) remote() bool { return remoteSession(v.p.h.Getenv) }
