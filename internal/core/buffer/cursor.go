package buffer

func (b *Buffer) move(p Pos, extend bool) {
	b.sel.Head = p
	if !extend {
		b.sel.Anchor = p
	}
	b.broken = true
	b.sticky = -1
}

func (b *Buffer) SetSelection(s Selection) {
	b.sel = Selection{b.Clamp(s.Anchor), b.Clamp(s.Head)}
	b.broken = true
	b.sticky = -1
}

func (b *Buffer) MoveTo(p Pos, extend bool) { b.move(b.Clamp(p), extend) }

func (b *Buffer) MoveVertical(p Pos, sticky int, extend bool) {
	b.move(b.Clamp(p), extend)
	b.sticky = max(sticky, 0)
}

func (b *Buffer) StickyColumn() (int, bool) { return b.sticky, b.sticky >= 0 }

func (b *Buffer) prevPos(p Pos) Pos {
	if p.Col > 0 {
		return Pos{p.Line, PrevCol(b.lines[p.Line], p.Col)}
	}
	if p.Line > 0 {
		return Pos{p.Line - 1, len(b.lines[p.Line-1])}
	}
	return p
}

func (b *Buffer) nextPos(p Pos) Pos {
	if p.Col < len(b.lines[p.Line]) {
		return Pos{p.Line, NextCol(b.lines[p.Line], p.Col)}
	}
	if p.Line < len(b.lines)-1 {
		return Pos{p.Line + 1, 0}
	}
	return p
}

func (b *Buffer) MoveLeft(extend bool) {
	if !extend && !b.sel.Empty() {
		b.move(b.sel.Range().Start, false)
		return
	}
	b.move(b.prevPos(b.sel.Head), extend)
}

func (b *Buffer) MoveRight(extend bool) {
	if !extend && !b.sel.Empty() {
		b.move(b.sel.Range().End, false)
		return
	}
	b.move(b.nextPos(b.sel.Head), extend)
}

func (b *Buffer) MoveWordLeft(extend bool) { b.move(b.wordLeftPos(b.sel.Head), extend) }

func (b *Buffer) MoveWordRight(extend bool) { b.move(b.wordRightPos(b.sel.Head), extend) }

func (b *Buffer) moveLines(delta int, extend bool) {
	from := b.sel.Head
	if !extend && !b.sel.Empty() {
		r := b.sel.Range()
		from = r.End
		if delta < 0 {
			from = r.Start
		}
	}
	x := b.sticky
	if x < 0 {
		x = ColToCell(b.lines[from.Line], from.Col, b.opts.TabWidth)
	}
	var to Pos
	switch line := from.Line + delta; {
	case line < 0:
		to = Pos{}
	case line >= len(b.lines):
		to = b.End()
	default:
		to = Pos{line, CellToCol(b.lines[line], x, b.opts.TabWidth)}
	}
	b.move(to, extend)
	b.sticky = x
}

func (b *Buffer) MoveUp(extend bool) { b.moveLines(-1, extend) }

func (b *Buffer) MoveDown(extend bool) { b.moveLines(1, extend) }

func (b *Buffer) PageUp(n int, extend bool) { b.moveLines(-max(n, 1), extend) }

func (b *Buffer) PageDown(n int, extend bool) { b.moveLines(max(n, 1), extend) }

func (b *Buffer) FirstNonBlank(line int) int {
	s := b.Line(line)
	n := indentLen(s)
	if n == len(s) {
		return 0
	}
	return n
}

func (b *Buffer) MoveLineStart(extend bool) {
	h := b.sel.Head
	col := b.FirstNonBlank(h.Line)
	if h.Col == col {
		col = 0
	}
	b.move(Pos{h.Line, col}, extend)
}

func (b *Buffer) MoveLineEnd(extend bool) {
	h := b.sel.Head
	b.move(Pos{h.Line, len(b.lines[h.Line])}, extend)
}

func (b *Buffer) MoveDocStart(extend bool) { b.move(Pos{}, extend) }

func (b *Buffer) MoveDocEnd(extend bool) { b.move(b.End(), extend) }

func (b *Buffer) SelectWordAt(p Pos) {
	r := b.WordRangeAt(p)
	b.SetSelection(Selection{r.Start, r.End})
}

func (b *Buffer) SelectLine(line int) {
	line = b.Clamp(Pos{line, 0}).Line
	end := Pos{line + 1, 0}
	if line == len(b.lines)-1 {
		end = b.End()
	}
	b.SetSelection(Selection{Pos{line, 0}, end})
}

func (b *Buffer) SelectAll() { b.SetSelection(Selection{Pos{}, b.End()}) }

func indentLen(s string) int {
	i := 0
	for i < len(s) && (s[i] == ' ' || s[i] == '\t') {
		i++
	}
	return i
}
