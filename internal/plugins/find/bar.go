package find

import (
	"regexp"
	"strings"

	"mdoffice/internal/core/theme"
	"mdoffice/internal/icons"
	"mdoffice/internal/plugin"
	"mdoffice/internal/ui/draw"
	"mdoffice/internal/ui/widget"
)

type item int

const (
	itemNone item = iota
	itemFind
	itemReplace
	itemCase
	itemWord
	itemRegex
	itemScope
	itemPrevious
	itemNext
	itemClose
	itemKeepCase
	itemReplaceOne
	itemReplaceAll
	itemExpand
	itemAllNotes
)

const (
	preferredWidth  = 66
	expandWidth     = 2
	counterWidth    = 11
	toggleGap       = 1
	minInputWidth   = 10
	tightInputWidth = 8
	labelCase       = "Aa"
	labelWord       = "ab"
	labelRegex      = ".*"
	labelKeepCase   = "AB"
	labelReplace    = "Replace"
	labelReplaceAll = "All (Alt+A)"
	labelAllNotes   = "All Notes"
	allNotesCommand = "links.replace-in-notes"
)

var hints = map[item]string{
	itemCase:       "Match Case (Alt+C)",
	itemWord:       "Match Whole Word (Alt+W)",
	itemRegex:      "Use Regular Expression (Alt+R)",
	itemScope:      "Find in Selection (Alt+L)",
	itemPrevious:   "Previous Match (Shift+F3)",
	itemNext:       "Next Match (F3)",
	itemClose:      "Close (Esc)",
	itemKeepCase:   "Preserve Case (Alt+P)",
	itemReplaceOne: "Replace (Enter)",
	itemReplaceAll: "Replace All (Alt+A)",
	itemExpand:     "Toggle Replace",
	itemAllNotes:   "Replace in All Notes…",
}

type bar struct {
	p        *Plugin
	handle   plugin.OverlayHandle
	find     *widget.Input
	replace  *widget.Input
	focused  bool
	item     item
	hover    item
	expanded bool
	screen   draw.Rect
	shown    []item
	anchor   plugin.Anchor
	moving   bool
	flipped  bool
}

func newBar(p *Plugin) *bar {
	b := &bar{p: p, find: widget.NewInput(), replace: widget.NewInput(), item: itemFind}
	b.find.Placeholder = "Find"
	b.replace.Placeholder = "Replace"
	b.find.OnChange = func(string) { p.queryChanged() }
	b.find.OnPress = func() { b.focused, b.item = true, itemFind }
	b.replace.OnPress = func() { b.focused, b.item = true, itemReplace }
	return b
}

func (b *bar) rows() int {
	rows := 1
	if b.expanded {
		rows++
	}
	if b.p.s != nil && b.p.s.problem != "" {
		rows++
	}
	return rows
}

func (b *bar) measure(maxW, maxH int) (w, h int) {
	return min(preferredWidth, maxW), min(b.rows(), maxH)
}

func (b *bar) covers(x, y int) bool {
	outer := draw.Rect{X: b.screen.X - 1, Y: b.screen.Y - 1, W: b.screen.W + 4, H: b.screen.H + 3}
	return !b.screen.Empty() && outer.Contains(x, y)
}

type button struct {
	item    item
	label   string
	pressed bool
}

func (b button) width() int { return draw.TextWidth(b.label) + 2 }

type barLayout struct {
	inputX, inputW int
	toggles        []button
	counter        bool
	navigation     []button
}

func buttonsWidth(buttons []button, gap int) int {
	total := 0
	for i, b := range buttons {
		if i > 0 {
			total += gap
		}
		total += b.width()
	}
	return total
}

func (b *bar) layout(c draw.Canvas) barLayout {
	set := c.Icons()
	toggles := []button{
		{itemCase, labelCase, b.p.flags.matchCase},
		{itemWord, labelWord, b.p.flags.wholeWord},
		{itemRegex, labelRegex, b.p.flags.regex},
		{itemScope, set.Glyph(icons.Text), b.p.s != nil && b.p.s.scoped},
	}
	closeButton := button{item: itemClose, label: set.Glyph(icons.Close)}
	navigation := []button{
		{item: itemPrevious, label: set.Glyph(icons.ScrollUp)},
		{item: itemNext, label: set.Glyph(icons.ScrollDown)},
		closeButton,
	}
	w := c.Width()
	l := barLayout{inputX: expandWidth}
	full := w - expandWidth - 1 - buttonsWidth(toggles, toggleGap) - 1 - buttonsWidth(navigation, 0)
	switch {
	case full-counterWidth-1 >= minInputWidth:
		l.toggles, l.counter, l.navigation, l.inputW = toggles, true, navigation, full-counterWidth-1
	case full >= tightInputWidth:
		l.toggles, l.navigation, l.inputW = toggles, navigation, full
	default:
		l.navigation = []button{closeButton}
		l.inputW = max(1, w-expandWidth-1-closeButton.width())
	}
	return l
}

func (b *bar) placed(screen draw.Rect) {
	if screen == b.screen {
		return
	}
	b.screen = screen
	mayFlip := !b.flipped
	b.flipped = false
	b.p.h.Post(func() {
		if b.p.bar == b {
			b.p.keepCurrentVisible(mayFlip)
		}
	})
}

func (b *bar) Draw(c draw.Canvas, top bool) {
	b.placed(c.ScreenRect())
	s := b.p.s
	if s == nil {
		return
	}
	if d := b.p.target(); d == nil || d.ID() != s.doc.ID() {
		b.p.h.Post(b.p.syncTarget)
	}
	active := top && b.focused
	l := b.layout(c)
	b.shown = b.shown[:0]
	b.drawExpand(c, active)
	b.shown = append(b.shown, itemFind)
	b.find.Draw(c.Sub(draw.Rect{X: l.inputX, W: l.inputW, H: 1}), active && b.item == itemFind)
	if b.expanded {
		b.shown = append(b.shown, itemReplace)
	}
	x := l.inputX + l.inputW + 1
	for _, toggle := range l.toggles {
		x += b.drawButton(c, x, 0, toggle, active) + toggleGap
	}
	if l.counter {
		b.drawCounter(c, x, s)
		x += counterWidth + 1
	}
	for _, nav := range l.navigation {
		x += b.drawButton(c, x, 0, nav, active)
	}
	row := 1
	if b.expanded {
		b.drawReplaceRow(c, l, row, active)
		row++
	}
	if s.problem != "" {
		c.TextTruncated(l.inputX, row, c.Width()-l.inputX, s.problem, b.errorStyle(c))
	}
	b.shown = append(b.shown, itemExpand)
	if !b.visible(b.item) {
		b.item = itemFind
	}
}

func (b *bar) errorStyle(c draw.Canvas) draw.Style {
	return c.StyleOn(theme.GutterError, theme.Dialog)
}

func (b *bar) drawExpand(c draw.Canvas, active bool) {
	glyph := icons.ChevronRight
	if b.expanded {
		glyph = icons.ChevronDown
	}
	st := c.StyleOn(theme.TextMuted, theme.Dialog)
	if b.hover == itemExpand {
		st = c.StyleOn(theme.Text, theme.Dialog)
	}
	if active && b.item == itemExpand {
		st = c.Style(theme.ButtonFocused)
	}
	rect := draw.Rect{W: expandWidth, H: 1}
	c.Fill(draw.Rect{W: 1, H: 1}, st)
	c.TextMax(0, 0, 1, c.Icon(glyph), st)
	c.OnMouse(rect, b.mouse(itemExpand))
}

func (b *bar) drawCounter(c draw.Canvas, x int, s *session) {
	text, failed := s.counter()
	st := c.StyleOn(theme.TextMuted, theme.Dialog)
	if failed {
		st = b.errorStyle(c)
	}
	if text == "Searching" {
		text += c.Icon(icons.Ellipsis)
	}
	c.TextTruncated(x, 0, counterWidth, text, st)
}

func (b *bar) buttonStyle(c draw.Canvas, btn button, keyboard bool) draw.Style {
	switch {
	case btn.pressed:
		return c.Style(theme.StatusAccent).With(draw.Bold)
	case keyboard:
		return c.Style(theme.ButtonFocused)
	case b.hover == btn.item:
		return c.StyleOn(theme.Text, theme.Dialog)
	}
	return c.StyleOn(theme.TextMuted, theme.Dialog)
}

func (b *bar) drawButton(c draw.Canvas, x, y int, btn button, active bool) int {
	w := btn.width()
	keyboard := active && b.item == btn.item
	st := b.buttonStyle(c, btn, keyboard)
	rect := draw.Rect{X: x, Y: y, W: w, H: 1}
	c.Fill(rect, st)
	if keyboard && btn.pressed {
		c.Text(x, y, "[", st)
		c.Text(x+w-1, y, "]", st)
	}
	c.TextMax(x+1, y, w-2, btn.label, st)
	c.OnMouse(rect, b.mouse(btn.item))
	b.shown = append(b.shown, btn.item)
	return w
}

func (b *bar) drawTextButton(c draw.Canvas, x, y int, btn button, active bool) int {
	w := draw.TextWidth(btn.label) + 2
	st := c.Style(theme.Button)
	if active && b.item == btn.item {
		st = c.Style(theme.ButtonFocused)
	}
	rect := draw.Rect{X: x, Y: y, W: w, H: 1}
	c.Fill(rect, st)
	c.TextMax(x+1, y, w-2, btn.label, st)
	c.OnMouse(rect, b.mouse(btn.item))
	b.shown = append(b.shown, btn.item)
	return w
}

func (b *bar) drawReplaceRow(c draw.Canvas, l barLayout, y int, active bool) {
	keep := button{itemKeepCase, labelKeepCase, b.p.flags.keepCase}
	buttons := []button{{item: itemReplaceOne, label: labelReplace}, {item: itemReplaceAll, label: labelReplaceAll}}
	inputW := l.inputW
	if b.p.h.CommandEnabled(allNotesCommand) {
		allNotes := button{item: itemAllNotes, label: labelAllNotes}
		if room := c.Width() - l.inputX - 1 - keep.width() - toggleGap - buttonsWidth(append(buttons, allNotes), 1); room >= minInputWidth {
			buttons, inputW = append(buttons, allNotes), min(inputW, room)
		}
	}
	b.replace.Draw(c.Sub(draw.Rect{X: l.inputX, Y: y, W: inputW, H: 1}), active && b.item == itemReplace)
	x := l.inputX + inputW + 1
	if x+keep.width() <= c.Width() {
		x += b.drawButton(c, x, y, keep, active) + toggleGap
	}
	for _, btn := range buttons {
		if x+draw.TextWidth(btn.label)+2 > c.Width() {
			return
		}
		x += b.drawTextButton(c, x, y, btn, active) + 1
	}
}

func (b *bar) visible(it item) bool {
	for _, shown := range b.shown {
		if shown == it {
			return true
		}
	}
	return false
}

var tabOrder = []item{
	itemFind, itemReplace, itemCase, itemWord, itemRegex, itemScope,
	itemPrevious, itemNext, itemClose, itemKeepCase, itemReplaceOne, itemReplaceAll, itemAllNotes, itemExpand,
}

func (b *bar) cycle(step int) {
	at := 0
	for i, it := range tabOrder {
		if it == b.item {
			at = i
		}
	}
	for range tabOrder {
		at = (at + step + len(tabOrder)) % len(tabOrder)
		if b.visible(tabOrder[at]) {
			b.item = tabOrder[at]
			if input := b.input(); input != nil {
				input.SelectAll()
			}
			b.announce(b.item)
			return
		}
	}
}

func (b *bar) announceKeepCase() {
	state := "off"
	if b.p.flags.keepCase {
		state = "on"
	}
	b.p.h.SetStatusMessage("Preserve Case " + state)
}

func (b *bar) announce(it item) {
	if hint, ok := hints[it]; ok {
		b.p.h.SetStatusMessage(hint)
	}
}

func (b *bar) mouse(it item) draw.MouseHandler {
	return func(e draw.MouseEvent) {
		switch e.Action {
		case draw.MouseHover:
			if b.hover != it {
				b.hover = it
				b.announce(it)
			}
		case draw.MouseLeave:
			if b.hover == it {
				b.hover = itemNone
			}
		case draw.MousePress:
			if e.Button == draw.ButtonLeft {
				b.focused = true
				b.press(it)
			}
		}
	}
}

func (b *bar) press(it item) {
	p := b.p
	switch it {
	case itemCase:
		p.toggleFlag(&p.flags.matchCase)
	case itemWord:
		p.toggleFlag(&p.flags.wholeWord)
	case itemRegex:
		p.toggleFlag(&p.flags.regex)
	case itemScope:
		p.toggleScope()
	case itemPrevious:
		p.findHistory.add(p.s.pattern)
		p.step(false)
	case itemNext:
		p.findHistory.add(p.s.pattern)
		p.step(true)
	case itemClose:
		p.close(true)
	case itemKeepCase:
		p.flags.keepCase = !p.flags.keepCase
	case itemReplaceOne:
		p.replaceCurrent()
	case itemReplaceAll:
		p.replaceAll()
	case itemAllNotes:
		p.close(true)
		p.h.RunCommand(allNotesCommand)
	case itemExpand:
		b.expanded = !b.expanded
		if !b.expanded && (b.item == itemReplace || b.item == itemKeepCase || b.item == itemReplaceOne || b.item == itemReplaceAll || b.item == itemAllNotes) {
			b.item = itemFind
		}
	}
}

func (b *bar) Cancel() { b.focused = false }

func (b *bar) FocusChanged(focused bool) {
	if !focused {
		b.focused = false
	}
}

func (b *bar) HandleMouse(e plugin.MouseEvent) bool {
	if e.Action == draw.MousePress {
		b.focused = true
	}
	return true
}

func (b *bar) HandlePaste(text string) bool {
	if !b.focused {
		return false
	}
	if input := b.input(); input != nil {
		b.paste(input, text)
	}
	return true
}

var replacementEscaper = strings.NewReplacer(`\`, `\\`, `$`, `$$`)

func (b *bar) paste(input *widget.Input, text string) {
	if input != b.find && input != b.replace || !strings.ContainsAny(strings.TrimRight(text, "\r\n"), "\r\n") {
		input.HandlePaste(text)
		return
	}
	p := b.p
	lines := strings.Split(strings.ReplaceAll(strings.ReplaceAll(text, "\r\n", "\n"), "\r", "\n"), "\n")
	if input == b.replace {
		if !p.flags.regex {
			b.find.SetValue(regexp.QuoteMeta(b.find.Value()))
			p.flags.regex, p.autoRegex = true, true
			p.rebuildQuery()
			p.searchNow()
			p.h.SetStatusMessage("Multi-line replace uses a regular expression: each line break is \\n")
		}
		for i, line := range lines {
			lines[i] = replacementEscaper.Replace(line)
		}
		input.HandlePaste(strings.Join(lines, `\n`))
		return
	}
	if !p.flags.regex {
		for i, line := range lines {
			lines[i] = regexp.QuoteMeta(line)
		}
		p.flags.regex, p.autoRegex = true, true
		p.h.SetStatusMessage("Multi-line search uses a regular expression: each line break is \\n")
	}
	input.HandlePaste(strings.Join(lines, `\n`))
}

func (b *bar) input() *widget.Input {
	switch b.item {
	case itemFind:
		return b.find
	case itemReplace:
		return b.replace
	}
	return nil
}

func (b *bar) HandleKey(e plugin.KeyEvent) bool {
	p := b.p
	if p.s == nil {
		return false
	}
	if !b.focused {
		if e.Key == "esc" && !p.h.CompletionVisible() {
			p.close(true)
			return true
		}
		return false
	}
	switch e.Key {
	case "esc":
		p.close(true)
	case "tab":
		b.cycle(1)
	case "shift+tab":
		b.cycle(-1)
	case "alt+c":
		b.press(itemCase)
	case "alt+w":
		b.press(itemWord)
	case "alt+r":
		b.press(itemRegex)
	case "alt+l":
		b.press(itemScope)
	case "alt+p":
		if b.expanded {
			b.press(itemKeepCase)
			b.announceKeepCase()
		}
	case "f3":
		b.press(itemNext)
	case "shift+f3":
		b.press(itemPrevious)
	case "alt+a", "alt+enter", "ctrl+enter":
		if b.expanded {
			p.replaceAll()
		}
	default:
		return b.itemKey(e)
	}
	return true
}

func (b *bar) itemKey(e plugin.KeyEvent) bool {
	switch b.item {
	case itemFind:
		return b.findKey(e)
	case itemReplace:
		return b.replaceKey(e)
	}
	switch e.Key {
	case "enter", "space":
		b.press(b.item)
	case "left", "up":
		b.cycle(-1)
	case "right", "down":
		b.cycle(1)
	default:
		return b.p.swallows(e)
	}
	return true
}

func (b *bar) findKey(e plugin.KeyEvent) bool {
	p := b.p
	switch e.Key {
	case "enter":
		b.press(itemNext)
	case "shift+enter":
		b.press(itemPrevious)
	case "up":
		b.recall(b.find, p.findHistory.older)
	case "down":
		b.recall(b.find, p.findHistory.newer)
	default:
		return b.inputKey(b.find, e)
	}
	return true
}

func (b *bar) replaceKey(e plugin.KeyEvent) bool {
	p := b.p
	switch e.Key {
	case "enter":
		p.replaceCurrent()
	case "up":
		b.recall(b.replace, p.replaceHistory.older)
	case "down":
		b.recall(b.replace, p.replaceHistory.newer)
	default:
		return b.inputKey(b.replace, e)
	}
	return true
}

func (b *bar) recall(input *widget.Input, pick func(current string) (string, bool)) {
	value, ok := pick(input.Value())
	if !ok {
		return
	}
	input.SetValue(value)
	if input == b.find {
		b.p.queryChanged()
	}
}

func (b *bar) inputKey(input *widget.Input, e plugin.KeyEvent) bool {
	p := b.p
	switch e.Key {
	case "ctrl+h":
		if p.enhancedKeyboard() {
			p.open(true)
			return true
		}
	case "ctrl+v", "shift+insert":
		b.paste(input, p.h.ClipboardText())
		return true
	case "ctrl+c", "ctrl+insert":
		p.h.CopyText(clipped(input))
		return true
	case "ctrl+x", "shift+delete":
		p.h.CopyText(clipped(input))
		if input.SelectedText() == "" {
			input.SelectAll()
		}
		input.HandleKey(plugin.KeyEvent{Key: "delete"})
		return true
	}
	if p.documentHistoryKey(e) {
		return false
	}
	if input.HandleKey(e) {
		return true
	}
	return p.swallows(e)
}

func clipped(input *widget.Input) string {
	if text := input.SelectedText(); text != "" {
		return text
	}
	return input.Value()
}
