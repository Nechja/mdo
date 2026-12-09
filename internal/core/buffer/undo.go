package buffer

import "strings"

type opKind uint8

const (
	kindOther opKind = iota
	kindType
	kindBackspace
	kindDelete
)

type typeClass uint8

const (
	typeNone typeClass = iota
	typeOther
	typeFirstSpace
	typeMoreSpace
)

func (t typeClass) space() bool { return t == typeFirstSpace || t == typeMoreSpace }

type rec struct {
	start                         Pos
	removed, inserted             string
	removedBreaks, insertedBreaks []LineEnding
}

type step struct {
	id            uint64
	kind          opKind
	tclass        typeClass
	recs          []rec
	before, after Selection
}

func (b *Buffer) replace(start, end Pos, text string) Pos {
	return b.replaceKeepingEnds(start, end, text, nil)
}

func (b *Buffer) replaceKeepingEnds(start, end Pos, text string, breaks []LineEnding) Pos {
	if start == end && text == "" {
		return start
	}
	removed, removedBreaks, newEnd := b.rawReplace(start, end, text, breaks)
	b.tx.recs = append(b.tx.recs, rec{start, removed, text, removedBreaks, breaks})
	return newEnd
}

func (b *Buffer) edit(kind opKind, tclass typeClass, fn func()) {
	if b.refuse() {
		return
	}
	st := &step{kind: kind, before: b.sel}
	b.tx = st
	fn()
	b.tx = nil
	b.sel = Selection{b.Clamp(b.sel.Anchor), b.Clamp(b.sel.Head)}
	b.sticky = -1
	if len(st.recs) == 0 {
		if b.sel != st.before {
			b.broken = true
		}
		return
	}
	st.after = b.sel
	b.redo = nil

	if top := b.continuable(kind, st.before); top != nil {
		if kind == kindType {
			if tclass == typeFirstSpace && top.tclass.space() {
				tclass = typeMoreSpace
			}
			if top.tclass != typeFirstSpace && top.tclass.space() != tclass.space() {
				top = nil
			}
		}
		if top != nil {
			b.undoBytes -= top.size()
			top.merge(st.recs)
			top.after = st.after
			top.tclass = tclass
			b.undoBytes += top.size()
			b.trimUndo()
			return
		}
	}
	b.nextID++
	st.id = b.nextID
	st.tclass = tclass
	b.undo = append(b.undo, st)
	b.undoBytes += st.size()
	b.broken = false
	b.trimUndo()
}

var undoLimit = 64 << 20

func (s *step) size() int {
	n := 64
	for _, r := range s.recs {
		n += len(r.removed) + len(r.inserted) + 48
	}
	return n
}

func (b *Buffer) trimUndo() {
	drop := 0
	for b.undoBytes > undoLimit && len(b.undo)-drop > 1 {
		b.undoBytes -= b.undo[drop].size()
		b.floorID = b.undo[drop].id
		b.undo[drop] = nil
		drop++
	}
	if drop > 0 {
		b.undo = append(b.undo[:0:0], b.undo[drop:]...)
	}
}

func (b *Buffer) continuable(kind opKind, before Selection) *step {
	if kind == kindOther || b.broken || len(b.undo) == 0 || !before.Empty() {
		return nil
	}
	top := b.undo[len(b.undo)-1]
	if top.kind != kind || top.after != before {
		return nil
	}
	return top
}

func (s *step) merge(recs []rec) {
	for _, r := range recs {
		if n := len(s.recs); n > 0 {
			last := &s.recs[n-1]

			if r.removed == "" && last.removed == "" && r.start.Line == last.start.Line &&
				r.start.Col == last.start.Col+len(last.inserted) &&
				!strings.Contains(last.inserted, "\n") {
				last.inserted += r.inserted
				continue
			}
		}
		s.recs = append(s.recs, r)
	}
}

func (b *Buffer) Undo() bool {
	if b.refuse() {
		return false
	}
	if len(b.undo) == 0 {
		return false
	}
	st := b.undo[len(b.undo)-1]
	b.undo = b.undo[:len(b.undo)-1]
	b.undoBytes -= st.size()
	b.batched(func() {
		for i := len(st.recs) - 1; i >= 0; i-- {
			r := st.recs[i]
			b.rawReplace(r.start, advance(r.start, r.inserted), r.removed, r.removedBreaks)
		}
	})
	b.redo = append(b.redo, st)
	b.sel = st.before
	b.broken = true
	b.sticky = -1
	return true
}

func (b *Buffer) Redo() bool {
	if b.refuse() {
		return false
	}
	if len(b.redo) == 0 {
		return false
	}
	st := b.redo[len(b.redo)-1]
	b.redo = b.redo[:len(b.redo)-1]
	b.batched(func() {
		for _, r := range st.recs {
			b.rawReplace(r.start, advance(r.start, r.removed), r.inserted, r.insertedBreaks)
		}
	})
	b.undo = append(b.undo, st)
	b.undoBytes += st.size()
	b.trimUndo()
	b.sel = st.after
	b.broken = true
	b.sticky = -1
	return true
}

func (b *Buffer) CanUndo() bool { return len(b.undo) > 0 }

func (b *Buffer) CanRedo() bool { return len(b.redo) > 0 }

func (b *Buffer) BreakUndo() { b.broken = true }

func (b *Buffer) MarkSaved() {
	b.savedID = b.topID()
	b.eolDirty = false

	b.broken = true
}

func (b *Buffer) Modified() bool {
	return b.eolDirty || b.topID() != b.savedID
}

func (b *Buffer) topID() uint64 {
	if len(b.undo) == 0 {
		return b.floorID
	}
	return b.undo[len(b.undo)-1].id
}
