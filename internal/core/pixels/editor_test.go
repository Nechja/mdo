package pixels

import (
	"math/rand"
	"mdoffice/internal/core/theme"
	"testing"
)

func noisyCanvas(random *rand.Rand, width, height int) *Canvas {
	canvas := New(width, height)
	for y := 0; y < height; y++ {
		for x := 0; x < width; x++ {
			canvas.Set(x, y, uint8(random.Intn(canvas.PaletteSize())))
		}
	}
	return canvas
}

func TestMovingSelectionFloatsAboveThePicture(t *testing.T) {
	editor := NewEditor(drawing(t, "rb...", "ky...", "....g"))
	editor.Select(Rect{0, 0, 2, 2})
	editor.MoveSelection(3, 1)
	expectRows(t, editor.Composite(), ".....", "...rb", "...ky")
	expectRows(t, editor.Canvas(), ".....", ".....", "....g")
	editor.MoveSelection(-1, -1)
	expectRows(t, editor.Composite(), "..rb.", "..ky.", "....g")
	if editor.Selection() != (Rect{2, 0, 2, 2}) || !editor.IsFloating() {
		t.Fatalf("selection = %+v floating=%v", editor.Selection(), editor.IsFloating())
	}
	editor.Deselect()
	expectRows(t, editor.Canvas(), "..rb.", "..ky.", "....g")
	if editor.HasSelection() {
		t.Fatal("selection survived Deselect")
	}
}

func TestSelectionMovedOffCanvasKeepsItsPixelsUntilDropped(t *testing.T) {
	editor := NewEditor(drawing(t, "rb.", "..."))
	editor.Select(Rect{0, 0, 2, 1})
	editor.MoveSelection(-1, 0)
	expectRows(t, editor.Composite(), "b..", "...")
	editor.MoveSelection(2, 1)
	expectRows(t, editor.Composite(), "...", ".rb")
	editor.MoveSelection(-2, 0)
	editor.Deselect()
	expectRows(t, editor.Canvas(), "...", "b..")
	if editor.HasSelection() {
		t.Fatalf("selection = %+v", editor.Selection())
	}
}

func TestTransparentPasteOnlySkipsTransparentPixelsWhenEnabled(t *testing.T) {
	clip := drawing(t, "r.", ".r")
	editor := NewEditor(drawing(t, "bbb", "bbb"))
	editor.Paste(clip, Point{1, 0})
	expectRows(t, editor.Composite(), "br.", "b.r")
	editor.SetTransparentPaste(true)
	expectRows(t, editor.Composite(), "brb", "bbr")
	editor.Deselect()
	expectRows(t, editor.Canvas(), "brb", "bbr")
	editor.Undo()
	editor.Undo()
	expectRows(t, editor.Composite(), "bbb", "bbb")
}

func TestPasteFromAnotherPaletteMatchesOrAddsColours(t *testing.T) {
	clip := NewWithPalette(2, 1, []PaletteEntry{
		{Key: 'r', Colour: theme.RGB(0x12, 0x34, 0x56)},
		{Key: 'k', Colour: theme.RGB(0xE4, 0x03, 0x03)},
		{Key: 'u', Colour: theme.RGB(0x99, 0x99, 0x99)},
	})
	clip.Set(0, 0, 1)
	clip.Set(1, 0, 2)
	editor := NewEditor(New(3, 1))
	sizeBefore := editor.Canvas().PaletteSize()
	editor.Paste(clip, Point{0, 0})
	editor.Deselect()
	canvas := editor.Canvas()
	if canvas.PaletteSize() != sizeBefore+1 {
		t.Fatalf("palette grew by %d, want 1 (unused clip colours must not be added)", canvas.PaletteSize()-sizeBefore)
	}
	first, _ := canvas.Entry(canvas.At(0, 0))
	second, _ := canvas.Entry(canvas.At(1, 0))
	if first.Colour != (theme.RGB(0x12, 0x34, 0x56)) || second.Colour != (theme.RGB(0xE4, 0x03, 0x03)) || second.Key != 'r' {
		t.Fatalf("pasted colours are %+v and %+v", first, second)
	}
	for editor.CanUndo() {
		editor.Undo()
	}
	if editor.Canvas().PaletteSize() != sizeBefore {
		t.Fatal("undo must also take back the palette entry added by paste")
	}
}

func TestCopyCutAndCropToSelection(t *testing.T) {
	editor := NewEditor(drawing(t, "rbk", "ygw", "..."))
	editor.Select(Rect{1, 0, 5, 2})
	copied := editor.Copy()
	expectRows(t, copied, "bk", "gw")
	cut := editor.Cut()
	expectRows(t, cut, "bk", "gw")
	expectRows(t, editor.Canvas(), "r..", "y..", "...")
	editor.Paste(cut, Point{1, 1})
	editor.CropToSelection()
	expectRows(t, editor.Canvas(), "bk", "gw")
	editor.Undo()
	editor.Undo()
	expectRows(t, editor.Composite(), "r..", "y..", "...")
}

func TestFlipAndRotateSelection(t *testing.T) {
	editor := NewEditor(drawing(t, "rbk.", "y...", "....", "...."))
	editor.Select(Rect{0, 0, 3, 2})
	editor.FlipSelection(true)
	expectRows(t, editor.Composite(), "kbr.", "..y.", "....", "....")
	editor.FlipSelection(false)
	expectRows(t, editor.Composite(), "..y.", "kbr.", "....", "....")
	editor.FlipSelection(false)
	editor.FlipSelection(true)
	editor.RotateSelection(true)
	if editor.Selection() != (Rect{0, 0, 2, 3}) {
		t.Fatalf("rotated selection = %+v", editor.Selection())
	}
	expectRows(t, editor.Composite(), "yr..", ".b..", ".k..", "....")
}

func TestRotatingSelectionFourTimesAndFlippingTwiceAreIdentities(t *testing.T) {
	random := rand.New(rand.NewSource(7))
	for _, selection := range []Rect{{2, 3, 5, 2}, {1, 1, 2, 7}, {0, 0, 4, 4}, {6, 5, 3, 4}, {0, 0, 9, 9}, {8, 0, 1, 6}} {
		for _, clockwise := range []bool{true, false} {
			original := noisyCanvas(random, 9, 9)
			editor := NewEditor(original.Clone())
			editor.Select(selection)
			for turn := 0; turn < 4; turn++ {
				editor.RotateSelection(clockwise)
				if turn == 1 && editor.Selection() != selection {
					t.Fatalf("half turn moved selection %+v to %+v", selection, editor.Selection())
				}
			}
			if editor.Selection() != selection || !editor.Composite().Equal(original) {
				t.Fatalf("four rotations of %+v changed the picture", selection)
			}
			editor.FlipSelection(true)
			editor.FlipSelection(false)
			if editor.Composite().Equal(original) && selection.W > 1 {
				t.Fatalf("flipping noise in %+v changed nothing", selection)
			}
			editor.FlipSelection(false)
			editor.FlipSelection(true)
			editor.Deselect()
			if !editor.Canvas().Equal(original) {
				t.Fatalf("double flips of %+v changed the picture", selection)
			}
		}
	}
}

func TestRotateWithoutSelectionTurnsTheWholeCanvasUndoably(t *testing.T) {
	editor := NewEditor(drawing(t, "rb.", "k.."))
	editor.RotateSelection(true)
	expectRows(t, editor.Canvas(), "kr", ".b", "..")
	editor.Undo()
	expectRows(t, editor.Canvas(), "rb.", "k..")
	editor.Redo()
	expectRows(t, editor.Canvas(), "kr", ".b", "..")
}

func TestDragIsOneUndoStep(t *testing.T) {
	editor := NewEditor(drawing(t, "....", "....", "...."))
	editor.Stroke(Point{0, 2}, Point{0, 2}, Brush{Size: 1}, Symmetry{}, testBlue)
	editor.BeginStroke()
	editor.Stroke(Point{0, 0}, Point{1, 0}, Brush{Size: 1}, Symmetry{}, testRed)
	editor.Stroke(Point{1, 0}, Point{3, 0}, Brush{Size: 1}, Symmetry{}, testRed)
	editor.Stroke(Point{3, 0}, Point{3, 1}, Brush{Size: 1}, Symmetry{}, testRed)
	editor.EndStroke()
	if editor.UndoDepth() != 2 {
		t.Fatalf("undo depth = %d, want 2", editor.UndoDepth())
	}
	changed, ok := editor.Undo()
	if !ok || changed != (Rect{0, 0, 4, 2}) {
		t.Fatalf("undo changed %+v", changed)
	}
	expectRows(t, editor.Canvas(), "....", "....", "b...")
	editor.Redo()
	expectRows(t, editor.Canvas(), "rrrr", "...r", "b...")
	editor.Undo()
	editor.Stroke(Point{2, 2}, Point{2, 2}, Brush{Size: 1}, Symmetry{}, testRed)
	if editor.CanRedo() {
		t.Fatal("a new edit must discard the redo branch")
	}
}

func TestStrokeThatChangesNothingLeavesNoUndoStep(t *testing.T) {
	editor := NewEditor(drawing(t, "rr", "rr"))
	editor.BeginStroke()
	editor.Stroke(Point{0, 0}, Point{1, 1}, Brush{Size: 1}, Symmetry{}, testRed)
	editor.EndStroke()
	editor.Select(Rect{0, 0, 1, 1})
	editor.FloodFill(Point{0, 0}, testRed, FillOptions{})
	if editor.CanUndo() {
		t.Fatalf("undo depth = %d for edits that changed nothing", editor.UndoDepth())
	}
}

func TestCancelStrokeRestoresEverything(t *testing.T) {
	editor := NewEditor(drawing(t, "rb", "k."))
	editor.Select(Rect{0, 0, 1, 1})
	editor.BeginStroke()
	editor.MoveSelection(1, 1)
	editor.Apply(func(c *Canvas) Rect { return c.Resize(5, 5, AnchorCentre) })
	editor.Stroke(Point{0, 0}, Point{4, 4}, Brush{Size: 2}, Symmetry{}, testBlue)
	editor.CancelStroke()
	expectRows(t, editor.Canvas(), "rb", "k.")
	if editor.Selection() != (Rect{0, 0, 1, 1}) || editor.IsFloating() || editor.CanUndo() {
		t.Fatalf("cancel left selection %+v floating=%v undo=%d", editor.Selection(), editor.IsFloating(), editor.UndoDepth())
	}
}

func randomPoint(random *rand.Rand, c *Canvas) Point {
	return Point{random.Intn(c.Width()+6) - 3, random.Intn(c.Height()+6) - 3}
}

func randomEdit(random *rand.Rand, editor *Editor) {
	canvas := editor.Canvas()
	colour := uint8(random.Intn(canvas.PaletteSize()))
	brush := Brush{Size: 1 + random.Intn(4), Shape: BrushShape(random.Intn(2))}
	symmetry := Symmetry{random.Intn(4) == 0, random.Intn(4) == 0}
	switch random.Intn(24) {
	case 0, 1, 2:
		editor.BeginStroke()
		at := randomPoint(random, canvas)
		for segment := random.Intn(5); segment >= 0; segment-- {
			next := randomPoint(random, canvas)
			editor.Stroke(at, next, brush, symmetry, colour)
			at = next
		}
		editor.EndStroke()
	case 3:
		editor.Erase(randomPoint(random, canvas), randomPoint(random, canvas), brush, symmetry)
	case 4, 5:
		editor.DrawShape(Shape{
			Kind: ShapeKind(random.Intn(3)), From: randomPoint(random, canvas), To: randomPoint(random, canvas),
			Filled: random.Intn(2) == 0, Brush: brush, Symmetry: symmetry,
		}, colour)
	case 6:
		editor.FloodFill(randomPoint(random, canvas), colour, FillOptions{random.Intn(2) == 0, random.Intn(3) == 0})
	case 7, 8:
		a, b := randomPoint(random, canvas), randomPoint(random, canvas)
		editor.Select(RectFromCorners(a, b))
	case 9, 10, 11:
		editor.MoveSelection(random.Intn(7)-3, random.Intn(7)-3)
	case 12:
		editor.FlipSelection(random.Intn(2) == 0)
	case 13:
		editor.RotateSelection(random.Intn(2) == 0)
	case 14:
		if clip := editor.Copy(); clip != nil {
			editor.Paste(clip, randomPoint(random, canvas))
		}
	case 15:
		editor.Cut()
	case 16:
		editor.Deselect()
	case 17:
		editor.Apply(func(c *Canvas) Rect {
			return c.Resize(1+random.Intn(14), 1+random.Intn(14), Anchor(random.Intn(9)))
		})
	case 18:
		editor.CropToSelection()
	case 19:
		editor.Apply(func(c *Canvas) Rect { return c.Shift(random.Intn(9)-4, random.Intn(9)-4, random.Intn(2) == 0) })
	case 20:
		editor.Apply(func(c *Canvas) Rect {
			if index, ok := c.AddColour(theme.RGB(uint8(random.Intn(256)), uint8(random.Intn(256)), uint8(random.Intn(256)))); ok {
				c.Set(random.Intn(c.Width()), random.Intn(c.Height()), index)
			}
			c.Meta = []string{"note: " + string(rune('a'+random.Intn(26)))}
			return c.Bounds()
		})
	case 21:
		editor.Apply(func(c *Canvas) Rect {
			c.RemoveColour(colour)
			return c.Bounds()
		})
	case 22:
		editor.Apply(func(c *Canvas) Rect {
			if random.Intn(2) == 0 {
				return c.ScaleHalf()
			}
			return c.RemapPalette(FlagPalettes()[random.Intn(len(FlagPalettes()))].Colours)
		})
	case 23:
		editor.SetTransparentPaste(random.Intn(2) == 0)
		editor.Paste(noisyCanvas(random, 1+random.Intn(4), 1+random.Intn(4)), randomPoint(random, canvas))
		editor.SetTransparentPaste(false)
	}
}

func TestRandomEditsUndoToEveryEarlierStateAndRedoBack(t *testing.T) {
	for seed := int64(1); seed <= 40; seed++ {
		random := rand.New(rand.NewSource(seed))
		editor := NewEditor(noisyCanvas(random, 3+random.Intn(10), 3+random.Intn(10)))
		states := []string{Format(editor.Composite())}
		for edit := 0; edit < 120; edit++ {
			randomEdit(random, editor)
			text := Format(editor.Composite())
			switch depth := editor.UndoDepth(); {
			case depth == len(states):
				states = append(states, text)
			case depth != len(states)-1:
				t.Fatalf("seed %d: one edit moved undo depth from %d to %d", seed, len(states)-1, depth)
			case text != states[depth]:
				t.Fatalf("seed %d edit %d: picture changed without an undo step", seed, edit)
			}
		}
		for depth := len(states) - 2; depth >= 0; depth-- {
			if _, ok := editor.Undo(); !ok {
				t.Fatalf("seed %d: undo refused at depth %d", seed, depth+1)
			}
			if Format(editor.Composite()) != states[depth] {
				t.Fatalf("seed %d: undo to depth %d gives the wrong picture", seed, depth)
			}
		}
		if _, ok := editor.Undo(); ok {
			t.Fatalf("seed %d: undo went past the beginning", seed)
		}
		for depth := 1; depth < len(states); depth++ {
			if _, ok := editor.Redo(); !ok || Format(editor.Composite()) != states[depth] {
				t.Fatalf("seed %d: redo to depth %d gives the wrong picture", seed, depth)
			}
		}
		if _, ok := editor.Redo(); ok {
			t.Fatalf("seed %d: redo went past the end", seed)
		}
	}
}

func TestHistoryStaysWithinItsMemoryBudget(t *testing.T) {
	random := rand.New(rand.NewSource(3))
	editor := NewEditor(New(64, 64))
	const budget = 20000
	editor.SetHistoryLimits(1000, budget)
	var states []string
	for edit := 0; edit < 300; edit++ {
		before := editor.UndoDepth()
		at := Point{random.Intn(64), random.Intn(64)}
		editor.Stroke(at, at.Add(Point{random.Intn(9) - 4, random.Intn(9) - 4}), Brush{Size: 2}, Symmetry{}, uint8(1+random.Intn(15)))
		if editor.UndoDepth() == before && editor.HistoryBytes() <= budget-1000 {
			t.Fatalf("edit %d was not recorded although the budget has room", edit)
		}
		if text := Format(editor.Canvas()); len(states) == 0 || states[len(states)-1] != text {
			states = append(states, text)
		}
		if editor.HistoryBytes() > budget {
			t.Fatalf("history uses %d bytes, budget %d", editor.HistoryBytes(), budget)
		}
	}
	kept := editor.UndoDepth()
	if kept < 5 || kept >= len(states) {
		t.Fatalf("kept %d steps; small strokes must be stored as diffs and old ones dropped", kept)
	}
	for step := 1; step <= kept; step++ {
		editor.Undo()
		if Format(editor.Canvas()) != states[len(states)-1-step] {
			t.Fatalf("undo %d after trimming gives the wrong picture", step)
		}
	}
	if editor.CanUndo() {
		t.Fatal("trimmed steps are still undoable")
	}
	editor.SetHistoryLimits(3, budget)
	for i := 0; i < 10; i++ {
		editor.Stroke(Point{i, 0}, Point{i, 5}, Brush{Size: 1}, Symmetry{}, testRed)
	}
	if editor.UndoDepth() != 3 {
		t.Fatalf("step limit ignored: %d", editor.UndoDepth())
	}
}

func TestRotatingASelectionAtTheEdgeKeepsItOnTheCanvasAndTurnsBackHome(t *testing.T) {
	editor := NewEditor(drawing(t, "rbk.....", "y.......", "........", "........"))
	editor.Select(Rect{0, 0, 3, 1})
	editor.RotateSelection(true)
	if got := editor.Selection(); got != (Rect{1, 0, 1, 3}) {
		t.Fatalf("turned selection = %+v, want it pushed inside the canvas", got)
	}
	editor.RotateSelection(false)
	if got := editor.Selection(); got != (Rect{0, 0, 3, 1}) {
		t.Fatalf("turning back moved the selection to %+v", got)
	}
	editor.Select(Rect{0, 0, 4, 2})
	editor.RotateSelection(true)
	editor.Deselect()
	expectRows(t, editor.Canvas(), ".yr.....", "..b.....", "..k.....", "........")
	editor = NewEditor(drawing(t, "rbk.", "....", "....", "...."))
	editor.Select(Rect{0, 0, 3, 1})
	editor.MoveSelection(-2, 0)
	editor.RotateSelection(true)
	if got := editor.Selection(); got != (Rect{-1, -1, 1, 3}) {
		t.Fatalf("a selection the user dragged over the edge was pulled back to %+v", got)
	}
}
