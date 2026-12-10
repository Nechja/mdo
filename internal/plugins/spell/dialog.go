package spell

import (
	"fmt"
	"strings"

	"mdoffice/internal/core/buffer"
	"mdoffice/internal/core/theme"
	"mdoffice/internal/icons"
	"mdoffice/internal/plugin"
	"mdoffice/internal/ui/draw"
	"mdoffice/internal/ui/widget"
)

const (
	walkWidth       = 64
	walkHeight      = 10
	walkButtonWidth = 16
)

type walkFocus int

const (
	focusSuggestions walkFocus = iota
	focusReplacement
	focusButtons
	walkFocusCount
)

type walkButton struct {
	label    string
	mnemonic int
	row      int
	run      func(w *walkthrough)
}

var walkButtons = []walkButton{
	{"Change", 0, 0, (*walkthrough).change},
	{"Change All", 8, 1, (*walkthrough).changeAll},
	{"Ignore", 0, 3, (*walkthrough).ignore},
	{"Ignore All", 1, 4, (*walkthrough).ignoreAll},
	{"Add", 0, 6, (*walkthrough).add},
	{"Close", -1, 8, (*walkthrough).close},
}

func (b walkButton) key() string {
	if b.mnemonic < 0 {
		return ""
	}
	return strings.ToLower(b.label[b.mnemonic : b.mnemonic+1])
}

type walkthrough struct {
	p           *Plugin
	d           plugin.Document
	handle      plugin.OverlayHandle
	current     misspelling
	pointer     buffer.Pos
	stop        buffer.Pos
	wrapped     bool
	replacement *widget.Input
	list        *widget.List
	suggestions []string
	focus       walkFocus
	button      int
	changes     int
}

func (p *Plugin) openWalkthrough() {
	d := p.h.ActiveDocument()
	switch {
	case d == nil:
		return
	case p.enabled && p.missing != "":
		p.explainMissing()
		return
	case !p.ready():
		return
	}
	if p.skipReason(d) != "" {
		p.h.Toast(plugin.ToastInfo, p.skipMessage(d))
		return
	}
	w := &walkthrough{p: p, d: d, replacement: widget.NewInput(), list: widget.NewList()}
	w.pointer = d.Buffer().Selection().Range().Start
	if m, ok := p.misspellingAt(d, w.pointer); ok {
		w.pointer.Col = m.Start
	}
	w.stop = w.pointer
	w.list.EmptyText = "No suggestions"
	w.list.OnSelect = func(i int) { w.replacement.SetValue(w.suggestions[i]) }
	w.list.OnAccept = func(int) { w.change() }
	w.replacement.OnPress = func() { w.focus = focusReplacement }
	w.replacement.Prefix = " "
	if !w.locate() {
		p.h.Toast(plugin.ToastSuccess, "No spelling problems found")
		return
	}
	w.handle = p.h.OpenOverlay(plugin.Overlay{
		Component: w, Title: "Check Spelling · " + languageName(p.checker.Language()), Modal: true,
		Measure: func(maxW, maxH int) (int, int) { return min(walkWidth, maxW), min(walkHeight, maxH) },
	})
}

func (w *walkthrough) find() (misspelling, bool) {
	st := w.p.state(w.d)
	for {
		for line := w.pointer.Line; line < len(st.entries); line++ {
			for _, m := range w.p.ensureChecked(w.d, st, line) {
				if line == w.pointer.Line && m.Start < w.pointer.Col {
					continue
				}
				if w.wrapped && (line > w.stop.Line || (line == w.stop.Line && m.Start >= w.stop.Col)) {
					return misspelling{}, false
				}
				return misspelling{line: line, Misspelling: m}, true
			}
			if w.wrapped && line >= w.stop.Line {
				return misspelling{}, false
			}
		}
		if w.wrapped {
			return misspelling{}, false
		}
		w.wrapped, w.pointer = true, buffer.Pos{}
	}
}

func (w *walkthrough) locate() bool {
	m, ok := w.find()
	if !ok {
		return false
	}
	w.current = m
	w.pointer = buffer.Pos{Line: m.line, Col: m.Start}
	w.suggestions = w.p.checker.Suggest(m.Word, 8)
	rows := make([]widget.Row, len(w.suggestions))
	for i, s := range w.suggestions {
		rows[i] = widget.Row{Label: s}
	}
	w.list.SetRows(rows)
	w.list.SetSelected(0)
	w.replacement.SetValue(m.Word)
	if len(w.suggestions) > 0 {
		w.replacement.SetValue(w.suggestions[0])
	}
	if w.focus == focusButtons {
		w.focus = focusSuggestions
	}
	w.p.h.RevealRange(w.d, m.textRange())
	return true
}

func (w *walkthrough) advance() {
	if w.locate() {
		return
	}
	w.handle.Close()
	b := w.d.Buffer()
	b.MoveTo(b.Cursor(), false)
	done := "Spelling check complete"
	if w.changes > 0 {
		done += fmt.Sprintf(" · %d changed", w.changes)
	}
	w.p.h.Toast(plugin.ToastSuccess, done)
}

func (w *walkthrough) shiftStop(line, col, delta int) {
	if w.stop.Line == line && w.stop.Col > col {
		w.stop.Col = max(col, w.stop.Col+delta)
	}
}

func (w *walkthrough) change() {
	with := w.replacement.Value()
	if with == "" || with == w.current.Word {
		w.p.h.SetStatusMessage("Type a replacement or pick a suggestion")
		return
	}
	if w.p.replace(w.d, w.current, with) {
		w.changes++
		w.shiftStop(w.current.line, w.current.Start, len(with)-len(w.current.Word))
		w.pointer.Col = w.current.Start + len(with)
	}
	w.advance()
}

func (w *walkthrough) changeAll() {
	with := w.replacement.Value()
	if with == "" || with == w.current.Word {
		w.p.h.SetStatusMessage("Type a replacement or pick a suggestion")
		return
	}
	word := w.current.Word
	for _, e := range w.p.occurrences(w.d, word) {
		if e.Range.Start.Line == w.stop.Line && e.Range.Start.Col < w.stop.Col {
			w.stop.Col += len(with) - len(word)
		}
	}
	w.changes += w.p.replaceAll(w.d, word, with)
	w.pointer.Col = w.current.Start + len(with)
	w.advance()
}

func (w *walkthrough) ignore() {
	w.p.ignoreOnce(w.d, w.current)
	w.pointer.Col = w.current.End
	w.advance()
}

func (w *walkthrough) ignoreAll() {
	w.p.ignoreAll(w.current.Word)
	w.advance()
}

func (w *walkthrough) add() {
	w.p.addWord(w.current.Word)
	w.advance()
}

func (w *walkthrough) close() { w.handle.Close() }

func (w *walkthrough) Cancel() { w.close() }

func (w *walkthrough) HandleKey(e plugin.KeyEvent) bool {
	for i, b := range walkButtons {
		key := b.key()
		if key == "" {
			continue
		}
		if e.Key == "alt+"+key || (w.focus != focusReplacement && strings.ToLower(e.Text) == key) {
			w.button = i
			b.run(w)
			return true
		}
	}
	switch e.Key {
	case "esc":
		w.close()
		return true
	case "tab":
		w.focus = (w.focus + 1) % walkFocusCount
		return true
	case "shift+tab":
		w.focus = (w.focus + walkFocusCount - 1) % walkFocusCount
		return true
	}
	switch w.focus {
	case focusReplacement:
		switch e.Key {
		case "enter":
			w.change()
		case "down":
			w.focus = focusSuggestions
		default:
			w.replacement.HandleKey(e)
		}
	case focusButtons:
		switch e.Key {
		case "up", "left":
			w.button = (w.button + len(walkButtons) - 1) % len(walkButtons)
		case "down", "right":
			w.button = (w.button + 1) % len(walkButtons)
		case "enter", "space":
			walkButtons[w.button].run(w)
		}
	default:
		switch {
		case e.Key == "enter":
			w.change()
		case e.Key == "up" && w.list.Selected() <= 0:
			w.focus = focusReplacement
		default:
			w.list.HandleKey(e)
		}
	}
	return true
}

func (w *walkthrough) HandleMouse(plugin.MouseEvent) bool { return false }

func (w *walkthrough) HandlePaste(text string) bool {
	if w.focus != focusReplacement {
		return false
	}
	return w.replacement.HandlePaste(text)
}

func (w *walkthrough) Draw(c draw.Canvas, focused bool) {
	width, height := c.Size()
	text := c.StyleOn(theme.Text, theme.Dialog)
	muted := c.StyleOn(theme.TextMuted, theme.Dialog)
	buttons := min(walkButtonWidth, max(0, width/3))
	left := width - buttons - 3
	if left < 8 {
		return
	}
	c.TextTruncated(1, 0, left, "Not in dictionary", muted)
	w.drawExcerpt(c.Sub(draw.Rect{X: 1, Y: 1, W: left, H: 1}), text)
	c.TextTruncated(1, 2, left, "Change to", muted)
	w.replacement.Draw(c.Sub(draw.Rect{X: 1, Y: 3, W: left, H: 1}), focused && w.focus == focusReplacement)
	c.TextTruncated(1, 4, left, "Suggestions", muted)
	if height > 5 {
		area := draw.Rect{X: 1, Y: 5, W: left, H: height - 5}
		c.OnMouse(area, func(e draw.MouseEvent) {
			if e.Action == draw.MousePress {
				w.focus = focusSuggestions
			}
		})
		w.list.Draw(c.Sub(area), focused && w.focus == focusSuggestions)
	}
	w.drawButtons(c.Sub(draw.Rect{X: width - buttons - 1, W: buttons, H: height}), focused)
}

func (w *walkthrough) drawExcerpt(c draw.Canvas, text draw.Style) {
	line := w.d.Buffer().Line(w.current.line)
	m := w.current
	if m.End > len(line) || line[m.Start:m.End] != m.Word {
		c.TextTruncated(0, 0, c.Width(), m.Word, text)
		return
	}
	ellipsis := c.Icon(icons.Ellipsis)
	before, after := strings.TrimLeft(line[:m.Start], " \t"), line[m.End:]
	room := max(0, c.Width()-draw.TextWidth(m.Word))
	lead := min(draw.TextWidth(before), max(room/2, room-draw.TextWidth(after)))
	if draw.TextWidth(before) > lead {
		before = ellipsis + tail(before, lead-draw.TextWidth(ellipsis))
	}
	x := c.Text(0, 0, before, text)
	flagged := c.Style(theme.DiagSpelling).Over(text).With(draw.Bold)
	x += c.TextMax(x, 0, c.Width()-x, m.Word, flagged)
	c.TextTruncated(x, 0, c.Width()-x, after, text)
}

func tail(s string, width int) string {
	for draw.TextWidth(s) > max(0, width) {
		end, _ := buffer.NextCluster(s, 0)
		s = s[end:]
	}
	return s
}

func (w *walkthrough) drawButtons(c draw.Canvas, focused bool) {
	compact := c.Height() <= walkButtons[len(walkButtons)-1].row
	for i, b := range walkButtons {
		y := b.row
		if compact {
			y = i
		}
		if y >= c.Height() {
			break
		}
		st := c.Style(theme.Button)
		if focused && w.focus == focusButtons && w.button == i {
			st = c.Style(theme.ButtonFocused)
		}
		rect := draw.Rect{Y: y, W: c.Width(), H: 1}
		c.Fill(rect, st)
		x := max(0, (c.Width()-draw.TextWidth(b.label))/2)
		c.TextTruncated(x, y, c.Width()-x, b.label, st)
		if b.mnemonic >= 0 {
			underlined := st
			underlined.Underline = draw.UnderlineSingle
			c.TextMax(x+b.mnemonic, y, 1, b.label[b.mnemonic:b.mnemonic+1], underlined)
		}
		index := i
		c.OnMouse(rect, func(e draw.MouseEvent) {
			if e.Action == draw.MousePress && e.Button == draw.ButtonLeft {
				w.focus, w.button = focusButtons, index
				walkButtons[index].run(w)
			}
		})
	}
}
