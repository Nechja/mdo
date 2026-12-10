package editor

import (
	"strings"
	"sync/atomic"

	"mdoffice/internal/core/buffer"
	"mdoffice/internal/core/markdown"
	"mdoffice/internal/plugin"
)

type Editor struct {
	buf    *buffer.Buffer
	md     *markdown.Cache
	cfg    Config
	hooks  Hooks
	cancel func()
	views  map[int]*lineView

	top, topRow, left int

	originX, originY int
	width, height    int
	cursorInView     bool
	pending          pendingReveal
	follow           pendingReveal
	scrolled         bool
	drawnPos         buffer.Pos
	drag             dragState
	rowEnd           rowEndHold
	markColumn       bool
	decorating       bool
	drawnCursor      screenCell
	decos            map[int]plugin.LineDecorations
	noteHits         []noteHit
	hasBlocks        bool
	collapsed        map[int]bool
	expanded         map[int]bool
	hidden           []lineSpan
	gutterHover      int
	sticky           []int
}

type screenCell struct {
	x, y int
	ok   bool
}

type rowEndHold struct {
	active  bool
	pos     buffer.Pos
	version uint64
}

type pendingReveal struct {
	active bool
	cursor bool
	pos    buffer.Pos
	center bool
}

func New(buf *buffer.Buffer, md *markdown.Cache) *Editor {
	e := &Editor{buf: buf, md: md, cfg: DefaultConfig(), views: map[int]*lineView{}, decos: map[int]plugin.LineDecorations{}, gutterHover: -1}
	e.cancel = buf.OnChange(e.dropViews)
	return e
}

func (e *Editor) Close() {
	if e.cancel != nil {
		e.cancel()
		e.cancel = nil
	}
}

func (e *Editor) Buffer() *buffer.Buffer { return e.buf }

func (e *Editor) Config() Config { return e.cfg }

func (e *Editor) SetConfig(c Config) {
	follow := e.cursorInView && (c.Wrap != e.cfg.Wrap || c.WrapColumn != e.cfg.WrapColumn)
	e.cfg = c
	e.Invalidate()
	if follow {
		e.RevealCursor()
	}
}

func (e *Editor) SetHooks(h Hooks) {
	e.hooks = h
	e.Invalidate()
}

func (e *Editor) Invalidate() {
	clear(e.views)
	clear(e.decos)
}

type snapshot struct {
	version           uint64
	sel               buffer.Selection
	top, topRow, left int
	folds, expanded   int
}

func (e *Editor) snapshot() snapshot {
	return snapshot{e.buf.Version(), e.buf.Selection(), e.top, e.topRow, e.left, len(e.collapsed), len(e.expanded)}
}

func (e *Editor) Exec(a Action) bool {
	before := e.snapshot()
	switch a {
	case ScrollLineUp:
		e.ScrollBy(-1)
	case ScrollLineDown:
		e.ScrollBy(1)
	case Fold:
		e.Fold(e.buf.Cursor().Line)
	case Unfold:
		e.Unfold(e.buf.Cursor().Line)
	case FoldAll:
		e.FoldAll()
	case UnfoldAll:
		e.UnfoldAll()
	default:
		held := e.rowEnd
		e.perform(a)
		if e.rowEnd == held {
			e.releaseRowEnd()
		}
		switch a {
		case CursorLeft, SelectLeft, CursorWordLeft, SelectWordLeft:
			e.skipHidden(true, a == SelectLeft || a == SelectWordLeft)
		case CursorRight, SelectRight, CursorWordRight, SelectWordRight:
			e.skipHidden(false, a == SelectRight || a == SelectWordRight)
		}
		e.RevealCursor()
	}
	return e.snapshot() != before
}

func (e *Editor) perform(a Action) {
	switch a {
	case CursorLeft, SelectLeft:
		e.buf.MoveLeft(a == SelectLeft)
	case CursorRight, SelectRight:
		e.buf.MoveRight(a == SelectRight)
	case CursorUp, SelectUp:
		e.moveRows(-1, a == SelectUp)
	case CursorDown, SelectDown:
		e.moveRows(1, a == SelectDown)
	case CursorWordLeft, SelectWordLeft:
		e.buf.MoveWordLeft(a == SelectWordLeft)
	case CursorWordRight, SelectWordRight:
		e.buf.MoveWordRight(a == SelectWordRight)
	case CursorLineStart, SelectLineStart:
		e.moveRowStart(a == SelectLineStart)
	case CursorLineEnd, SelectLineEnd:
		e.moveRowEnd(a == SelectLineEnd)
	case CursorDocStart, SelectDocStart:
		e.buf.MoveDocStart(a == SelectDocStart)
	case CursorDocEnd, SelectDocEnd:
		e.buf.MoveDocEnd(a == SelectDocEnd)
	case CursorPageUp, SelectPageUp:
		e.movePage(-1, a == SelectPageUp)
	case CursorPageDown, SelectPageDown:
		e.movePage(1, a == SelectPageDown)
	case SelectAll:
		e.buf.SelectAll()
	case SelectLine:
		e.expandSelectionToLines()
	case SelectWord:
		e.buf.SelectWordAt(e.buf.Cursor())
	case ClearSelection:
		e.buf.MoveTo(e.buf.Cursor(), false)
	case Backspace:
		e.buf.Backspace()
	case Delete:
		e.buf.Delete()
	case DeleteWordLeft:
		e.buf.DeleteWordLeft()
	case DeleteWordRight:
		e.buf.DeleteWordRight()
	case DeleteLine:
		e.buf.DeleteLines()
	case Newline:
		e.buf.Newline()
	case Indent:
		e.buf.Tab()
	case Outdent:
		e.buf.Outdent()
	case MoveLineUp:
		e.buf.MoveLinesUp()
	case MoveLineDown:
		e.buf.MoveLinesDown()
	case DuplicateLine:
		e.buf.DuplicateLines()
	case ToggleComment:
		e.toggleComment()
	case Undo:
		e.buf.Undo()
	case Redo:
		e.buf.Redo()
	}
}

func (e *Editor) expandSelectionToLines() {
	r := e.buf.Selection().Range()
	e.buf.SetSelection(buffer.Selection{
		Anchor: buffer.Pos{Line: r.Start.Line},
		Head:   e.lineBreakAfter(r.End.Line),
	})
}

func (e *Editor) lineBreakAfter(line int) buffer.Pos {
	if line >= e.buf.LineCount()-1 {
		return e.buf.End()
	}
	return buffer.Pos{Line: line + 1}
}

func (e *Editor) InsertText(text string) {
	held := e.heldAbove(e.buf.Cursor())
	e.buf.Type(text)
	e.releaseRowEnd()
	if held {
		e.holdRowEnd(e.buf.Cursor())
	}
	e.RevealCursor()
}

var copiedLine atomic.Value

func isCopiedLine(text string) bool {
	line, _ := copiedLine.Load().(string)
	return text != "" && text == line
}

func (e *Editor) Paste(text string) {
	text = strings.ReplaceAll(strings.ReplaceAll(text, "\r\n", "\n"), "\r", "\n")
	text = strings.ReplaceAll(text, "\x00", "")
	e.buf.BreakUndo()
	if !e.buf.HasSelection() && isCopiedLine(text) {
		e.buf.InsertLinesAbove(text)
	} else {
		e.buf.InsertText(text)
	}
	e.buf.BreakUndo()
	e.RevealCursor()
}

func (e *Editor) CopyText() string {
	if e.buf.HasSelection() {
		copiedLine.Store("")
		return e.buf.SelectedText()
	}
	line := e.buf.Line(e.buf.Cursor().Line) + "\n"
	copiedLine.Store(line)
	return line
}

func (e *Editor) CutText() string {
	text := e.CopyText()
	e.buf.BreakUndo()
	if !e.buf.DeleteSelection() {
		e.buf.DeleteLines()
	}
	e.buf.BreakUndo()
	e.RevealCursor()
	return text
}
