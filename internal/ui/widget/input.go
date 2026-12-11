package widget

import (
	"unicode"
	"unicode/utf8"

	"mdoffice/internal/core/buffer"
	"mdoffice/internal/core/theme"
	"mdoffice/internal/plugin"
	"mdoffice/internal/ui/draw"
)

type Input struct {
	Placeholder string
	Prefix      string
	OnChange    func(value string)
	OnPress     func()

	value  string
	cursor int
	anchor int
	scroll int

	undone  []inputState
	redone  []inputState
	typedAt int
}

type inputState struct {
	value          string
	cursor, anchor int
}

const (
	inputHistoryLimit = 200
	notTyping         = -1
)

func NewInput() *Input { return &Input{typedAt: notTyping} }

func (i *Input) Value() string { return i.value }

func (i *Input) SetValue(s string) {
	i.value = singleLine(s)
	i.cursor, i.anchor = len(i.value), len(i.value)
	i.undone, i.redone, i.typedAt = nil, nil, notTyping
}

func (i *Input) state() inputState { return inputState{i.value, i.cursor, i.anchor} }

func (i *Input) remember(lo, hi int, text string) {
	typing := lo == hi && text != "" && !isSpaceText(text)
	if !(typing && i.typedAt == lo && len(i.undone) > 0) {
		i.undone = append(i.undone, i.state())
		if extra := len(i.undone) - inputHistoryLimit; extra > 0 {
			i.undone = append([]inputState(nil), i.undone[extra:]...)
		}
	}
	i.redone = nil
	i.typedAt = notTyping
	if typing {
		i.typedAt = lo + len(text)
	}
}

func isSpaceText(text string) bool {
	for _, r := range text {
		if !unicode.IsSpace(r) {
			return false
		}
	}
	return true
}

func (i *Input) restore(from, to *[]inputState) bool {
	if len(*from) == 0 {
		return false
	}
	*to = append(*to, i.state())
	last := (*from)[len(*from)-1]
	*from = (*from)[:len(*from)-1]
	i.value, i.cursor, i.anchor, i.typedAt = last.value, last.cursor, last.anchor, notTyping
	i.notifyChange()
	return true
}

func (i *Input) Undo() bool { return i.restore(&i.undone, &i.redone) }

func (i *Input) Redo() bool { return i.restore(&i.redone, &i.undone) }

func (i *Input) CopyText(cut bool) (string, bool) {
	text := i.SelectedText()
	if text == "" {
		return "", false
	}
	if cut {
		i.insert("")
	}
	return text, true
}

func (i *Input) Clear() { i.SetValue("") }

func (i *Input) Cursor() int { return i.cursor }

func (i *Input) SetCursor(col int) {
	i.moveTo(buffer.SnapCol(i.value, col), false)
}

func (i *Input) Selection() (start, end int) {
	return min(i.cursor, i.anchor), max(i.cursor, i.anchor)
}

func (i *Input) SelectedText() string {
	lo, hi := i.Selection()
	return i.value[lo:hi]
}

func (i *Input) SelectAll() { i.anchor, i.cursor = 0, len(i.value) }

func (i *Input) hasSelection() bool { return i.cursor != i.anchor }

func (i *Input) moveTo(col int, extend bool) {
	i.cursor = col
	if !extend {
		i.anchor = col
	}
}

func (i *Input) notifyChange() {
	if i.OnChange != nil {
		i.OnChange(i.value)
	}
}

func (i *Input) replace(lo, hi int, text string) bool {
	if lo == hi && text == "" {
		return false
	}
	i.remember(lo, hi, text)
	i.value = i.value[:lo] + text + i.value[hi:]
	i.moveTo(lo+len(text), false)
	i.notifyChange()
	return true
}

func (i *Input) insert(text string) {
	lo, hi := i.Selection()
	i.replace(lo, hi, text)
}

func (i *Input) deleteTo(col int) {
	if i.hasSelection() {
		i.insert("")
		return
	}
	i.replace(min(col, i.cursor), max(col, i.cursor), "")
}

func (i *Input) moveLeft(extend bool) {
	if lo, _ := i.Selection(); i.hasSelection() && !extend {
		i.moveTo(lo, false)
		return
	}
	i.moveTo(buffer.PrevCol(i.value, i.cursor), extend)
}

func (i *Input) moveRight(extend bool) {
	if _, hi := i.Selection(); i.hasSelection() && !extend {
		i.moveTo(hi, false)
		return
	}
	i.moveTo(buffer.NextCol(i.value, i.cursor), extend)
}

func (i *Input) HandleKey(e plugin.KeyEvent) bool {
	switch e.Key {
	case "left":
		i.moveLeft(false)
	case "shift+left":
		i.moveLeft(true)
	case "right":
		i.moveRight(false)
	case "shift+right":
		i.moveRight(true)
	case "ctrl+left", "alt+left":
		i.moveTo(wordLeft(i.value, i.cursor), false)
	case "ctrl+shift+left", "alt+shift+left":
		i.moveTo(wordLeft(i.value, i.cursor), true)
	case "ctrl+right", "alt+right":
		i.moveTo(wordRight(i.value, i.cursor), false)
	case "ctrl+shift+right", "alt+shift+right":
		i.moveTo(wordRight(i.value, i.cursor), true)
	case "ctrl+z":
		i.Undo()
	case "ctrl+y", "ctrl+shift+z":
		i.Redo()
	case "home":
		i.moveTo(0, false)
	case "shift+home":
		i.moveTo(0, true)
	case "end":
		i.moveTo(len(i.value), false)
	case "shift+end":
		i.moveTo(len(i.value), true)
	case "ctrl+a":
		i.SelectAll()
	case "backspace", "shift+backspace":
		i.deleteTo(buffer.PrevCol(i.value, i.cursor))
	case "delete":
		i.deleteTo(buffer.NextCol(i.value, i.cursor))
	case "ctrl+h", "ctrl+backspace", "alt+backspace", "ctrl+w":
		i.deleteTo(wordLeft(i.value, i.cursor))
	case "ctrl+delete", "alt+delete":
		i.deleteTo(wordRight(i.value, i.cursor))
	case "ctrl+u":
		i.deleteTo(0)
	case "tab", "enter", "esc":
		return false
	default:
		text := typedText(e)
		if text == "" {
			return false
		}
		i.insert(text)
	}
	return true
}

func (i *Input) HandlePaste(text string) bool {
	text = singleLine(text)
	if text == "" {
		return false
	}
	i.typedAt = notTyping
	i.insert(text)
	i.typedAt = notTyping
	return true
}

func (i *Input) cellOf(col int) int { return buffer.ColToCell(i.value, col, 1) }

func (i *Input) scrollIntoView(width int) {
	cursor := i.cellOf(i.cursor)
	if cursor < i.scroll {
		i.scroll = cursor
	}
	if cursor >= i.scroll+width {
		i.scroll = cursor - width + 1
	}
	i.scroll = draw.Clamp(i.scroll, 0, i.cellOf(len(i.value))+1-width)
}

func (i *Input) Draw(c draw.Canvas, focused bool) {
	w, h := c.Size()
	if w <= 0 || h <= 0 {
		return
	}
	base := c.Style(theme.Input)
	c.Fill(draw.Rect{W: w, H: 1}, base)
	textX := c.TextMax(0, 0, w, i.Prefix, mutedOn(c, base))
	c.OnMouse(draw.Rect{W: w, H: 1}, i.mouseHandler(textX))
	textW := w - textX
	if textW <= 0 {
		return
	}
	i.scrollIntoView(textW)
	area := c.Sub(draw.Rect{X: textX, W: textW, H: 1})
	if i.value == "" {
		area.TextTruncated(0, 0, textW, c.Icons().Label(i.Placeholder), c.Style(theme.InputPlaceholder))
	} else {
		i.drawValue(area, base, focused)
	}
	if focused {
		area.ShowCursor(i.cellOf(i.cursor)-i.scroll, 0, draw.CursorBar)
	}
}

func (i *Input) drawValue(c draw.Canvas, base draw.Style, focused bool) {
	selected := c.Style(theme.Selection).Over(base)
	lo, hi := i.Selection()
	x := -i.scroll
	buffer.EachCluster(i.value, func(start, end, cw int) bool {
		if x >= c.Width() {
			return false
		}
		if x+cw > 0 {
			st := base
			if focused && start >= lo && start < hi {
				st = selected
			}
			if x < 0 {
				c.Fill(draw.Rect{W: x + cw, H: 1}, st)
			} else {
				c.TextMax(x, 0, cw, i.value[start:end], st)
			}
		}
		x += cw
		return true
	})
}

func (i *Input) mouseHandler(textX int) draw.MouseHandler {
	dragging := false
	return func(e draw.MouseEvent) {
		col := buffer.CellToCol(i.value, max(0, e.X-textX+i.scroll), 1)
		switch e.Action {
		case draw.MousePress:
			dragging = false
			if e.Button != draw.ButtonLeft {
				return
			}
			if i.OnPress != nil {
				i.OnPress()
			}
			switch {
			case e.Clicks == 2:
				i.anchor, i.cursor = wordRangeAt(i.value, col)
			case e.Clicks >= 3:
				i.SelectAll()
			default:
				dragging = true
				i.moveTo(col, e.Shift)
			}
		case draw.MouseDrag:
			if dragging {
				i.moveTo(col, true)
			}
		case draw.MouseRelease:
			dragging = false
		}
	}
}

type charClass uint8

const (
	classSpace charClass = iota
	classWord
	classPunct
)

func classOfCluster(cluster string) charClass {
	r, _ := utf8.DecodeRuneInString(cluster)
	switch {
	case unicode.IsSpace(r):
		return classSpace
	case r == '_', unicode.IsLetter(r), unicode.IsNumber(r), unicode.IsMark(r):
		return classWord
	}
	return classPunct
}

type clusterSpan struct {
	start, end int
	class      charClass
}

func clusterSpans(s string) []clusterSpan {
	spans := make([]clusterSpan, 0, len(s))
	buffer.EachCluster(s, func(start, end, _ int) bool {
		spans = append(spans, clusterSpan{start, end, classOfCluster(s[start:end])})
		return true
	})
	return spans
}

func spanIndex(spans []clusterSpan, col int) int {
	i := 0
	for i < len(spans) && spans[i].start < col {
		i++
	}
	return i
}

func spanStart(spans []clusterSpan, i int, s string) int {
	if i >= len(spans) {
		return len(s)
	}
	return spans[i].start
}

func wordLeft(s string, col int) int {
	spans := clusterSpans(s)
	i := spanIndex(spans, col)
	for i > 0 && spans[i-1].class == classSpace {
		i--
	}
	if i > 0 {
		class := spans[i-1].class
		for i > 0 && spans[i-1].class == class {
			i--
		}
	}
	return spanStart(spans, i, s)
}

func wordRight(s string, col int) int {
	spans := clusterSpans(s)
	i := spanIndex(spans, col)
	for i < len(spans) && spans[i].class == classSpace {
		i++
	}
	if i < len(spans) {
		class := spans[i].class
		for i < len(spans) && spans[i].class == class {
			i++
		}
	}
	return spanStart(spans, i, s)
}

func wordRangeAt(s string, col int) (start, end int) {
	spans := clusterSpans(s)
	if len(spans) == 0 {
		return 0, 0
	}
	i := min(spanIndex(spans, col), len(spans)-1)
	if spans[i].start > col && i > 0 {
		i--
	}
	lo, hi := i, i
	for lo > 0 && spans[lo-1].class == spans[i].class {
		lo--
	}
	for hi+1 < len(spans) && spans[hi+1].class == spans[i].class {
		hi++
	}
	return spans[lo].start, spans[hi].end
}
