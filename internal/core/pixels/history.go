package pixels

import "slices"

const (
	DefaultHistorySteps = 500
	DefaultHistoryBytes = 16 << 20
	stepOverhead        = 256
	paletteEntryCost    = 40
)

type selectionState struct {
	rect     Rect
	floating *Canvas
}

type snapshot struct {
	canvas    *Canvas
	selection selectionState
}

type stepSide struct {
	width, height int
	pixels        []uint8
	palette       []PaletteEntry
	meta          []string
	selection     selectionState
}

type step struct {
	resized        bool
	region         Rect
	paletteChanged bool
	metaChanged    bool
	before, after  stepSide
}

func (s stepSide) cost() int {
	total := len(s.pixels) + len(s.palette)*paletteEntryCost
	for _, line := range s.meta {
		total += len(line) + 16
	}
	if s.selection.floating != nil {
		total += len(s.selection.floating.pixels)
	}
	return total
}

func (s step) cost() int { return stepOverhead + s.before.cost() + s.after.cost() }

func changedRegion(before, after []uint8, width, height int) Rect {
	region := Rect{}
	for y := 0; y < height; y++ {
		rowStart := y * width
		if slices.Equal(before[rowStart:rowStart+width], after[rowStart:rowStart+width]) {
			continue
		}
		first, last := 0, width-1
		for before[rowStart+first] == after[rowStart+first] {
			first++
		}
		for before[rowStart+last] == after[rowStart+last] {
			last--
		}
		region = region.Union(Rect{first, y, last - first + 1, 1})
	}
	return region
}

func copyRegion(pixels []uint8, width int, region Rect) []uint8 {
	copied := make([]uint8, 0, region.W*region.H)
	for y := region.Y; y < region.Bottom(); y++ {
		copied = append(copied, pixels[y*width+region.X:y*width+region.Right()]...)
	}
	return copied
}

func difference(origin snapshot, canvas *Canvas, selection selectionState) (step, bool) {
	before := origin.canvas
	s := step{}
	s.before.selection, s.after.selection = origin.selection, selection
	changed := origin.selection.floating != selection.floating ||
		(selection.floating != nil && origin.selection.rect != selection.rect)
	if before.width != canvas.width || before.height != canvas.height {
		s.resized, changed = true, true
		s.before.width, s.before.height, s.before.pixels = before.width, before.height, before.pixels
		s.after.width, s.after.height, s.after.pixels = canvas.width, canvas.height, slices.Clone(canvas.pixels)
	} else if region := changedRegion(before.pixels, canvas.pixels, canvas.width, canvas.height); !region.Empty() {
		changed = true
		s.region = region
		s.before.pixels = copyRegion(before.pixels, before.width, region)
		s.after.pixels = copyRegion(canvas.pixels, canvas.width, region)
	}
	if !equalPalettes(before.palette, canvas.palette) {
		s.paletteChanged, changed = true, true
		s.before.palette, s.after.palette = before.palette, slices.Clone(canvas.palette)
	}
	if !slices.Equal(before.Meta, canvas.Meta) {
		s.metaChanged, changed = true, true
		s.before.meta, s.after.meta = before.Meta, slices.Clone(canvas.Meta)
	}
	return s, changed
}

func (s step) restore(canvas *Canvas, side stepSide) Rect {
	damaged := s.region
	if s.resized {
		damaged = canvas.Bounds().Union(Rect{0, 0, side.width, side.height})
		canvas.width, canvas.height = side.width, side.height
		canvas.pixels = slices.Clone(side.pixels)
	} else {
		for row := 0; row < s.region.H; row++ {
			target := (s.region.Y+row)*canvas.width + s.region.X
			copy(canvas.pixels[target:target+s.region.W], side.pixels[row*s.region.W:(row+1)*s.region.W])
		}
	}
	if s.paletteChanged {
		canvas.palette = slices.Clone(side.palette)
		damaged = canvas.Bounds()
	}
	if s.metaChanged {
		canvas.Meta = slices.Clone(side.meta)
	}
	return damaged.Union(s.before.selection.rect).Union(s.after.selection.rect)
}

func (e *Editor) SetHistoryLimits(maxSteps, maxBytes int) {
	e.maxSteps, e.maxBytes = max(1, maxSteps), max(1, maxBytes)
	e.trimHistory()
}

func (e *Editor) trimHistory() {
	for len(e.undo) > e.maxSteps || (e.historyBytes > e.maxBytes && len(e.undo) > 1) {
		e.historyBytes -= e.undo[0].cost()
		e.undo = slices.Delete(e.undo, 0, 1)
	}
}

func (e *Editor) HistoryBytes() int { return e.historyBytes }

func (e *Editor) UndoDepth() int { return len(e.undo) }

func (e *Editor) RedoDepth() int { return len(e.redo) }

func (e *Editor) CanUndo() bool { return len(e.undo) > 0 || e.depth > 0 }

func (e *Editor) CanRedo() bool { return len(e.redo) > 0 && e.depth == 0 }

func (e *Editor) BeginStroke() {
	if e.depth == 0 {
		e.origin = snapshot{e.canvas.Clone(), e.selectionState()}
	}
	e.depth++
}

func (e *Editor) EndStroke() {
	if e.depth == 0 {
		return
	}
	e.depth--
	if e.depth > 0 {
		return
	}
	recorded, changed := difference(e.origin, e.canvas, e.selectionState())
	e.origin = snapshot{}
	if !changed {
		return
	}
	for _, discarded := range e.redo {
		e.historyBytes -= discarded.cost()
	}
	e.redo = nil
	e.undo = append(e.undo, recorded)
	e.historyBytes += recorded.cost()
	e.trimHistory()
}

func (e *Editor) CancelStroke() Rect {
	if e.depth == 0 {
		return Rect{}
	}
	damaged := e.canvas.Bounds().Union(e.origin.canvas.Bounds()).Union(e.selection).Union(e.origin.selection.rect)
	*e.canvas = *e.origin.canvas
	e.selection, e.floating = e.origin.selection.rect, e.origin.selection.floating
	e.origin = snapshot{}
	e.depth = 0
	e.composite = nil
	return damaged
}

func (e *Editor) finishOpenStroke() {
	if e.depth > 0 {
		e.depth = 1
		e.EndStroke()
	}
}

func (e *Editor) Undo() (Rect, bool) {
	e.finishOpenStroke()
	if len(e.undo) == 0 {
		return Rect{}, false
	}
	last := e.undo[len(e.undo)-1]
	e.undo = e.undo[:len(e.undo)-1]
	e.redo = append(e.redo, last)
	return e.travel(last, last.before), true
}

func (e *Editor) Redo() (Rect, bool) {
	e.finishOpenStroke()
	if len(e.redo) == 0 {
		return Rect{}, false
	}
	next := e.redo[len(e.redo)-1]
	e.redo = e.redo[:len(e.redo)-1]
	e.undo = append(e.undo, next)
	return e.travel(next, next.after), true
}

func (e *Editor) travel(s step, side stepSide) Rect {
	damaged := s.restore(e.canvas, side)
	e.selection, e.floating = side.selection.rect, side.selection.floating
	e.composite = nil
	return damaged
}
